package discogs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
)

const (
	userAgent             = "pennanen.dev log"
	maxBodyBytes          = 16 << 20
	collectionPageSize    = 100
	uncategorizedFolderID = 1
)

type Client struct {
	Username        string
	Token           string
	BaseURL         string
	HTTP            *http.Client
	RequestInterval time.Duration
	RateLimitWait   time.Duration
	requests        sync.Mutex
	lastRequest     time.Time
}

type Copy struct {
	InstanceID int64
	DateAdded  string
	Folder     string
	Release    reading.DiscogsRelease
}

func NewClient(username, token string) *Client {
	return &Client{
		Username:        username,
		Token:           token,
		BaseURL:         "https://api.discogs.com",
		HTTP:            &http.Client{Timeout: 30 * time.Second},
		RequestInterval: 1200 * time.Millisecond,
		RateLimitWait:   time.Minute,
	}
}

type basicInformation struct {
	ID         int64                   `json:"id"`
	MasterID   int64                   `json:"master_id"`
	Title      string                  `json:"title"`
	Artists    []reading.DiscogsCredit `json:"artists"`
	Year       int                     `json:"year"`
	Formats    []reading.DiscogsFormat `json:"formats"`
	Labels     []reading.DiscogsLabel  `json:"labels"`
	CoverImage string                  `json:"cover_image"`
}

func (b basicInformation) release() reading.DiscogsRelease {
	return reading.DiscogsRelease{
		ID:       b.ID,
		MasterID: b.MasterID,
		Title:    b.Title,
		Artists:  b.Artists,
		Year:     b.Year,
		Formats:  b.Formats,
		Labels:   b.Labels,
		CoverURL: b.CoverImage,
	}
}

type collectionPage struct {
	Pagination struct {
		Pages int `json:"pages"`
	} `json:"pagination"`
	Releases []struct {
		InstanceID int64            `json:"instance_id"`
		FolderID   int64            `json:"folder_id"`
		DateAdded  string           `json:"date_added"`
		BasicInfo  basicInformation `json:"basic_information"`
	} `json:"releases"`
}

func (c *Client) Collection(ctx context.Context) ([]Copy, error) {
	folders, err := c.folderNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("folders: %w", err)
	}
	var copies []Copy
	for page, pages := 1, 1; page <= pages; page++ {
		path := fmt.Sprintf("/users/%s/collection/folders/0/releases?per_page=%d&page=%d", c.Username, collectionPageSize, page)
		var body collectionPage
		if err := c.getJSON(ctx, c.BaseURL+path, &body); err != nil {
			return nil, fmt.Errorf("collection page %d: %w", page, err)
		}
		pages = body.Pagination.Pages
		for _, item := range body.Releases {
			copies = append(copies, Copy{
				InstanceID: item.InstanceID,
				DateAdded:  item.DateAdded,
				Folder:     folders[item.FolderID],
				Release:    item.BasicInfo.release(),
			})
		}
	}
	return copies, nil
}

func (c *Client) folderNames(ctx context.Context) (map[int64]string, error) {
	var body struct {
		Folders []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"folders"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/users/%s/collection/folders", c.BaseURL, c.Username), &body); err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(body.Folders))
	for _, folder := range body.Folders {
		if folder.ID != uncategorizedFolderID {
			names[folder.ID] = folder.Name
		}
	}
	return names, nil
}

func (c *Client) OriginalYear(ctx context.Context, masterID int64) (int, error) {
	var body struct {
		Year int `json:"year"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/masters/%d", c.BaseURL, masterID), &body); err != nil {
		return 0, fmt.Errorf("master %d: %w", masterID, err)
	}
	return body.Year, nil
}

func (c *Client) NameVariations(ctx context.Context, artistID int64) ([]string, error) {
	var body struct {
		NameVariations []string `json:"namevariations"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/artists/%d", c.BaseURL, artistID), &body); err != nil {
		return nil, fmt.Errorf("artist %d: %w", artistID, err)
	}
	return body.NameVariations, nil
}

func (c *Client) getJSON(ctx context.Context, address string, into any) error {
	body, err := c.get(ctx, address)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

func (c *Client) get(ctx context.Context, address string) ([]byte, error) {
	body, header, err := c.attempt(ctx, address)
	if !errors.Is(err, errRateLimited) {
		return body, err
	}
	if err := sleep(ctx, rateLimitWait(header, c.RateLimitWait)); err != nil {
		return nil, err
	}
	body, _, err = c.attempt(ctx, address)
	return body, err
}

var errRateLimited = fmt.Errorf("status %d", http.StatusTooManyRequests)

var ErrNotFound = fmt.Errorf("status %d", http.StatusNotFound)

func (c *Client) attempt(ctx context.Context, address string) ([]byte, http.Header, error) {
	if err := c.waitForTurn(ctx); err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Discogs token="+c.Token)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return nil, nil, err
	}
	switch res.StatusCode {
	case http.StatusOK:
		return body, res.Header, nil
	case http.StatusTooManyRequests:
		return nil, res.Header, errRateLimited
	case http.StatusNotFound:
		return nil, res.Header, ErrNotFound
	default:
		return nil, res.Header, fmt.Errorf("status %d", res.StatusCode)
	}
}

func rateLimitWait(header http.Header, fallback time.Duration) time.Duration {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err != nil || seconds < 0 {
		return fallback
	}
	return min(time.Duration(seconds)*time.Second, longestRateLimitWait)
}

const longestRateLimitWait = 5 * time.Minute

func sleep(ctx context.Context, wait time.Duration) error {
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) waitForTurn(ctx context.Context) error {
	c.requests.Lock()
	defer c.requests.Unlock()
	if wait := c.RequestInterval - time.Since(c.lastRequest); wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	c.lastRequest = time.Now()
	return nil
}

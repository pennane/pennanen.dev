package discogs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
)

const (
	userAgent             = "pennanen.dev log"
	tokenHost             = "discogs.com"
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
	requests        sync.Mutex
	lastRequest     time.Time
}

type Copy struct {
	InstanceID int64
	DateAdded  string
	Folder     string
	Release    reading.DiscogsRelease
	CoverURL   string
}

func NewClient(username, token string) *Client {
	return &Client{
		Username:        username,
		Token:           token,
		BaseURL:         "https://api.discogs.com",
		HTTP:            &http.Client{Timeout: 30 * time.Second},
		RequestInterval: time.Second,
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
				CoverURL:   item.BasicInfo.CoverImage,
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

func (c *Client) Image(ctx context.Context, address string) ([]byte, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if sendsToken(parsed.Hostname()) {
		return c.get(ctx, address)
	}
	return c.fetch(ctx, address, "")
}

func (c *Client) getJSON(ctx context.Context, address string, into any) error {
	body, err := c.get(ctx, address)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

func (c *Client) get(ctx context.Context, address string) ([]byte, error) {
	return c.fetch(ctx, address, c.tokenAuthorization())
}

func (c *Client) tokenAuthorization() string {
	return "Discogs token=" + c.Token
}

func sendsToken(host string) bool {
	host = strings.ToLower(host)
	return host == tokenHost || strings.HasSuffix(host, "."+tokenHost)
}

func (c *Client) fetch(ctx context.Context, address, authorization string) ([]byte, error) {
	if err := c.waitForTurn(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return body, nil
}

func (c *Client) waitForTurn(ctx context.Context) error {
	c.requests.Lock()
	defer c.requests.Unlock()
	if wait := c.RequestInterval - time.Since(c.lastRequest); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c.lastRequest = time.Now()
	return nil
}

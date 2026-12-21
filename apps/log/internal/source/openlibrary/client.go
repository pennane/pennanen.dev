package openlibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
)

const userAgent = "pennanen.dev log"

const resultLimit = "20"

const searchFields = "key,title,author_name,first_publish_year,publisher,isbn,language"

type Client struct {
	HTTP    *http.Client
	BaseURL string
}

func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		BaseURL: "https://openlibrary.org",
	}
}

type Found struct {
	Key        string
	Title      string
	Authors    []string
	FirstYear  string
	Publishers []string
	ISBNs      []string
	Languages  []string
}

type foundDoc struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Authors    []string `json:"author_name"`
	FirstYear  int      `json:"first_publish_year"`
	Publishers []string `json:"publisher"`
	ISBNs      []string `json:"isbn"`
	Languages  []string `json:"language"`
}

func (d foundDoc) found() Found {
	found := Found{Key: d.Key, Title: d.Title, Authors: d.Authors, Publishers: d.Publishers, ISBNs: d.ISBNs, Languages: d.Languages}
	if d.FirstYear > 0 {
		found.FirstYear = strconv.Itoa(d.FirstYear)
	}
	return found
}

func (c *Client) Search(ctx context.Context, query string) ([]Found, error) {
	found, err := c.search(ctx, url.Values{"q": {query}})
	if err != nil {
		return nil, fmt.Errorf("open library search %q: %w", query, err)
	}
	return found, nil
}

func (c *Client) FirstYear(ctx context.Context, title, author string) (string, error) {
	found, err := c.search(ctx, url.Values{"title": {title}, "author": {author}})
	if err != nil {
		return "", fmt.Errorf("open library first year of %q: %w", title, err)
	}
	var years []string
	for _, f := range found {
		if reading.Normalized(f.Title) == reading.Normalized(title) && f.hasAuthor(author) && f.FirstYear != "" && !slices.Contains(years, f.FirstYear) {
			years = append(years, f.FirstYear)
		}
	}
	if len(years) != 1 {
		return "", nil
	}
	return years[0], nil
}

func (f Found) hasAuthor(name string) bool {
	for _, author := range f.Authors {
		if reading.Normalized(author) == reading.Normalized(name) {
			return true
		}
	}
	return false
}

func (c *Client) search(ctx context.Context, q url.Values) ([]Found, error) {
	q.Set("limit", resultLimit)
	q.Set("fields", searchFields)
	var body struct {
		Docs []foundDoc `json:"docs"`
	}
	if err := c.getJSON(ctx, "/search.json?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	found := make([]Found, 0, len(body.Docs))
	for _, d := range body.Docs {
		found = append(found, d.found())
	}
	return found, nil
}

func (f Found) isbn() string {
	for _, isbn := range f.ISBNs {
		if len(isbn) == 13 {
			return isbn
		}
	}
	if len(f.ISBNs) > 0 {
		return f.ISBNs[0]
	}
	return ""
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (f Found) Edition() reading.BookEdition {
	return reading.BookEdition{
		Title:     f.Title,
		Publisher: firstOf(f.Publishers),
		ISBN:      f.isbn(),
		Language:  firstOf(f.Languages),
		ChosenOn:  reading.EditionFromOpenLibrary,
	}
}

func (c *Client) getJSON(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("%s request failed: %w", urlErr.Op, urlErr.Err)
		}
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return json.Unmarshal(body, into)
}

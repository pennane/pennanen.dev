package openlibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
)

const userAgent = "pennanen.dev log"

const resultLimit = "20"

const (
	workFields    = "key,title,author_name,first_publish_year"
	editionFields = workFields + ",editions,editions.key,editions.title,editions.publisher,editions.publish_date,editions.isbn,editions.language,editions.format,editions.number_of_pages"
)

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
	Key       string
	Title     string
	Authors   []string
	FirstYear string
	Publisher string
	Year      string
	ISBN      string
	Format    reading.Format
	Language  string
	Pages     int
}

type pageCount int

func (p *pageCount) UnmarshalJSON(data []byte) error {
	var one int
	if json.Unmarshal(data, &one) == nil {
		*p = pageCount(one)
		return nil
	}
	var several []int
	if err := json.Unmarshal(data, &several); err != nil {
		return err
	}
	if len(several) > 0 {
		*p = pageCount(several[0])
	}
	return nil
}

type editionDoc struct {
	Key         string    `json:"key"`
	Title       string    `json:"title"`
	Publishers  []string  `json:"publisher"`
	PublishDate []string  `json:"publish_date"`
	ISBNs       []string  `json:"isbn"`
	Languages   []string  `json:"language"`
	Formats     []string  `json:"format"`
	Pages       pageCount `json:"number_of_pages"`
}

type workDoc struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Authors   []string `json:"author_name"`
	FirstYear int      `json:"first_publish_year"`
	Editions  struct {
		Docs []editionDoc `json:"docs"`
	} `json:"editions"`
}

func (w workDoc) firstYear() string {
	if w.FirstYear <= 0 {
		return ""
	}
	return strconv.Itoa(w.FirstYear)
}

func (w workDoc) hasAuthor(name string) bool {
	return slices.ContainsFunc(w.Authors, func(author string) bool {
		return reading.Normalized(author) == reading.Normalized(name)
	})
}

var yearInDate = regexp.MustCompile(`\b\d{4}\b`)

func (e editionDoc) found(work workDoc) Found {
	return Found{
		Key:       e.Key,
		Title:     e.Title,
		Authors:   work.Authors,
		FirstYear: work.firstYear(),
		Publisher: firstOf(e.Publishers),
		Year:      yearInDate.FindString(firstOf(e.PublishDate)),
		ISBN:      bestISBN(e.ISBNs),
		Format:    formatOf(firstOf(e.Formats)),
		Language:  firstOf(e.Languages),
		Pages:     int(e.Pages),
	}
}

func formatOf(listed string) reading.Format {
	lower := strings.ToLower(listed)
	switch {
	case strings.Contains(lower, "audio"):
		return reading.FormatAudio
	case strings.Contains(lower, "e-book"), strings.Contains(lower, "ebook"):
		return reading.FormatEBook
	case strings.Contains(lower, "paperback"), strings.Contains(lower, "hardcover"), strings.Contains(lower, "hardback"):
		return reading.FormatPrint
	}
	return reading.FormatUnknown
}

func bestISBN(isbns []string) string {
	for _, isbn := range isbns {
		if len(isbn) == 13 {
			return isbn
		}
	}
	return firstOf(isbns)
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (c *Client) Search(ctx context.Context, query string) ([]Found, error) {
	works, err := c.search(ctx, url.Values{"q": {query}}, editionFields)
	if err != nil {
		return nil, fmt.Errorf("open library search %q: %w", query, err)
	}
	var found []Found
	for _, work := range works {
		if len(work.Editions.Docs) > 0 {
			found = append(found, work.Editions.Docs[0].found(work))
		}
	}
	return found, nil
}

var (
	ErrNoEdition = errors.New("open library has no such edition")
	editionKey   = regexp.MustCompile(`^/books/(OL[0-9]+M)$`)
)

func (c *Client) Edition(ctx context.Context, key string) (Found, error) {
	id := editionKey.FindStringSubmatch(key)
	if id == nil {
		return Found{}, fmt.Errorf("open library edition %q: %w", key, ErrNoEdition)
	}
	works, err := c.search(ctx, url.Values{"q": {"edition_key:" + id[1]}}, editionFields)
	if err != nil {
		return Found{}, fmt.Errorf("open library edition %s: %w", key, err)
	}
	for _, work := range works {
		for _, edition := range work.Editions.Docs {
			if edition.Key == key {
				return edition.found(work), nil
			}
		}
	}
	return Found{}, fmt.Errorf("open library edition %s: %w", key, ErrNoEdition)
}

func (c *Client) FirstYear(ctx context.Context, title, author string) (string, error) {
	works, err := c.search(ctx, url.Values{"title": {title}, "author": {author}}, workFields)
	if err != nil {
		return "", fmt.Errorf("open library first year of %q: %w", title, err)
	}
	var years []string
	for _, work := range works {
		year := work.firstYear()
		if reading.Normalized(work.Title) == reading.Normalized(title) && work.hasAuthor(author) && year != "" && !slices.Contains(years, year) {
			years = append(years, year)
		}
	}
	if len(years) != 1 {
		return "", nil
	}
	return years[0], nil
}

func (c *Client) search(ctx context.Context, q url.Values, fields string) ([]workDoc, error) {
	q.Set("limit", resultLimit)
	q.Set("fields", fields)
	var body struct {
		Docs []workDoc `json:"docs"`
	}
	if err := c.getJSON(ctx, "/search.json?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	return body.Docs, nil
}

func (f Found) Edition() reading.BookEdition {
	return reading.BookEdition{
		Title:     f.Title,
		Publisher: f.Publisher,
		Year:      f.Year,
		Pages:     f.Pages,
		ISBN:      f.ISBN,
		Format:    f.Format,
		Language:  f.Language,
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

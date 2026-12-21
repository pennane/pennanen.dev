package finna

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

const recordLimit = "20"

var requestedFields = []string{
	"id", "title", "year", "publishers", "isbns", "uniformTitles",
	"physicalDescriptions", "nonPresenterAuthors", "languages", "formats",
}

type Client struct {
	HTTP    *http.Client
	BaseURL string
}

func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		BaseURL: "https://api.finna.fi",
	}
}

type contributor struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type format struct {
	Value string `json:"value"`
}

type Record struct {
	raw                  json.RawMessage
	ID                   string        `json:"id"`
	Title                string        `json:"title"`
	Year                 string        `json:"year"`
	Publishers           []string      `json:"publishers"`
	ISBNs                []string      `json:"isbns"`
	UniformTitles        []string      `json:"uniformTitles"`
	PhysicalDescriptions []string      `json:"physicalDescriptions"`
	NonPresenterAuthors  []contributor `json:"nonPresenterAuthors"`
	Languages            []string      `json:"languages"`
	Formats              []format      `json:"formats"`
}

type recordFields Record

func (r *Record) UnmarshalJSON(data []byte) error {
	var fields recordFields
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*r = Record(fields)
	r.raw = slices.Clone(data)
	return nil
}

func (r Record) MarshalJSON() ([]byte, error) {
	if r.raw == nil {
		return json.Marshal(recordFields(r))
	}
	return r.raw, nil
}

func (c *Client) ByISBN(ctx context.Context, isbn13 string) ([]Record, error) {
	records, err := c.records(ctx, url.Values{"lookfor": {isbn13}, "type": {"Identifier"}})
	if err != nil {
		return nil, fmt.Errorf("finna isbn %s: %w", isbn13, err)
	}
	return slices.DeleteFunc(records, func(r Record) bool { return !r.hasISBN(isbn13) }), nil
}

func (c *Client) Search(ctx context.Context, query string) ([]Record, error) {
	records, err := c.records(ctx, url.Values{"lookfor": {query}, "type": {"AllFields"}})
	if err != nil {
		return nil, fmt.Errorf("finna search %q: %w", query, err)
	}
	return records, nil
}

func (c *Client) records(ctx context.Context, q url.Values) ([]Record, error) {
	q.Set("limit", recordLimit)
	q["field[]"] = requestedFields
	var body struct {
		Records []Record `json:"records"`
	}
	if err := c.getJSON(ctx, "/v1/search?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	return body.Records, nil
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

var nonISBNCharacters = regexp.MustCompile(`[^0-9X]`)

func isbnOf(listed string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(listed), " ")
	return nonISBNCharacters.ReplaceAllString(strings.ToUpper(first), "")
}

func (r Record) hasISBN(isbn string) bool {
	return slices.ContainsFunc(r.ISBNs, func(listed string) bool { return isbnOf(listed) == isbn })
}

const (
	roleWriter     = "kirjoittaja"
	roleTranslator = "kääntäjä"
)

func (r Record) namesWithRole(role string) []string {
	var names []string
	for _, c := range r.NonPresenterAuthors {
		if c.Role == role {
			names = append(names, firstNameFirst(c.Name))
		}
	}
	return names
}

func firstNameFirst(name string) string {
	last, first, found := strings.Cut(name, ",")
	if !found {
		return strings.TrimSpace(name)
	}
	return strings.TrimSpace(first) + " " + strings.TrimSpace(last)
}

func (r Record) Writers() []string {
	return r.namesWithRole(roleWriter)
}

var leadingNumber = regexp.MustCompile(`^\s*(\d+)\b`)

func (r Record) pages() int {
	for _, description := range r.PhysicalDescriptions {
		if m := leadingNumber.FindStringSubmatch(description); m != nil {
			pages, _ := strconv.Atoi(m[1])
			return pages
		}
	}
	return 0
}

func (r Record) isbn() string {
	for _, listed := range r.ISBNs {
		if isbn := isbnOf(listed); isbn != "" {
			return isbn
		}
	}
	return ""
}

func (r Record) bookFormat() reading.Format {
	for _, f := range r.Formats {
		switch {
		case strings.Contains(f.Value, "AudioBook"):
			return reading.FormatAudio
		case strings.Contains(f.Value, "eBook"):
			return reading.FormatEBook
		}
	}
	for _, f := range r.Formats {
		if strings.Contains(f.Value, "/Book/") {
			return reading.FormatPrint
		}
	}
	return reading.FormatUnknown
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (r Record) Edition() reading.BookEdition {
	return reading.BookEdition{
		Title:       r.Title,
		Translators: r.namesWithRole(roleTranslator),
		Publisher:   firstOf(r.Publishers),
		Year:        r.Year,
		Pages:       r.pages(),
		ISBN:        r.isbn(),
		Format:      r.bookFormat(),
		Language:    firstOf(r.Languages),
		ChosenOn:    reading.EditionFromFinna,
	}
}

var (
	bracketedNote = regexp.MustCompile(`\s*\[[^\]]*\]`)
	finnishSuffix = regexp.MustCompile(`[.\s]+(Suomi|Valikoima)\s*$`)
	trailingPunct = regexp.MustCompile(`[\s.]+$`)
)

func cleanOriginalTitle(title string) string {
	title = bracketedNote.ReplaceAllString(title, "")
	title = finnishSuffix.ReplaceAllString(title, "")
	return strings.TrimSpace(trailingPunct.ReplaceAllString(title, ""))
}

func OriginalTitleAmong(records []Record) string {
	var agreed string
	for _, r := range records {
		for _, uniform := range r.UniformTitles {
			title := cleanOriginalTitle(uniform)
			if title == "" {
				continue
			}
			if agreed != "" && reading.Normalized(agreed) != reading.Normalized(title) {
				return ""
			}
			agreed = title
		}
	}
	return agreed
}

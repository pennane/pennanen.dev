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

func validISBN(isbn string) bool {
	switch len(isbn) {
	case 10:
		return validISBN10(isbn)
	case 13:
		return validISBN13(isbn)
	}
	return false
}

func validISBN10(isbn string) bool {
	sum := 0
	for i, digit := range isbn {
		value := int(digit - '0')
		if digit == 'X' && i == 9 {
			value = 10
		} else if digit < '0' || digit > '9' {
			return false
		}
		sum += value * (10 - i)
	}
	return sum%11 == 0
}

func validISBN13(isbn string) bool {
	sum := 0
	for i, digit := range isbn {
		if digit < '0' || digit > '9' {
			return false
		}
		weight := 1
		if i%2 == 1 {
			weight = 3
		}
		sum += int(digit-'0') * weight
	}
	return sum%10 == 0
}

func (r Record) hasISBN(isbn string) bool {
	return slices.ContainsFunc(r.ISBNs, func(listed string) bool { return isbnOf(listed) == isbn })
}

const (
	roleWriter = "kirjoittaja"
	roleNone   = ""
)

var translatorRoles = []string{"kääntäjä", "suom"}

var noteOnAName = regexp.MustCompile(`\s*\([^)]*\)|\s*\[[^\]]*\]`)

func personName(listed string) string {
	return firstNameFirst(strings.TrimSpace(noteOnAName.ReplaceAllString(listed, "")))
}

func firstNameFirst(name string) string {
	last, first, found := strings.Cut(name, ",")
	if !found {
		return strings.TrimSpace(name)
	}
	return strings.TrimSpace(first) + " " + strings.TrimSpace(last)
}

func (c contributor) roles() []string {
	var roles []string
	for _, role := range strings.Split(c.Role, ",") {
		roles = append(roles, strings.TrimSuffix(strings.TrimSpace(strings.ToLower(role)), "."))
	}
	return roles
}

func (c contributor) hasAnyRole(wanted ...string) bool {
	return slices.ContainsFunc(c.roles(), func(role string) bool { return slices.Contains(wanted, role) })
}

func (r Record) peopleWhere(matches func(contributor) bool) []string {
	var names []string
	seen := map[string]bool{}
	for _, c := range r.NonPresenterAuthors {
		name := personName(c.Name)
		if !matches(c) || seen[reading.Normalized(name)] {
			continue
		}
		seen[reading.Normalized(name)] = true
		names = append(names, name)
	}
	return names
}

func (r Record) translators() []string {
	return r.peopleWhere(func(c contributor) bool { return c.hasAnyRole(translatorRoles...) })
}

func (r Record) Writers() []string {
	if named := r.peopleWhere(func(c contributor) bool { return c.hasAnyRole(roleWriter) }); len(named) > 0 {
		return named
	}
	translators := r.translators()
	return r.peopleWhere(func(c contributor) bool {
		return c.hasAnyRole(roleNone) && !slices.ContainsFunc(translators, func(t string) bool {
			return reading.Normalized(t) == reading.Normalized(personName(c.Name))
		})
	})
}

var (
	onlinePages  = regexp.MustCompile(`\((\d+) sivua\)`)
	printedPages = regexp.MustCompile(`(?i)^\s*(?:[ivxlcdm]+,\s*)?(\d+)\s*(?:$|,|\[|s\b|sivua\b|sivu\b)`)
)

func pagesIn(description string) int {
	for _, pattern := range []*regexp.Regexp{onlinePages, printedPages} {
		if m := pattern.FindStringSubmatch(description); m != nil {
			pages, _ := strconv.Atoi(m[1])
			return pages
		}
	}
	return 0
}

func (r Record) pages() int {
	for _, description := range r.PhysicalDescriptions {
		if pages := pagesIn(description); pages > 0 {
			return pages
		}
	}
	return 0
}

func (r Record) isbn() string {
	for _, listed := range r.ISBNs {
		if isbn := isbnOf(listed); validISBN(isbn) {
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
		Translators: r.translators(),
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
	finnishSuffix = regexp.MustCompile(`(?i)(?:[.,]\s*|\s+)(?:suomi|valikoima)\s*$`)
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

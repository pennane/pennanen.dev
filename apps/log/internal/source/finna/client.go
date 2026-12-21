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
	return slices.DeleteFunc(records, func(r Record) bool { return !r.HasISBN(isbn13) }), nil
}

func (c *Client) Search(ctx context.Context, query string) ([]Record, error) {
	records, err := c.records(ctx, url.Values{"lookfor": {query}, "type": {"AllFields"}})
	if err != nil {
		return nil, fmt.Errorf("finna search %q: %w", query, err)
	}
	return records, nil
}

var ErrNoRecord = errors.New("finna has no such record")

func (c *Client) Record(ctx context.Context, id string) (Record, error) {
	records, err := c.recordsAt(ctx, "/v1/record", url.Values{"id": {id}})
	var status statusError
	if errors.As(err, &status) && status == http.StatusNotFound {
		return Record{}, fmt.Errorf("finna record %s: %w", id, ErrNoRecord)
	}
	if err != nil {
		return Record{}, fmt.Errorf("finna record %s: %w", id, err)
	}
	at := slices.IndexFunc(records, func(r Record) bool { return r.ID == id })
	if at < 0 {
		return Record{}, fmt.Errorf("finna record %s: %w", id, ErrNoRecord)
	}
	return records[at], nil
}

func (c *Client) records(ctx context.Context, q url.Values) ([]Record, error) {
	q.Set("limit", recordLimit)
	return c.recordsAt(ctx, "/v1/search", q)
}

func (c *Client) recordsAt(ctx context.Context, path string, q url.Values) ([]Record, error) {
	q["field[]"] = requestedFields
	var body struct {
		Records []Record `json:"records"`
	}
	if err := c.getJSON(ctx, path+"?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	return body.Records, nil
}

type statusError int

func (s statusError) Error() string { return fmt.Sprintf("status %d", int(s)) }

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
		return statusError(res.StatusCode)
	}
	return json.Unmarshal(body, into)
}

func (r Record) HasISBN(isbn13 string) bool {
	return isbn13 != "" && slices.ContainsFunc(r.ISBNs, func(listed string) bool {
		return reading.ISBNDigits(listed) == isbn13 || reading.ISBN13(listed) == isbn13
	})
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

func (r Record) namedWriters() []string {
	return r.peopleWhere(func(c contributor) bool { return c.hasAnyRole(roleWriter) })
}

func (r Record) translators() []string {
	writers := r.namedWriters()
	return r.peopleWhere(func(c contributor) bool {
		return c.hasAnyRole(translatorRoles...) && !isAmong(writers, personName(c.Name))
	})
}

func isAmong(names []string, name string) bool {
	return slices.ContainsFunc(names, func(other string) bool { return reading.Normalized(other) == reading.Normalized(name) })
}

func (r Record) LeadingWriters() []string {
	if named := r.namedWriters(); len(named) > 0 {
		return named
	}
	if len(r.NonPresenterAuthors) == 0 {
		return nil
	}
	first := personName(r.NonPresenterAuthors[0].Name)
	if !isAmong(r.Writers(), first) {
		return nil
	}
	return []string{first}
}

func (r Record) Writers() []string {
	if named := r.namedWriters(); len(named) > 0 {
		return named
	}
	return r.PeopleWithoutARole()
}

func (r Record) PeopleWithoutARole() []string {
	translators := r.translators()
	return r.peopleWhere(func(c contributor) bool {
		return c.hasAnyRole(roleNone) && !isAmong(translators, personName(c.Name))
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
		if isbn := reading.ISBNDigits(listed); reading.ValidISBN(isbn) {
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
	bracketedNote    = regexp.MustCompile(`\s*\[[^\]]*\]`)
	finnishSuffix    = regexp.MustCompile(`(?i)(?:[.,]\s*|\s+)suomi\s*(?:\([^)]*\))?\s*$`)
	selectionSuffix  = regexp.MustCompile(`(?i)(?:[.,]\s*|\s+)valikoima\s*$`)
	spaceBeforeColon = regexp.MustCompile(`\s+:`)
	trailingPunct    = regexp.MustCompile(`[\s.]+$`)
)

func (r Record) isTranslated() bool {
	return len(r.translators()) > 0
}

func (r Record) originalTitle(uniform string) string {
	title := bracketedNote.ReplaceAllString(uniform, "")
	title = finnishSuffix.ReplaceAllString(title, "")
	if selectionSuffix.MatchString(title) && r.isTranslated() {
		return ""
	}
	title = selectionSuffix.ReplaceAllString(title, "")
	title = spaceBeforeColon.ReplaceAllString(title, ":")
	return strings.TrimSpace(trailingPunct.ReplaceAllString(title, ""))
}

func OriginalTitleAmong(records []Record) string {
	var agreed string
	for _, r := range records {
		for _, uniform := range r.UniformTitles {
			title := r.originalTitle(uniform)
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

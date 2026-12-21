package wikidata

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
)

const userAgent = "pennanen.dev log"

const authorsPerWorksRequest = 45

const longestWait = time.Minute

const waitWhenNotToldHowLong = 10 * time.Second

var ErrBusy = errors.New("wikidata asked to slow down")

type Client struct {
	HTTP    *http.Client
	BaseURL string
	Wait    func(ctx context.Context, d time.Duration) error
}

func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		BaseURL: "https://query.wikidata.org",
		Wait:    waitFor,
	}
}

func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type Work struct {
	ID, AuthorID, EnglishTitle, OriginalTitle, FirstYear string
	Titles                                               []string
	Sitelinks                                            int
}

type Person struct {
	ID, Name, Born, Died, Country string
}

type binding struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Language string `json:"xml:lang"`
}

type row map[string]binding

func (r row) id(name string) string {
	value := r[name].Value
	return value[strings.LastIndex(value, "/")+1:]
}

func (c *Client) ask(ctx context.Context, query string) ([]row, error) {
	res, err := c.post(ctx, query)
	if err != nil {
		return nil, err
	}
	if res.status == http.StatusTooManyRequests {
		if err := c.Wait(ctx, res.retryAfter); err != nil {
			return nil, err
		}
		if res, err = c.post(ctx, query); err != nil {
			return nil, err
		}
		if res.status == http.StatusTooManyRequests {
			return nil, ErrBusy
		}
	}
	if res.status != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.status)
	}
	var body struct {
		Results struct {
			Bindings []row `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(res.body, &body); err != nil {
		return nil, err
	}
	return body.Results.Bindings, nil
}

type answer struct {
	status     int
	body       []byte
	retryAfter time.Duration
}

func (c *Client) post(ctx context.Context, query string) (answer, error) {
	form := url.Values{"query": {query}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/sparql", strings.NewReader(form.Encode()))
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.HTTP.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return answer{}, fmt.Errorf("%s request failed: %w", urlErr.Op, urlErr.Err)
		}
		return answer{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return answer{}, err
	}
	return answer{status: res.StatusCode, body: body, retryAfter: retryAfter(res.Header.Get("Retry-After"))}, nil
}

func retryAfter(header string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || seconds < 0 {
		return waitWhenNotToldHowLong
	}
	return min(time.Duration(seconds)*time.Second, longestWait)
}

var sparqlEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

func sparqlString(s string) string {
	return `"` + sparqlEscapes.Replace(s) + `"`
}

var itemID = regexp.MustCompile(`^Q[0-9]+$`)

func itemValues(ids []string) (string, error) {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		if !itemID.MatchString(id) {
			return "", fmt.Errorf("%q is not a wikidata item id", id)
		}
		values = append(values, "wd:"+id)
	}
	return strings.Join(values, " "), nil
}

func (c *Client) Authors(ctx context.Context, names []string) (map[string][]string, error) {
	found := map[string][]string{}
	if len(names) == 0 {
		return found, nil
	}
	var labels []string
	for _, name := range names {
		labels = append(labels, sparqlString(name)+"@en", sparqlString(name)+"@mul")
	}
	query := `SELECT DISTINCT ?n ?a WHERE { VALUES ?n { ` + strings.Join(labels, " ") + ` }
		?a rdfs:label|skos:altLabel ?n . ?a wdt:P31 wd:Q5 . FILTER EXISTS { ?w wdt:P50 ?a } }`
	rows, err := c.ask(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("wikidata authors: %w", err)
	}
	for _, r := range rows {
		name, id := r["n"].Value, r.id("a")
		if name == "" || id == "" || slices.Contains(found[name], id) {
			continue
		}
		found[name] = append(found[name], id)
	}
	return found, nil
}

func (c *Client) WorksOf(ctx context.Context, authorIDs []string) ([]Work, error) {
	var works []Work
	for batch := range slices.Chunk(authorIDs, authorsPerWorksRequest) {
		values, err := itemValues(batch)
		if err != nil {
			return nil, err
		}
		query := `SELECT ?w ?a ?k ?v WHERE { VALUES ?a { ` + values + ` }
			?w wdt:P50 ?a . FILTER NOT EXISTS { ?w wdt:P629 ?edited }
			{ ?w rdfs:label ?v FILTER(lang(?v) IN ("fi","en","mul")) BIND(CONCAT("label-",lang(?v)) AS ?k) }
			UNION { ?w skos:altLabel ?v FILTER(lang(?v) IN ("fi","en","mul")) BIND(CONCAT("alt-",lang(?v)) AS ?k) }
			UNION { ?w wdt:P1476 ?v BIND("orig" AS ?k) }
			UNION { ?w wdt:P577 ?date BIND(STR(YEAR(?date)) AS ?v) BIND("year" AS ?k) }
			UNION { ?w wdt:P407 ?language . ?language wdt:P424 ?v BIND("lang" AS ?k) }
			UNION { ?w wikibase:sitelinks ?links BIND(STR(?links) AS ?v) BIND("links" AS ?k) } }`
		rows, err := c.ask(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("wikidata works: %w", err)
		}
		works = append(works, worksFrom(rows)...)
	}
	return works, nil
}

type workKey struct{ work, author string }

type workFacts struct {
	labels    map[string][]string
	originals []binding
	languages []string
	years     []int
	sitelinks int
}

func worksFrom(rows []row) []Work {
	facts := map[workKey]*workFacts{}
	for _, r := range rows {
		key := workKey{r.id("w"), r.id("a")}
		kind, value := r["k"].Value, r["v"].Value
		if key.work == "" || key.author == "" || kind == "" || value == "" {
			continue
		}
		f := facts[key]
		if f == nil {
			f = &workFacts{labels: map[string][]string{}}
			facts[key] = f
		}
		switch kind {
		case "orig":
			f.originals = append(f.originals, r["v"])
		case "lang":
			f.languages = append(f.languages, value)
		case "year":
			if year, err := strconv.Atoi(value); err == nil {
				f.years = append(f.years, year)
			}
		case "links":
			if links, err := strconv.Atoi(value); err == nil {
				f.sitelinks = max(f.sitelinks, links)
			}
		default:
			f.labels[kind] = append(f.labels[kind], value)
		}
	}
	works := make([]Work, 0, len(facts))
	for key, f := range facts {
		works = append(works, f.work(key))
	}
	slices.SortFunc(works, func(a, b Work) int {
		return strings.Compare(a.ID+" "+a.AuthorID, b.ID+" "+b.AuthorID)
	})
	return works
}

func (f *workFacts) work(key workKey) Work {
	work := Work{
		ID:            key.work,
		AuthorID:      key.author,
		EnglishTitle:  firstLabel(f.labels["label-en"], f.labels["label-mul"]),
		OriginalTitle: f.originalTitle(),
		Sitelinks:     f.sitelinks,
	}
	if len(f.years) > 0 {
		work.FirstYear = strconv.Itoa(slices.Min(f.years))
	}
	for _, labels := range f.labels {
		work.Titles = append(work.Titles, labels...)
	}
	for _, original := range f.originals {
		work.Titles = append(work.Titles, original.Value)
	}
	slices.Sort(work.Titles)
	work.Titles = slices.Compact(work.Titles)
	return work
}

func firstLabel(preferred ...[]string) string {
	for _, labels := range preferred {
		if len(labels) > 0 {
			return labels[0]
		}
	}
	return ""
}

func (f *workFacts) originalTitle() string {
	titles := distinctValues(f.originals, func(binding) bool { return true })
	if len(titles) == 1 {
		return titles[0]
	}
	inTheWorksLanguage := distinctValues(f.originals, func(b binding) bool { return slices.Contains(f.languages, b.Language) })
	if len(inTheWorksLanguage) == 1 {
		return inTheWorksLanguage[0]
	}
	return ""
}

func distinctValues(bindings []binding, keep func(binding) bool) []string {
	var values []string
	for _, b := range bindings {
		if keep(b) && !slices.Contains(values, b.Value) {
			values = append(values, b.Value)
		}
	}
	return values
}

func (c *Client) AuthorDetails(ctx context.Context, authorIDs []string) (map[string]Person, error) {
	people := map[string]Person{}
	for batch := range slices.Chunk(authorIDs, authorsPerWorksRequest) {
		values, err := itemValues(batch)
		if err != nil {
			return nil, err
		}
		query := `SELECT ?a ?k ?v WHERE { VALUES ?a { ` + values + ` }
			{ ?a rdfs:label ?v FILTER(lang(?v) IN ("en","mul")) BIND(CONCAT("label-",lang(?v)) AS ?k) }
			UNION { ?a wdt:P569 ?date BIND(STR(YEAR(?date)) AS ?v) BIND("born" AS ?k) }
			UNION { ?a wdt:P570 ?date BIND(STR(YEAR(?date)) AS ?v) BIND("died" AS ?k) }
			UNION { ?a wdt:P27 ?country . ?country rdfs:label ?v FILTER(lang(?v) = "en") BIND("country" AS ?k) } }`
		rows, err := c.ask(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("wikidata author details: %w", err)
		}
		for id, person := range peopleFrom(rows) {
			people[id] = person
		}
	}
	return people, nil
}

func peopleFrom(rows []row) map[string]Person {
	values := map[string]map[string][]string{}
	for _, r := range rows {
		id, kind, value := r.id("a"), r["k"].Value, r["v"].Value
		if id == "" || kind == "" || value == "" {
			continue
		}
		if values[id] == nil {
			values[id] = map[string][]string{}
		}
		values[id][kind] = append(values[id][kind], value)
	}
	people := make(map[string]Person, len(values))
	for id, v := range values {
		people[id] = Person{
			ID:      id,
			Name:    firstLabel(v["label-en"], v["label-mul"]),
			Born:    earliestYear(v["born"]),
			Died:    earliestYear(v["died"]),
			Country: onlyValue(v["country"]),
		}
	}
	return people
}

func earliestYear(values []string) string {
	var years []int
	for _, value := range values {
		if year, err := strconv.Atoi(value); err == nil {
			years = append(years, year)
		}
	}
	if len(years) == 0 {
		return ""
	}
	return strconv.Itoa(slices.Min(years))
}

func onlyValue(values []string) string {
	distinct := slices.Compact(slices.Sorted(slices.Values(values)))
	if len(distinct) != 1 {
		return ""
	}
	return distinct[0]
}

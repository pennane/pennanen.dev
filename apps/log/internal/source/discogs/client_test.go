package discogs

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const foldersBody = `{"folders":[{"id":0,"name":"All"},{"id":1,"name":"Uncategorized"},{"id":7,"name":"For sale"}]}`

func copyBody(instance, release, folder int, pages int) string {
	return fmt.Sprintf(`{"pagination":{"pages":%d},"releases":[{"id":%d,"instance_id":%d,"folder_id":%d,"date_added":"2021-05-10T08:38:44-07:00","basic_information":{"id":%d,"master_id":5,"title":"Album %d","year":1999,"artists":[{"id":3,"name":"Band"}],"formats":[{"name":"Vinyl","qty":"1","descriptions":["LP"]}],"labels":[{"name":"Label","catno":"CAT-1"}],"cover_image":"https://img.example/%d.jpg"}}]}`,
		pages, release, instance, folder, release, release, release)
}

func newClient(server *httptest.Server) *Client {
	client := NewClient("ap", "t")
	client.BaseURL = server.URL
	client.RequestInterval = 0
	client.RateLimitWait = 0
	return client
}

func TestRateLimitedRequestIsRetriedOnce(t *testing.T) {
	answers := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers++
		if answers == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"year":1986}`)
	}))
	defer server.Close()
	year, err := newClient(server).OriginalYear(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if year != 1986 || answers != 2 {
		t.Fatalf("year = %d, answers = %d", year, answers)
	}
}

func TestRateLimitedRetryThatIsRateLimitedFails(t *testing.T) {
	answers := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	_, err := newClient(server).OriginalYear(context.Background(), 5)
	if err == nil || !strings.Contains(err.Error(), "status 429") || answers != 2 {
		t.Fatalf("err = %v, answers = %d", err, answers)
	}
}

func TestRateLimitWaitFollowsRetryAfter(t *testing.T) {
	header := http.Header{}
	header.Set("Retry-After", "7")
	if wait := rateLimitWait(header, time.Minute); wait != 7*time.Second {
		t.Errorf("wait = %v", wait)
	}
	header.Set("Retry-After", "3600")
	if wait := rateLimitWait(header, time.Minute); wait != 5*time.Minute {
		t.Errorf("capped wait = %v", wait)
	}
	if wait := rateLimitWait(http.Header{}, time.Minute); wait != time.Minute {
		t.Errorf("wait without header = %v", wait)
	}
}

func TestCollectionReadsEveryPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/collection/folders"):
			fmt.Fprint(w, foldersBody)
		case r.URL.Query().Get("page") == "2":
			fmt.Fprint(w, copyBody(12, 22, 1, 2))
		default:
			fmt.Fprint(w, copyBody(11, 21, 1, 2))
		}
	}))
	defer server.Close()
	copies, err := newClient(server).Collection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 2 || copies[0].Release.ID != 21 || copies[1].Release.ID != 22 {
		t.Fatalf("copies = %+v", copies)
	}
	first := copies[0]
	if first.InstanceID != 11 || first.DateAdded != "2021-05-10T08:38:44-07:00" {
		t.Errorf("first = %+v", first)
	}
	if first.Release.CoverURL != "https://img.example/21.jpg" {
		t.Errorf("cover = %q", first.Release.CoverURL)
	}
	if first.Release.MasterID != 5 || first.Release.Labels[0].CatalogueNumber != "CAT-1" || first.Release.Formats[0].Descriptions[0] != "LP" {
		t.Errorf("release = %+v", first.Release)
	}
}

func TestRequestsCarryTokenAndUserAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Discogs token=t" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != "pennanen.dev log" {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		if strings.HasSuffix(r.URL.Path, "/collection/folders") {
			fmt.Fprint(w, foldersBody)
			return
		}
		fmt.Fprint(w, copyBody(11, 21, 1, 1))
	}))
	defer server.Close()
	if _, err := newClient(server).Collection(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCopiesCarryTheirFolderName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/collection/folders"):
			fmt.Fprint(w, foldersBody)
		case r.URL.Query().Get("page") == "2":
			fmt.Fprint(w, copyBody(12, 22, 7, 2))
		default:
			fmt.Fprint(w, copyBody(11, 21, 1, 2))
		}
	}))
	defer server.Close()
	copies, err := newClient(server).Collection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if copies[0].Folder != "" || copies[1].Folder != "For sale" {
		t.Errorf("folders = %q %q", copies[0].Folder, copies[1].Folder)
	}
}

func TestOriginalYearReadsTheMaster(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/masters/5" {
			t.Errorf("path = %q", r.URL.Path)
		}
		fmt.Fprint(w, `{"year": 1967}`)
	}))
	defer server.Close()
	year, err := newClient(server).OriginalYear(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if year != 1967 {
		t.Errorf("year = %d", year)
	}
}

func TestNameVariationsReadTheArtist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/artists/3046567" {
			t.Errorf("path = %q", r.URL.Path)
		}
		fmt.Fprint(w, `{"name": "Jiro Inagaki & Soul Media", "namevariations": ["稲垣次郎とソウル・メディア"]}`)
	}))
	defer server.Close()
	variations, err := newClient(server).NameVariations(context.Background(), 3046567)
	if err != nil {
		t.Fatal(err)
	}
	if len(variations) != 1 || variations[0] != "稲垣次郎とソウル・メディア" {
		t.Errorf("variations = %q", variations)
	}
}

func TestARateLimitedRequestIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	_, err := newClient(server).OriginalYear(context.Background(), 5)
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Errorf("err = %v", err)
	}
}

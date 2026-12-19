package discogs

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	return client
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
	if first.CoverURL != "https://img.example/21.jpg" || first.Release.CoverImage != "" {
		t.Errorf("cover = %q %q", first.CoverURL, first.Release.CoverImage)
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

func TestImageReadsTheBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "bytes")
	}))
	defer server.Close()
	image, err := newClient(server).Image(context.Background(), server.URL+"/a.jpg")
	if err != nil || string(image) != "bytes" {
		t.Errorf("image = %q, %v", image, err)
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

func TestAnImageFromAnotherHostGetsNoToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("authorization = %q", got)
		}
		fmt.Fprint(w, "bytes")
	}))
	defer server.Close()
	if _, err := newClient(server).Image(context.Background(), server.URL+"/a.jpg"); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyDiscogsHostsGetTheToken(t *testing.T) {
	tests := map[string]bool{
		"api.discogs.com":       true,
		"i.discogs.com":         true,
		"discogs.com":           true,
		"DISCOGS.com":           true,
		"evildiscogs.com":       false,
		"discogs.com.evil.test": false,
		"127.0.0.1":             false,
		"":                      false,
	}
	for host, want := range tests {
		if got := sendsToken(host); got != want {
			t.Errorf("sendsToken(%q) = %v, want %v", host, got, want)
		}
	}
}

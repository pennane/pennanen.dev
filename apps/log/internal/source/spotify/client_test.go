package spotify_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type memorySecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func newSecrets(initial map[string]string) *memorySecrets {
	values := map[string]string{}
	for k, v := range initial {
		values[k] = v
	}
	return &memorySecrets{values: values}
}

func (m *memorySecrets) Secret(ctx context.Context, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.values[name]
	if !ok {
		return "", store.ErrNotFound
	}
	return value, nil
}

func (m *memorySecrets) PutSecret(ctx context.Context, name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[name] = value
	return nil
}

func clientAgainst(server *httptest.Server, secrets spotify.Secrets) *spotify.Client {
	c := spotify.NewClient("id", "secret", secrets)
	c.AccountsURL = server.URL
	c.APIURL = server.URL
	c.HTTP = server.Client()
	return c
}

func tokenResponse(w http.ResponseWriter, extra string) {
	fmt.Fprintf(w, `{"access_token":"access","token_type":"Bearer","expires_in":3600%s}`, extra)
}

func TestAuthorizeURLAsksForTheScopes(t *testing.T) {
	c := spotify.NewClient("the-id", "secret", newSecrets(nil))
	parsed, err := url.Parse(c.AuthorizeURL("https://x.test/callback", "state-1"))
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	want := map[string]string{
		"response_type": "code",
		"client_id":     "the-id",
		"redirect_uri":  "https://x.test/callback",
		"state":         "state-1",
		"scope":         "user-top-read user-library-read user-read-recently-played",
	}
	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, q.Get(key), value)
		}
	}
}

func TestConnectStoresTheRefreshToken(t *testing.T) {
	var form url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		form = r.PostForm
		tokenResponse(w, `,"refresh_token":"r1"`)
	}))
	defer server.Close()
	secrets := newSecrets(nil)
	c := clientAgainst(server, secrets)
	if err := c.Connect(context.Background(), "the-code", "https://x.test/callback"); err != nil {
		t.Fatal(err)
	}
	if form.Get("grant_type") != "authorization_code" || form.Get("code") != "the-code" {
		t.Fatalf("form = %v", form)
	}
	if got, _ := secrets.Secret(context.Background(), spotify.RefreshTokenSecret); got != "r1" {
		t.Fatalf("stored refresh token = %q", got)
	}
	connection, err := c.Connection(context.Background())
	if err != nil || connection != spotify.Connected {
		t.Fatalf("connection = %q, %v", connection, err)
	}
}

func TestConnectionIsNotConnectedWithoutAToken(t *testing.T) {
	c := spotify.NewClient("id", "secret", newSecrets(nil))
	connection, err := c.Connection(context.Background())
	if err != nil || connection != spotify.NotConnected {
		t.Fatalf("connection = %q, %v", connection, err)
	}
}

func TestARotatedRefreshTokenReplacesTheStoredOne(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, `,"refresh_token":"r2"`)
			return
		}
		fmt.Fprint(w, `{"items":[],"next":null}`)
	}))
	defer server.Close()
	secrets := newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"})
	c := clientAgainst(server, secrets)
	if _, err := c.TopArtists(context.Background(), spotify.ShortTerm); err != nil {
		t.Fatal(err)
	}
	if got, _ := secrets.Secret(context.Background(), spotify.RefreshTokenSecret); got != "r2" {
		t.Fatalf("stored refresh token = %q, want r2", got)
	}
}

func TestNoOrRevokedTokenIsNotConnected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"invalid_grant"}`)
	}))
	defer server.Close()

	none := clientAgainst(server, newSecrets(nil))
	if _, err := none.TopArtists(context.Background(), spotify.ShortTerm); !errors.Is(err, spotify.ErrNotConnected) {
		t.Fatalf("no secret err = %v", err)
	}
	secrets := newSecrets(map[string]string{spotify.RefreshTokenSecret: "gone"})
	revoked := clientAgainst(server, secrets)
	if _, err := revoked.TopArtists(context.Background(), spotify.ShortTerm); !errors.Is(err, spotify.ErrNotConnected) {
		t.Fatalf("revoked err = %v", err)
	}
	connection, err := revoked.Connection(context.Background())
	if err != nil || connection != spotify.NotConnected {
		t.Fatalf("connection after a revoke = %q, %v", connection, err)
	}
}

func TestTopArtistsFollowsNext(t *testing.T) {
	var server *httptest.Server
	var ranges []string
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/token"):
			tokenResponse(w, "")
		case r.URL.Query().Get("offset") == "2":
			ranges = append(ranges, r.URL.Query().Get("time_range"))
			fmt.Fprint(w, `{"items":[{"id":"c"}],"next":null}`)
		default:
			ranges = append(ranges, r.URL.Query().Get("time_range"))
			fmt.Fprintf(w, `{"items":[{"id":"a"},{"id":"b"}],"next":"%s/me/top/artists?time_range=short_term&limit=50&offset=2"}`, server.URL)
		}
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	artists, err := c.TopArtists(context.Background(), spotify.ShortTerm)
	if err != nil {
		t.Fatal(err)
	}
	if len(artists) != 3 {
		t.Fatalf("artists = %d", len(artists))
	}
	for _, got := range ranges {
		if got != "short_term" {
			t.Fatalf("time_range = %q", got)
		}
	}
}

func TestTopItemsStopAtTheListDepth(t *testing.T) {
	const pages, perPage = 5, 50
	var server *httptest.Server
	requested := 0
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, "")
			return
		}
		requested++
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		items := []string{}
		for i := range perPage {
			items = append(items, fmt.Sprintf(`{"id":"t%d"}`, offset+i))
		}
		next := "null"
		if offset+perPage < pages*perPage {
			next = fmt.Sprintf(`"%s/me/top/tracks?time_range=long_term&limit=50&offset=%d"`, server.URL, offset+perPage)
		}
		fmt.Fprintf(w, `{"items":[%s],"next":%s}`, strings.Join(items, ","), next)
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	tracks, err := c.TopTracks(context.Background(), spotify.LongTerm)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != spotify.TopListDepth || requested != 2 {
		t.Fatalf("tracks = %d over %d pages, want %d over 2", len(tracks), requested, spotify.TopListDepth)
	}
}

func TestTooManyRequestsWaitsAndRetries(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, "")
			return
		}
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"items":[{"id":"a"}],"next":null}`)
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	artists, err := c.TopArtists(context.Background(), spotify.LongTerm)
	if err != nil || len(artists) != 1 || calls != 2 {
		t.Fatalf("artists = %d, calls = %d, err = %v", len(artists), calls, err)
	}
}

func TestAlbumsAreFetchedTwentyAtATime(t *testing.T) {
	var batches []int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, "")
			return
		}
		ids := strings.Split(r.URL.Query().Get("ids"), ",")
		batches = append(batches, len(ids))
		items := make([]string, len(ids))
		for i, id := range ids {
			items[i] = fmt.Sprintf(`{"id":%q}`, id)
		}
		fmt.Fprintf(w, `{"albums":[%s]}`, strings.Join(items, ","))
	}))
	defer server.Close()
	ids := make([]string, 45)
	for i := range ids {
		ids[i] = fmt.Sprintf("a%d", i)
	}
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	albums, err := c.Albums(context.Background(), ids)
	if err != nil || len(albums) != 45 {
		t.Fatalf("albums = %d, %v", len(albums), err)
	}
	if fmt.Sprint(batches) != "[20 20 5]" {
		t.Fatalf("batches = %v", batches)
	}
}

func (m *memorySecrets) DeleteSecret(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, name)
	return nil
}

type failingPuts struct{ *memorySecrets }

func (failingPuts) PutSecret(ctx context.Context, name, value string) error {
	return errors.New("disk full")
}

func TestARotatedTokenThatCannotBeStoredIsNotCached(t *testing.T) {
	tokenCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenCalls++
			tokenResponse(w, `,"refresh_token":"r2"`)
			return
		}
		fmt.Fprint(w, `{"items":[],"next":null}`)
	}))
	defer server.Close()
	c := clientAgainst(server, failingPuts{newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"})})
	for range 2 {
		if _, err := c.TopArtists(context.Background(), spotify.ShortTerm); err == nil {
			t.Fatal("expected an error")
		}
	}
	if tokenCalls != 2 {
		t.Fatalf("token calls = %d, want 2", tokenCalls)
	}
}

func TestBatchesBeforeAFailingOneAreKept(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, "")
			return
		}
		calls++
		if calls == 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		ids := strings.Split(r.URL.Query().Get("ids"), ",")
		items := make([]string, len(ids))
		for i, id := range ids {
			items[i] = fmt.Sprintf(`{"id":%q}`, id)
		}
		fmt.Fprintf(w, `{"albums":[%s]}`, strings.Join(items, ","))
	}))
	defer server.Close()
	ids := make([]string, 25)
	for i := range ids {
		ids[i] = fmt.Sprintf("a%d", i)
	}
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	albums, err := c.Albums(context.Background(), ids)
	if err == nil || len(albums) != 20 {
		t.Fatalf("albums = %d, err = %v", len(albums), err)
	}
}

func TestAWaitLongerThanTheCapIsAnErrorNamingIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, "")
			return
		}
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	_, err := c.TopArtists(context.Background(), spotify.LongTerm)
	if err == nil || !strings.Contains(err.Error(), "1h0m0s") {
		t.Fatalf("err = %v", err)
	}
}

func TestAConnectThatCannotStoreTheTokenDoesNotCacheIt(t *testing.T) {
	apiCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenResponse(w, `,"refresh_token":"r1"`)
			return
		}
		apiCalls++
		fmt.Fprint(w, `{"items":[],"next":null}`)
	}))
	defer server.Close()
	c := clientAgainst(server, failingPuts{newSecrets(nil)})
	if err := c.Connect(context.Background(), "code", "https://x.test/callback"); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := c.TopArtists(context.Background(), spotify.ShortTerm); !errors.Is(err, spotify.ErrNotConnected) {
		t.Fatalf("err = %v", err)
	}
}

func TestARefusedCodeIsTypedAndOtherFailuresAreNot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"invalid_grant"}`)
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(nil))
	if err := c.Connect(context.Background(), "bad", "https://x.test/callback"); !errors.Is(err, spotify.ErrCodeRefused) {
		t.Fatalf("err = %v", err)
	}
}

func TestAnUnauthorizedAccessTokenIsRefreshedOnceThenNotConnected(t *testing.T) {
	tokenCalls, apiCalls := 0, 0
	rejectAll := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/token") {
			tokenCalls++
			tokenResponse(w, "")
			return
		}
		apiCalls++
		if rejectAll || apiCalls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"items":[{"id":"a"}],"next":null}`)
	}))
	defer server.Close()
	c := clientAgainst(server, newSecrets(map[string]string{spotify.RefreshTokenSecret: "r1"}))
	artists, err := c.TopArtists(context.Background(), spotify.ShortTerm)
	if err != nil || len(artists) != 1 || tokenCalls != 2 {
		t.Fatalf("artists = %d, token calls = %d, err = %v", len(artists), tokenCalls, err)
	}
	rejectAll = true
	if _, err := c.TopArtists(context.Background(), spotify.ShortTerm); !errors.Is(err, spotify.ErrNotConnected) {
		t.Fatalf("err = %v", err)
	}
}

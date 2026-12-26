package api_test

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/backup"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const token = "secret"

func openStore(t *testing.T, d *sql.DB) *store.Store {
	t.Helper()
	if err := take.WriteKindStatuses(context.Background(), d, kind.All()); err != nil {
		t.Fatal(err)
	}
	return store.Open(d)
}

func newServerWithDB(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	pictures := imagesBucket(t, nil, nil)
	srv := httptest.NewServer((&api.Server{Store: openStore(t, d), AdminToken: token, Images: pictures}).Handler())
	t.Cleanup(srv.Close)
	return srv, d
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv, _ := newServerWithDB(t)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, auth, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestAdminRequiresToken(t *testing.T) {
	srv := newServer(t)
	if status, _ := call(t, srv, "GET", "/admin/kinds", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: %d", status)
	}
	if status, _ := call(t, srv, "GET", "/admin/kinds", "wrong", ""); status != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", status)
	}
	if status, body := call(t, srv, "GET", "/admin/kinds", token, ""); status != http.StatusOK || !strings.Contains(body, `"game"`) {
		t.Errorf("kinds: %d %s", status, body)
	}
}

func TestPublicShowsOnlyWhatIsPublic(t *testing.T) {
	srv := newServer(t)
	status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"game","title":"Outer Wilds"}`)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	var created struct{ ID int64 }
	json.Unmarshal([]byte(body), &created)
	id := itoa(created.ID)

	if status, _ := call(t, srv, "GET", "/public/items/game/outer-wilds", "", ""); status != http.StatusNotFound {
		t.Errorf("private item visible: %d", status)
	}

	call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token,
		`{"status":"finished","visibility":"public","blurb":"go play it","prose":"**2024-01-02** the ending","scores":{"prestige":"s"},"addTags":["favorite/all-time"]}`)

	status, body = call(t, srv, "GET", "/public/items/game/outer-wilds", "", "")
	if status != http.StatusOK {
		t.Fatalf("public: %d %s", status, body)
	}
	for _, leaked := range []string{"claims"} {
		if strings.Contains(body, leaked) {
			t.Errorf("public item leaks %q: %s", leaked, body)
		}
	}
	for _, shown := range []string{"go play it", "the ending", `"prestige":"s"`, "favorite/all-time"} {
		if !strings.Contains(body, shown) {
			t.Errorf("public item misses %q: %s", shown, body)
		}
	}
	if status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"status":"watched"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("game accepted a movie status: %d %s", status, body)
	}
}

func TestPublicListCountsProseWordsWithoutTheProse(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Outer Wilds", `{"status":"finished","prose":"the **ending** made me  cry\n\nagain"}`)
	createGame(t, srv, "Hades", `{"status":"finished"}`)

	_, body := call(t, srv, "GET", "/public/items?kind=game&limit=500", "", "")
	var items []struct {
		Slug       string
		Prose      string
		ProseWords int
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("list: %v %s", err, body)
	}
	words := map[string]int{}
	for _, item := range items {
		if item.Prose != "" {
			t.Errorf("list carries prose for %s", item.Slug)
		}
		words[item.Slug] = item.ProseWords
	}
	if words["outer-wilds"] != 6 || words["hades"] != 0 {
		t.Errorf("prose words = %v", words)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestPublicItemsNeverIncludeDismissed(t *testing.T) {
	srv := newServer(t)
	id := createGame(t, srv, "Wallpaper Engine", `{"status":"finished","visibility":"public","scores":{"prestige":"s"}}`)
	if _, body := call(t, srv, "GET", "/public/items?kind=game&limit=500", "", ""); !strings.Contains(body, "wallpaper-engine") {
		t.Fatalf("public before dismissing: %s", body)
	}
	if status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"status":"dismissed"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("dismissed as a status: %d %s", status, body)
	}
	status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"dismissal":"dismissed"}`)
	if status != http.StatusOK || !strings.Contains(body, `"dismissedAt":"`) {
		t.Fatalf("dismiss: %d %s", status, body)
	}
	if status, _ := call(t, srv, "GET", "/public/items/game/wallpaper-engine", "", ""); status != http.StatusNotFound {
		t.Errorf("dismissed item visible: %d", status)
	}
	if _, body := call(t, srv, "GET", "/public/items?limit=500", "", ""); strings.Contains(body, "wallpaper-engine") {
		t.Errorf("dismissed item listed: %s", body)
	}
	if _, body := call(t, srv, "GET", "/public/presentation", "", ""); strings.Contains(body, `"game":{`) {
		t.Errorf("a kind with only a dismissed item is presented: %s", body)
	}
	if _, body := call(t, srv, "GET", "/admin/items?kind=game", token, ""); strings.Contains(body, "wallpaper-engine") {
		t.Errorf("dismissed item in the admin list: %s", body)
	}
	for _, path := range []string{"/admin/items?kind=game&dismissal=dismissed", "/admin/entries?kind=game&dismissal=dismissed"} {
		if _, body := call(t, srv, "GET", path, token, ""); !strings.Contains(body, "Wallpaper Engine") && !strings.Contains(body, "wallpaper-engine") {
			t.Errorf("%s misses the dismissed item: %s", path, body)
		}
	}
	if status, _ := call(t, srv, "GET", "/public/items?kind=game&limit=500&dismissal=dismissed", "", ""); status != http.StatusOK {
		t.Errorf("public ignores the filter: %d", status)
	}
	if _, body := call(t, srv, "GET", "/public/items?kind=game&limit=500&dismissal=dismissed", "", ""); strings.Contains(body, "wallpaper-engine") {
		t.Errorf("public dismissed filter leaks: %s", body)
	}
}

func TestAnEntryTellsWhoDecidedIt(t *testing.T) {
	srv := newServer(t)
	id := createGame(t, srv, "Hades", `{"status":"finished","addTags":["comfort"]}`)
	_, body := call(t, srv, "GET", "/admin/items/"+id, token, "")
	for _, shown := range []string{`"status":"finished"`, `"statusDecidedBy":"ap"`, `"statusChoice":{"status":"finished","chosenAt":"`, `"standing":"decides"`, `"statusProposals":[]`, `"tags":["comfort"]`, `"tagsFromRules":{}`, `"loggedBy":"ap"`, `"suggestions":[]`} {
		if !strings.Contains(body, shown) {
			t.Errorf("item misses %s: %s", shown, body)
		}
	}
	for _, gone := range []string{"statusSetBy", "tagsAddedBySources", `"hint"`, "dismissedAt"} {
		if strings.Contains(body, gone) {
			t.Errorf("item still says %s: %s", gone, body)
		}
	}
}

func TestItemsFilterBySuggestingRule(t *testing.T) {
	srv, d := newServerWithDB(t)
	hinted := createGame(t, srv, "Card Farm", `{"blurb":""}`)
	createGame(t, srv, "Hades", `{"blurb":""}`)
	if _, err := d.Exec(`INSERT INTO proposal (item_id, source, rule, subject, value, strength) VALUES (?, 'steam', 'likely-idled', 'tag', 'idled', 'suggesting')`, hinted); err != nil {
		t.Fatal(err)
	}
	_, body := call(t, srv, "GET", "/admin/items?suggested=likely-idled", token, "")
	var items []struct {
		Slug        string
		Suggestions []struct{ Rule, Subject, Value string }
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Slug != "card-farm" || len(items[0].Suggestions) != 1 || items[0].Suggestions[0].Rule != "likely-idled" {
		t.Errorf("suggested items: %s", body)
	}
}

func createGame(t *testing.T, srv *httptest.Server, title, entry string) string {
	t.Helper()
	status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"game","title":"`+title+`"}`)
	if status != http.StatusCreated {
		t.Fatalf("create %s: %d %s", title, status, body)
	}
	var created struct{ ID int64 }
	json.Unmarshal([]byte(body), &created)
	id := itoa(created.ID)
	if status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, entry); status != http.StatusOK {
		t.Fatalf("entry %s: %d %s", title, status, body)
	}
	return id
}

func TestPlayedGamesArePublicByDefault(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Hades", `{"status":"finished"}`)
	createGame(t, srv, "Forgotten", `{"status":"maybe-played"}`)
	createGame(t, srv, "Backlog", `{"status":"never-played"}`)
	createGame(t, srv, "Hidden", `{"status":"played","visibility":"private"}`)
	call(t, srv, "POST", "/admin/items", token, `{"kind":"game","title":"Unsorted"}`)

	_, body := call(t, srv, "GET", "/public/items?kind=game&limit=500", "", "")
	for _, slug := range []string{"hades", "forgotten"} {
		if !strings.Contains(body, `"slug":"`+slug+`"`) {
			t.Errorf("%s not listed: %s", slug, body)
		}
	}
	for _, slug := range []string{"backlog", "hidden", "unsorted"} {
		if strings.Contains(body, `"slug":"`+slug+`"`) {
			t.Errorf("%s listed: %s", slug, body)
		}
	}
	if status, _ := call(t, srv, "GET", "/public/items/game/backlog", "", ""); status != http.StatusNotFound {
		t.Errorf("never-played page: %d", status)
	}
	if status, body := call(t, srv, "GET", "/public/kinds/game", "", ""); status != http.StatusOK || body != `{"name":"game","shown":2,"untriaged":1}`+"\n" {
		t.Errorf("kind: %d %q", status, body)
	}
	if status, _ := call(t, srv, "GET", "/public/kinds/nope", "", ""); status != http.StatusNotFound {
		t.Errorf("unknown kind: %d", status)
	}
}

func TestNeedsScoreListsPlayedGamesWithoutScores(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Rated", `{"status":"finished","scores":{"prestige":"a"}}`)
	createGame(t, srv, "Unrated", `{"status":"played"}`)
	createGame(t, srv, "Forgotten", `{"status":"maybe-played"}`)
	_, body := call(t, srv, "GET", "/admin/items?needs=score", token, "")
	var views []struct{ Slug string }
	json.Unmarshal([]byte(body), &views)
	if len(views) != 1 || views[0].Slug != "unrated" {
		t.Errorf("needs score: %s", body)
	}
}

func TestTimeSpentIsApsWord(t *testing.T) {
	srv := newServer(t)
	id := createGame(t, srv, "Hades", `{"status":"finished","timeSpent":"too-much"}`)
	if _, body := call(t, srv, "GET", "/public/items/game/hades", "", ""); !strings.Contains(body, `"timeSpent":"too-much"`) {
		t.Errorf("public: %s", body)
	}
	if status, _ := call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"timeSpent":"forever"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("unknown choice: %d", status)
	}
	call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"blurb":"x"}`)
	if _, body := call(t, srv, "GET", "/public/items/game/hades", "", ""); !strings.Contains(body, `"timeSpent":"too-much"`) {
		t.Errorf("kept when not mentioned: %s", body)
	}
	call(t, srv, "PATCH", "/admin/items/"+id+"/entry", token, `{"timeSpent":""}`)
	if _, body := call(t, srv, "GET", "/public/items/game/hades", "", ""); strings.Contains(body, "timeSpent") {
		t.Errorf("unsaid: %s", body)
	}
}

func TestSettingsDecideWhatShows(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Forgotten", `{"status":"maybe-played"}`)
	createGame(t, srv, "Backlog", `{"status":"never-played"}`)
	createGame(t, srv, "Wanted", `{"status":"never-played","visibility":"public"}`)

	settings := `{"statusesShown":["played","never-played"],"axes":["prestige"]}`
	if status, body := call(t, srv, "PUT", "/admin/settings/kinds/game", token, settings); status != http.StatusOK || !strings.Contains(body, `"axes":["prestige"]`) {
		t.Fatalf("put settings: %d %s", status, body)
	}
	_, body := call(t, srv, "GET", "/public/items?kind=game&limit=500", "", "")
	if strings.Contains(body, `"slug":"forgotten"`) || !strings.Contains(body, `"slug":"backlog"`) || !strings.Contains(body, `"slug":"wanted"`) {
		t.Errorf("shown after settings: %s", body)
	}
	if status, _ := call(t, srv, "PUT", "/admin/settings/kinds/game", token, `{"statusesShown":["dismissed"],"axes":["prestige"]}`); status != http.StatusUnprocessableEntity {
		t.Errorf("dismissed shown: %d", status)
	}
	if status, _ := call(t, srv, "PUT", "/admin/settings/kinds/game", token, `{"statusesShown":["played"],"axes":["quality"]}`); status != http.StatusUnprocessableEntity {
		t.Errorf("game dropped prestige: %d", status)
	}
	axes := `[{"key":"prestige","name":"nautinto","divisions":[{"name":"All Time"},{"key":"b","name":"b"}]},{"name":"Replay Value","divisions":[{"name":"yes"}]}]`
	if status, body := call(t, srv, "PUT", "/admin/settings/axes", token, axes); status != http.StatusOK || !strings.Contains(body, `{"key":"replay-value","name":"Replay Value","divisions":[{"key":"yes","name":"yes"}]}`) {
		t.Fatalf("put axes: %d %s", status, body)
	}
	if status, _ := call(t, srv, "PUT", "/admin/settings/axes", token, `[{"key":"quality","name":"quality","divisions":[{"name":"s"}]}]`); status != http.StatusUnprocessableEntity {
		t.Errorf("removed prestige: %d", status)
	}
	call(t, srv, "PUT", "/admin/settings/tag-titles", token, `{"Another Shot":"worth another shot"}`)
	if _, body := call(t, srv, "GET", "/public/presentation", "", ""); !strings.Contains(body, `"tagTitles":{"another-shot":"worth another shot"}`) || !strings.Contains(body, `"name":"nautinto"`) {
		t.Errorf("presentation: %s", body)
	}
	if _, body := call(t, srv, "GET", "/public/presentation", "", ""); !strings.Contains(body, `"bandWindows":["last-90-days","in-total","last-90-days","in-total","in-total"]`) {
		t.Errorf("presentation has no band windows: %s", body)
	}
}

func TestEntriesListOnlyTriagedAndKeepsItSmall(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Hades", `{"status":"finished","blurb":"long public text","scores":{"prestige":"s"},"addTags":["comfort"]}`)
	createGame(t, srv, "Wallpaper Engine", `{"status":"played","dismissal":"dismissed"}`)
	call(t, srv, "POST", "/admin/items", token, `{"kind":"game","title":"Untouched"}`)

	status, body := call(t, srv, "GET", "/admin/entries?kind=game", token, "")
	if status != http.StatusOK {
		t.Fatalf("entries: %d %s", status, body)
	}
	var entries []struct {
		Title  string
		Scores map[string]string
		Rank   int
		Tags   []string
	}
	if err := json.Unmarshal([]byte(body), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Title != "Hades" || entries[0].Scores["prestige"] != "s" || entries[0].Rank != 1 || entries[0].Tags[0] != "comfort" {
		t.Errorf("entries: %s", body)
	}
	if strings.Contains(body, "long public text") || strings.Contains(body, "verdicts") {
		t.Errorf("entries carry more than the list shows: %s", body)
	}
}

func TestPublicRankCountsOnlyPublicEntries(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Secret Favourite", `{"status":"finished","visibility":"private","scores":{"prestige":"s"}}`)
	createGame(t, srv, "Hades", `{"status":"finished","scores":{"prestige":"a"}}`)
	celeste := createGame(t, srv, "Celeste", `{"status":"finished","scores":{"prestige":"a"}}`)

	_, body := call(t, srv, "GET", "/public/items/game/celeste", "", "")
	if !strings.Contains(body, `"rank":{"place":2,"of":2}`) {
		t.Errorf("celeste: %s", body)
	}
	if status, body := call(t, srv, "PUT", "/admin/items/"+celeste+"/place", token, `{"division":"a","index":0}`); status != http.StatusNoContent {
		t.Fatalf("place: %d %s", status, body)
	}
	_, body = call(t, srv, "GET", "/public/items?kind=game&limit=500", "", "")
	if !strings.Contains(body, `"slug":"celeste"`) || strings.Contains(body, "secret-favourite") {
		t.Fatalf("public items: %s", body)
	}
	_, body = call(t, srv, "GET", "/public/items/game/celeste", "", "")
	if !strings.Contains(body, `"rank":{"place":1,"of":2}`) {
		t.Errorf("celeste after move: %s", body)
	}
}

func imagesBucket(t *testing.T, shown, originals map[string][]byte) *images.Bucket {
	t.Helper()
	fake := func(stored map[string][]byte, bucket string) backup.R2 {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, found := stored[strings.TrimPrefix(r.URL.Path, "/"+bucket+"/")]; !found {
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(srv.Close)
		return backup.R2{AccessKeyID: "id", SecretAccessKey: "secret", Bucket: bucket, Endpoint: srv.URL}
	}
	return &images.Bucket{
		R2:        fake(shown, "images-bucket"),
		Originals: fake(originals, "originals-bucket"),
		PublicURL: "https://pub-x.r2.dev",
	}
}

func TestOnlyAnAdminGetsPresignedUploads(t *testing.T) {
	srv := newServer(t)
	name := strings.Repeat("a", 64) + ".png"
	request := `{"images":[{"name":"` + name + `","destination":"shown"},{"name":"` + name + `","destination":"original"}]}`

	if status, _ := call(t, srv, "POST", "/admin/images/presign", "", request); status != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", status)
	}
	if status, _ := call(t, srv, "POST", "/admin/images/presign", "wrong", request); status != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", status)
	}
	status, body := call(t, srv, "POST", "/admin/images/presign", token, request)
	var presigned []images.Presigned
	json.Unmarshal([]byte(body), &presigned)
	if status != http.StatusOK || len(presigned) != 2 ||
		presigned[0].Destination != images.Shown || !strings.Contains(presigned[0].URL, "/images-bucket/"+name+"?") ||
		presigned[1].Destination != images.Original || !strings.Contains(presigned[1].URL, "/originals-bucket/"+name+"?") {
		t.Errorf("presign: %d %s", status, body)
	}
	for _, bad := range []string{
		`{"images":[{"name":"backups/log.db.gz","destination":"shown"}]}`,
		`{"images":[{"name":"` + name + `","destination":"backups"}]}`,
	} {
		if status, _ := call(t, srv, "POST", "/admin/images/presign", token, bad); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", bad, status)
		}
	}
}

func TestOldImageLinksRedirectToTheBucket(t *testing.T) {
	srv := newServer(t)
	name := strings.Repeat("b", 64) + ".jpg"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(srv.URL + "/images/" + name)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "https://pub-x.r2.dev/"+name {
		t.Errorf("redirect: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res, _ := client.Get(srv.URL + "/images/not-a-name"); res.StatusCode != http.StatusNotFound {
		t.Errorf("not a name: %d", res.StatusCode)
	}
}

func TestPublicFieldsComeFromTheKindAndPrivateOnesNeverShow(t *testing.T) {
	srv := newServer(t)
	id := createGame(t, srv, "Hades", `{"status":"finished"}`)
	if status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/fields", token, `{"released":"2020","playtime_minutes":600}`); status != http.StatusOK {
		t.Fatalf("fields: %d %s", status, body)
	}
	if _, body := call(t, srv, "GET", "/public/items/game/hades", "", ""); !strings.Contains(body, `"released":"2020"`) || strings.Contains(body, "playtime") {
		t.Errorf("public item: %s", body)
	}

	_, body := call(t, srv, "GET", "/public/presentation", "", "")
	var presentation struct {
		Kinds  map[string]store.KindSettings
		Fields map[string][]struct{ Key string }
	}
	if err := json.Unmarshal([]byte(body), &presentation); err != nil {
		t.Fatal(err)
	}
	keys := map[string][]string{}
	for kind, fields := range presentation.Fields {
		for _, f := range fields {
			keys[kind] = append(keys[kind], f.Key)
		}
	}
	if strings.Contains(strings.Join(keys["game"], " "), "playtime") || !strings.Contains(strings.Join(keys["movie"], " "), "letterboxd-take.rating") || strings.Contains(strings.Join(keys["movie"], " "), "on_watchlist_since") {
		t.Errorf("public fields: %v", keys)
	}
	game := presentation.Kinds["game"]
	if strings.Join(toStrings(game.FieldUses["genres"]), ",") != "filter,page" || strings.Join(toStrings(game.StatusUses), ",") != "filter,column,page,row" || game.Overview.Count != 5 || game.Overview.Place != store.OnLogPage || game.DefaultView != store.AutoView {
		t.Errorf("game defaults: %+v", game)
	}

	movie := `{"title":"movies","statusesShown":["watched"],"axes":["prestige"],"fieldUses":{"genres":[]},"overview":{"sort":"letterboxd-take.rating","count":8}}`
	if status, body := call(t, srv, "PUT", "/admin/settings/kinds/movie", token, movie); status != http.StatusOK || !strings.Contains(body, `"genres":[]`) || !strings.Contains(body, `"released":["filter","column","page"]`) {
		t.Errorf("movie settings: %d %s", status, body)
	}
	track := `{"title":"tracks","statusesShown":["listened"],"axes":["prestige"],"statusUses":["filter"],"overview":{"count":5,"place":"own-page"}}`
	nowhere := strings.Replace(track, "own-page", "nowhere", 1)
	if status, body := call(t, srv, "PUT", "/admin/settings/kinds/track", token, nowhere); status != http.StatusOK || !strings.Contains(body, `"place":"nowhere"`) {
		t.Errorf("track listed nowhere = %d %s", status, body)
	}
	if status, body := call(t, srv, "PUT", "/admin/settings/kinds/track", token, track); status != http.StatusOK || !strings.Contains(body, `"statusUses":["filter"]`) || !strings.Contains(body, `"place":"own-page"`) {
		t.Errorf("track settings: %d %s", status, body)
	}
	for _, refused := range []string{
		`{"title":"games","statusesShown":["played"],"axes":["prestige"],"statusUses":["tiers"]}`,
		`{"title":"games","statusesShown":["played"],"axes":["prestige"],"overview":{"sort":"genres"}}`,
		`{"title":"games","statusesShown":["played"],"axes":["prestige"],"fieldUses":{"playtime_minutes":["column"]}}`,
		`{"title":"games","statusesShown":["played"],"axes":["prestige"],"defaultView":"grid"}`,
		`{"title":"games","statusesShown":["played"],"axes":["prestige"],"overview":{"count":5,"place":"sidebar"}}`,
	} {
		if status, _ := call(t, srv, "PUT", "/admin/settings/kinds/game", token, refused); status != http.StatusUnprocessableEntity {
			t.Errorf("accepted %s: %d", refused, status)
		}
	}
}

func toStrings[T ~string](xs []T) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}

func TestKnownItemsStayOutOfEntriesAndPublic(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	st := openStore(t, d)
	srv := httptest.NewServer((&api.Server{Store: st, AdminToken: token, Images: imagesBucket(t, nil, nil)}).Handler())
	t.Cleanup(srv.Close)

	if _, err := knowItem(ctx, st, record.Identity{Source: record.SourceTMDB, ExternalID: "949"}, json.RawMessage(`{"id":949,"title":"Heat"}`)); err != nil {
		t.Fatal(err)
	}
	logged, err := st.CreateItem(ctx, kind.Movie, "Ran", nil)
	if err != nil {
		t.Fatal(err)
	}
	status := "watched"
	if err := st.ChangeEntries(ctx, []int64{logged}, store.EntryChange{Status: &status}); err != nil {
		t.Fatal(err)
	}

	titles := func(path string) []string {
		code, body := call(t, srv, "GET", path, token, "")
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		var listed []struct{ Title, Slug string }
		if err := json.Unmarshal([]byte(body), &listed); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, l := range listed {
			names = append(names, cmp.Or(l.Title, l.Slug))
		}
		return names
	}
	if got := titles("/admin/entries?kind=movie"); len(got) != 1 || got[0] != "Ran" {
		t.Errorf("entries = %v", got)
	}
	code, body := call(t, srv, "GET", "/admin/items?kind=movie", token, "")
	if code != http.StatusOK {
		t.Fatalf("items: %d %s", code, body)
	}
	var items []struct {
		Slug  string
		Entry *json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatal(err)
	}
	entryOf := map[string]bool{}
	for _, i := range items {
		entryOf[i.Slug] = i.Entry != nil
	}
	if len(items) != 1 || !entryOf["ran"] {
		t.Errorf("admin items = %s", body)
	}
	_, body = call(t, srv, "GET", "/public/items?kind=movie&limit=500", "", "")
	if strings.Contains(body, `"slug":"heat"`) || !strings.Contains(body, `"slug":"ran"`) {
		t.Errorf("public items = %s", body)
	}
}

func TestPublicPresentationListsOnlyKindsWithSomethingPublic(t *testing.T) {
	srv := newServer(t)
	status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"movie","title":"Ran"}`)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	var created struct{ ID int64 }
	json.Unmarshal([]byte(body), &created)
	call(t, srv, "PATCH", "/admin/items/"+itoa(created.ID)+"/entry", token, `{"status":"watched"}`)

	kindsOf := func(path, auth string) map[string]json.RawMessage {
		code, body := call(t, srv, "GET", path, auth, "")
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		var parsed struct{ Kinds map[string]json.RawMessage }
		if err := json.Unmarshal([]byte(body), &parsed); err != nil {
			t.Fatal(err)
		}
		return parsed.Kinds
	}
	public := kindsOf("/public/presentation", "")
	if _, shown := public["movie"]; !shown {
		t.Errorf("public lacks movie: %v", public)
	}
	for _, empty := range []string{"artist", "album", "game"} {
		if _, shown := public[empty]; shown {
			t.Errorf("public lists %s with nothing public", empty)
		}
	}
	admin := kindsOf("/admin/settings", token)
	for _, name := range []string{"movie", "artist", "album", "game"} {
		if _, listed := admin[name]; !listed {
			t.Errorf("admin settings lacks %s", name)
		}
	}
}

func TestUnrankedOrderByMeasure(t *testing.T) {
	srv, d := newServerWithDB(t)
	ids := map[string]string{}
	for _, title := range []string{"Quiet", "Loud", "Unweighed"} {
		status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"artist","title":"`+title+`"}`)
		if status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", title, status, body)
		}
		var created struct{ ID int64 }
		json.Unmarshal([]byte(body), &created)
		ids[title] = itoa(created.ID)
		if status, body := call(t, srv, "PATCH", "/admin/items/"+ids[title]+"/entry", token, `{"status":"listened","visibility":"public"}`); status != http.StatusOK {
			t.Fatalf("entry %s: %d %s", title, status, body)
		}
	}
	if _, err := d.Exec(`INSERT INTO measure (item_id, source, field, value) VALUES (?, 'spotify', 'listening', 10), (?, 'spotify', 'listening', 90)`, ids["Quiet"], ids["Loud"]); err != nil {
		t.Fatal(err)
	}
	_, body := call(t, srv, "GET", "/public/items?kind=artist&limit=500", "", "")
	var items []struct {
		Slug   string
		Order  int
		Fields map[string]any
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("list: %v %s", err, body)
	}
	orders := map[string]int{}
	for _, item := range items {
		orders[item.Slug] = item.Order
	}
	if orders["loud"] != 1 || orders["quiet"] != 2 || orders["unweighed"] != 3 {
		t.Fatalf("orders = %v from %s", orders, body)
	}
	_, page := call(t, srv, "GET", "/public/items?kind=artist&limit=1&offset=1", "", "")
	if !strings.Contains(page, `"slug":"quiet"`) || !strings.Contains(page, `"order":2`) {
		t.Fatalf("a later page numbers its items within the whole list: %s", page)
	}
}

func TestEqualListeningIsOrderedByItemNotEditTime(t *testing.T) {
	srv, d := newServerWithDB(t)
	ids := map[string]string{}
	for _, title := range []string{"Older", "Newer"} {
		status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"artist","title":"`+title+`"}`)
		if status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", title, status, body)
		}
		var created struct{ ID int64 }
		json.Unmarshal([]byte(body), &created)
		ids[title] = itoa(created.ID)
	}
	for _, title := range []string{"Newer", "Older"} {
		if status, body := call(t, srv, "PATCH", "/admin/items/"+ids[title]+"/entry", token, `{"status":"listened","visibility":"public"}`); status != http.StatusOK {
			t.Fatalf("entry %s: %d %s", title, status, body)
		}
	}
	if _, err := d.Exec(`INSERT INTO measure (item_id, source, field, value) VALUES (?, 'spotify', 'listening', 500), (?, 'spotify', 'listening', 500)`, ids["Older"], ids["Newer"]); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE entry SET updated_at = CASE item_id WHEN ? THEN '2026-12-02T00:00:00Z' ELSE '2026-12-01T00:00:00Z' END`, ids["Older"]); err != nil {
		t.Fatal(err)
	}
	_, body := call(t, srv, "GET", "/public/items?kind=artist&limit=500", "", "")
	var items []struct {
		Slug  string
		Order int
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("list: %v %s", err, body)
	}
	orders := map[string]int{}
	for _, item := range items {
		orders[item.Slug] = item.Order
	}
	if orders["newer"] != 1 || orders["older"] != 2 {
		t.Fatalf("orders = %v from %s", orders, body)
	}
}

type numberedItem struct {
	Slug  string
	Order int
	Place int
}

func numberedOf(t *testing.T, srv *httptest.Server, path string) map[string]numberedItem {
	t.Helper()
	_, body := call(t, srv, "GET", path, "", "")
	var items []numberedItem
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("list: %v %s", err, body)
	}
	bySlug := map[string]numberedItem{}
	for _, item := range items {
		bySlug[item.Slug] = item
	}
	return bySlug
}

func TestAMusicListNumbersThePlacesOfTheListBeingRead(t *testing.T) {
	srv, d := newServerWithDB(t)
	ids := map[string]string{}
	for _, title := range []string{"Loud", "Middle", "Soft"} {
		status, body := call(t, srv, "POST", "/admin/items", token, `{"kind":"artist","title":"`+title+`"}`)
		if status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", title, status, body)
		}
		var created struct{ ID int64 }
		json.Unmarshal([]byte(body), &created)
		ids[title] = itoa(created.ID)
		if status, body := call(t, srv, "PATCH", "/admin/items/"+ids[title]+"/entry", token, `{"status":"listened","visibility":"auto"}`); status != http.StatusOK {
			t.Fatalf("entry %s: %d %s", title, status, body)
		}
	}
	if _, err := d.Exec(`INSERT INTO measure (item_id, source, field, value) VALUES
		(?, 'spotify', 'listening', 300), (?, 'spotify', 'listening', 200), (?, 'spotify', 'listening', 100),
		(?, 'spotify', 'listens', 5000), (?, 'spotify', 'listens', 5000)`,
		ids["Loud"], ids["Middle"], ids["Soft"], ids["Loud"], ids["Soft"]); err != nil {
		t.Fatal(err)
	}
	listed := numberedOf(t, srv, "/public/items?kind=artist&among=listed&limit=500")
	if _, noise := listed["middle"]; noise || listed["loud"].Place != 1 || listed["soft"].Place != 2 {
		t.Fatalf("listed places: %v", listed)
	}
	for slug, item := range listed {
		if item.Order != item.Place {
			t.Errorf("%s order %d, place %d", slug, item.Order, item.Place)
		}
	}
	if _, page := call(t, srv, "GET", "/public/items?kind=artist&among=listed&limit=1&offset=1", "", ""); !strings.Contains(page, `"slug":"soft"`) || !strings.Contains(page, `"place":2`) {
		t.Fatalf("a later page keeps its place in the whole list: %s", page)
	}
	if status, _ := call(t, srv, "GET", "/public/items?kind=artist&among=every&limit=500", "", ""); status != http.StatusBadRequest {
		t.Fatalf("items that are not listed have no public list: %d", status)
	}
}

func TestAMovieKeepsItsRankInTheNumberCell(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Rated", `{"status":"finished","scores":{"prestige":"a"}}`)
	createGame(t, srv, "Newer", `{"status":"finished"}`)
	_, body := call(t, srv, "GET", "/public/items?kind=game&limit=500", "", "")
	var items []struct {
		Slug  string
		Place int
		Rank  *struct{ Place int }
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		t.Fatalf("list: %v %s", err, body)
	}
	places := map[string]int{}
	for _, item := range items {
		places[item.Slug] = item.Place
		if item.Slug == "rated" && (item.Rank == nil || item.Rank.Place != 1) {
			t.Errorf("rated rank: %s", body)
		}
	}
	if places["rated"] != 1 || places["newer"] != 0 {
		t.Fatalf("places = %v from %s", places, body)
	}
	if strings.Count(body, `"place":`) != 2 {
		t.Fatalf("only the ranked game shows a place: %s", body)
	}
}

func knowItem(ctx context.Context, st *store.Store, id record.Identity, data any) (int64, error) {
	if err := st.PutClaim(ctx, id, data); err != nil {
		return 0, err
	}
	return st.FindByIdentity(ctx, id.Source, id.ExternalID)
}

func TestTagsInUseAreEachTagOnce(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Hades", `{"status":"finished","addTags":["comfort","favorite/all-time"]}`)
	createGame(t, srv, "Celeste", `{"status":"finished","addTags":["comfort"]}`)
	if status, body := call(t, srv, "GET", "/admin/tags", token, ""); status != http.StatusOK || strings.TrimSpace(body) != `["comfort","favorite/all-time"]` {
		t.Fatalf("tags: %d %s", status, body)
	}
}

func TestNeedsScoreTakesALimitInUnrankedOrderAndCounts(t *testing.T) {
	srv := newServer(t)
	for title, minutes := range map[string]string{"Short": "10", "Long": "900", "Middle": "300"} {
		id := createGame(t, srv, title, `{"status":"played"}`)
		if status, body := call(t, srv, "PATCH", "/admin/items/"+id+"/fields", token, `{"playtime_minutes":`+minutes+`}`); status != http.StatusOK {
			t.Fatalf("playtime %s: %d %s", title, status, body)
		}
	}
	_, body := call(t, srv, "GET", "/admin/items?kind=game&needs=score&limit=2", token, "")
	var views []struct{ Slug string }
	json.Unmarshal([]byte(body), &views)
	if len(views) != 2 || views[0].Slug != "long" || views[1].Slug != "middle" {
		t.Errorf("first two by playtime: %s", body)
	}
	if _, body := call(t, srv, "GET", "/admin/items/count?kind=game&needs=score", token, ""); strings.TrimSpace(body) != `{"count":3}` {
		t.Errorf("count: %s", body)
	}
	if status, body := call(t, srv, "GET", "/admin/items?kind=track&needs=score&limit=2", token, ""); status != http.StatusOK || strings.TrimSpace(body) != `[]` {
		t.Errorf("a kind without an unranked order: %d %s", status, body)
	}
	if status, _ := call(t, srv, "GET", "/admin/items?needs=score&limit=0", token, ""); status != http.StatusBadRequest {
		t.Errorf("limit 0: %d", status)
	}
}

func TestEntriesOnlyRankedLeaveOutTheUnplaced(t *testing.T) {
	srv := newServer(t)
	placed := createGame(t, srv, "Celeste", `{"status":"finished"}`)
	createGame(t, srv, "Unplaced", `{"status":"finished"}`)
	if status, body := call(t, srv, "PUT", "/admin/items/"+placed+"/place", token, `{"division":"a","index":0}`); status != http.StatusNoContent {
		t.Fatalf("place: %d %s", status, body)
	}
	_, body := call(t, srv, "GET", "/admin/entries?kind=game&only=ranked", token, "")
	var entries []struct {
		Title string
		Rank  int
	}
	json.Unmarshal([]byte(body), &entries)
	if len(entries) != 1 || entries[0].Title != "Celeste" || entries[0].Rank != 1 {
		t.Errorf("ranked: %s", body)
	}
	if status, _ := call(t, srv, "GET", "/admin/entries?kind=game&only=scored", token, ""); status != http.StatusUnprocessableEntity {
		t.Errorf("unknown scope: %d", status)
	}
}

func TestPublicItemsAreAScoredFirstSlice(t *testing.T) {
	srv := newServer(t)
	createGame(t, srv, "Rated", `{"status":"finished","scores":{"prestige":"a"}}`)
	createGame(t, srv, "Newer", `{"status":"finished"}`)

	_, body := call(t, srv, "GET", "/public/items?kind=game&limit=1", "", "")
	if !strings.Contains(body, `"slug":"rated"`) || strings.Contains(body, `"slug":"newer"`) {
		t.Errorf("slice of one: %s", body)
	}
	for _, limit := range []string{"", "0", "501", "many"} {
		if status, _ := call(t, srv, "GET", "/public/items?kind=game&limit="+limit, "", ""); status != http.StatusBadRequest {
			t.Errorf("limit %q: %d", limit, status)
		}
	}
	if _, body := call(t, srv, "GET", "/public/kinds/game", "", ""); !strings.Contains(body, `"shown":2`) {
		t.Errorf("kind: %s", body)
	}
}

func TestPublicFieldsCarryTheirBuckets(t *testing.T) {
	srv := newServer(t)
	code, body := call(t, srv, "GET", "/admin/settings", token, "")
	if code != http.StatusOK {
		t.Fatalf("settings: %d %s", code, body)
	}
	var settings struct {
		Fields map[string][]json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &settings); err != nil {
		t.Fatal(err)
	}
	fieldOf := func(kind, key string) string {
		for _, raw := range settings.Fields[kind] {
			var f struct{ Key string }
			json.Unmarshal(raw, &f)
			if f.Key == key {
				return string(raw)
			}
		}
		t.Fatalf("%s has no field %s", kind, key)
		return ""
	}
	if tracks := fieldOf("album", "tracks"); !strings.Contains(tracks, `"buckets":[1,2,4,7,11,15]`) {
		t.Errorf("album tracks: %s", tracks)
	}
	if runtime := fieldOf("movie", "runtime_minutes"); strings.Contains(runtime, `"buckets"`) {
		t.Errorf("movie runtime: %s", runtime)
	}
}

func scoredOnce(t *testing.T, d *sql.DB, kindName string) {
	t.Helper()
	if _, err := d.Exec(`INSERT INTO timeline_month (kind, at, quietness, scored) VALUES (?, '2026-12', 'heard', '[]')`, kindName); err != nil {
		t.Fatal(err)
	}
}

func TestPublicKindSendsTheTimelineOnlyWhenAsked(t *testing.T) {
	srv, d := newServerWithDB(t)
	scoredOnce(t, d, "artist")
	status, body := call(t, srv, "GET", "/public/kinds/artist", "", "")
	if status != http.StatusOK || strings.Contains(body, `"timeline"`) {
		t.Errorf("plain kind: %d %s", status, body)
	}
	status, body = call(t, srv, "GET", "/public/kinds/artist?with=timeline", "", "")
	var asked struct {
		Timeline struct {
			Months *[]json.RawMessage `json:"months"`
		} `json:"timeline"`
	}
	if err := json.Unmarshal([]byte(body), &asked); status != http.StatusOK || err != nil || asked.Timeline.Months == nil {
		t.Errorf("asked kind: %d %s", status, body)
	}
	for _, leaked := range []string{`"score"`, `"listening"`} {
		if strings.Contains(body, leaked) {
			t.Errorf("the timeline leaks %s: %s", leaked, body)
		}
	}
	if status, body := call(t, srv, "GET", "/public/kinds/movie?with=timeline", "", ""); status != http.StatusOK || strings.Contains(body, `"timeline"`) {
		t.Errorf("movie kind: %d %s", status, body)
	}
}

func TestPublicKindSendsArtistGenresOnlyWhenAsked(t *testing.T) {
	srv, d := newServerWithDB(t)
	scoredOnce(t, d, "artist")
	type asked struct {
		Timeline *json.RawMessage `json:"timeline"`
		Genres   *struct {
			Genres *[]json.RawMessage `json:"genres"`
		} `json:"genres"`
	}
	read := func(path string) asked {
		t.Helper()
		status, body := call(t, srv, "GET", path, "", "")
		var got asked
		if err := json.Unmarshal([]byte(body), &got); status != http.StatusOK || err != nil {
			t.Fatalf("%s: %d %s", path, status, body)
		}
		return got
	}
	if got := read("/public/kinds/artist"); got.Genres != nil {
		t.Errorf("plain artist kind sent genres")
	}
	if got := read("/public/kinds/artist?with=genres"); got.Genres == nil || got.Genres.Genres == nil || got.Timeline != nil {
		t.Errorf("artist kind with genres: %+v", got)
	}
	if got := read("/public/kinds/artist?with=timeline,genres"); got.Genres == nil || got.Timeline == nil {
		t.Errorf("artist kind with both: %+v", got)
	}
	if got := read("/public/kinds/album?with=genres"); got.Genres != nil {
		t.Errorf("album kind sent genres")
	}
}

func TestThePublicAlbumCarriesItsPressings(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(ctx, d, kind.All()); err != nil {
		t.Fatal(err)
	}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	st := store.New(d, records, world.New(d, records), []rule.Proposer{discogs.Proposer})
	srv := httptest.NewServer((&api.Server{Store: st, AdminToken: token, Images: imagesBucket(t, nil, nil)}).Handler())
	t.Cleanup(srv.Close)

	release := record.Identity{Source: record.SourceDiscogsRelease, ExternalID: "21"}
	if err := st.PutClaim(ctx, release, reading.DiscogsRelease{
		ID: 21, Title: "Wild Frontier", Year: 1987,
		Formats: []reading.DiscogsFormat{{Name: "Vinyl", Quantity: "1", Descriptions: []string{"LP", "Album"}}},
	}); err != nil {
		t.Fatal(err)
	}
	take := record.Identity{Source: record.SourceDiscogsTake, ExternalID: "100"}
	if err := st.PutClaimAbout(ctx, take, release, reading.DiscogsTake{InstanceID: 100, ReleaseID: 21, DateAdded: "2025-01-12T10:00:00-08:00", Folder: "Rock"}); err != nil {
		t.Fatal(err)
	}
	if err := st.ProposeAll(ctx); err != nil {
		t.Fatal(err)
	}

	status, body := call(t, srv, "GET", "/public/items/album/wild-frontier", "", "")
	if status != http.StatusOK {
		t.Fatalf("item: %d %s", status, body)
	}
	for _, want := range []string{`"pressings":[`, `"link":"https://www.discogs.com/release/21"`, `"format":"LP"`, `"inCollectionSince":"2025-01-12"`, `"folder":"Rock"`} {
		if !strings.Contains(body, want) {
			t.Errorf("item misses %s: %s", want, body)
		}
	}
	status, body = call(t, srv, "GET", "/public/items?kind=album&limit=10", "", "")
	if status != http.StatusOK || !strings.Contains(body, "Wild Frontier") {
		t.Fatalf("list: %d %s", status, body)
	}
	if strings.Contains(body, "pressings") {
		t.Errorf("list carries pressings: %s", body)
	}
}

func TestThePublicAlbumListsItsEditions(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(ctx, d, kind.All()); err != nil {
		t.Fatal(err)
	}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	st := store.New(d, records, world.New(d, records), nil)
	srv := httptest.NewServer((&api.Server{Store: st, AdminToken: token, Images: imagesBucket(t, nil, nil)}).Handler())
	t.Cleanup(srv.Close)

	for id, album := range map[string]string{
		"e1": `{"id":"e1","name":"Master of Puppets","album_type":"album","release_date":"1986-03-03","total_tracks":8,"artists":[{"id":"m","name":"Metallica"}]}`,
		"e2": `{"id":"e2","name":"Master of Puppets (Remastered)","album_type":"album","release_date":"2017-04-14","total_tracks":8,"artists":[{"id":"m","name":"Metallica"}]}`,
		"r1": `{"id":"r1","name":"Ride the Lightning","album_type":"album","release_date":"1984-07-27","artists":[{"id":"m","name":"Metallica"}]}`,
	} {
		if err := st.PutClaim(ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: id}, json.RawMessage(album)); err != nil {
			t.Fatal(err)
		}
		itemID, err := st.FindByIdentity(ctx, record.SourceSpotifyAlbum, id)
		if err != nil {
			t.Fatal(err)
		}
		if status, body := call(t, srv, "PATCH", "/admin/items/"+strconv.FormatInt(itemID, 10)+"/entry", token, `{"status":"listened","visibility":"public"}`); status != http.StatusOK {
			t.Fatalf("entry: %d %s", status, body)
		}
	}

	status, body := call(t, srv, "GET", "/public/items/album/master-of-puppets", "", "")
	if status != http.StatusOK {
		t.Fatalf("item: %d %s", status, body)
	}
	for _, want := range []string{
		`"title":"Master of Puppets"`,
		`"editions":[{"title":"Master of Puppets","year":"1986","tracks":8,"link":"https://open.spotify.com/album/e1","standing":"default","tracklist":[]},{"title":"Master of Puppets (Remastered)","year":"2017","tracks":8,"link":"https://open.spotify.com/album/e2","standing":"other","tracklist":[]}]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("item misses %s: %s", want, body)
		}
	}
	if status, body := call(t, srv, "GET", "/public/items/album/ride-the-lightning", "", ""); status != http.StatusOK || !strings.Contains(body, `"editions":[{"title":"Ride the Lightning"`) {
		t.Errorf("one edition: %d %s", status, body)
	}
	if status, body := call(t, srv, "GET", "/public/items?kind=album&limit=10", "", ""); status != http.StatusOK || strings.Contains(body, "editions") {
		t.Errorf("list: %d %s", status, body)
	}
}

func TestPublicRoutesWaitWhileTheWorldIsRebuilt(t *testing.T) {
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	server := &api.Server{Store: openStore(t, d), AdminToken: token}
	server.Readiness.Set(api.Rebuilding)
	srv := httptest.NewServer(server.Handler())
	t.Cleanup(srv.Close)

	if status, _ := call(t, srv, "GET", "/public/kinds/movie", "", ""); status != http.StatusServiceUnavailable {
		t.Errorf("public while rebuilding: %d, want 503", status)
	}
	if status, _ := call(t, srv, "GET", "/health", "", ""); status != http.StatusOK {
		t.Errorf("health while rebuilding: %d, want 200", status)
	}
	if status, _ := call(t, srv, "GET", "/admin/kinds", token, ""); status != http.StatusOK {
		t.Errorf("admin while rebuilding: %d, want 200", status)
	}
	server.Readiness.Set(api.Serving)
	if status, _ := call(t, srv, "GET", "/public/kinds/movie", "", ""); status != http.StatusOK {
		t.Errorf("public once serving: %d, want 200", status)
	}
}

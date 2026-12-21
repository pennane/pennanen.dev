package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

var shelfPhoto = store.SleevePhoto{Original: "muodonmuutos-original.jpg", Display: "muodonmuutos-display.jpg"}

func (b *booksServer) typed(title, author string) int64 {
	b.t.Helper()
	return b.added(fmt.Sprintf(`{"typed":{"title":%q,"author":%q}}`, title, author))
}

func (b *booksServer) versionOf(title string, sameWorkAs int64) int64 {
	b.t.Helper()
	return b.added(fmt.Sprintf(`{"typed":{"title":%q,"author":"Franz Kafka","format":"audio"},"sameWorkAs":%d}`, title, sameWorkAs))
}

func (b *booksServer) entry(itemID int64, body string) {
	b.t.Helper()
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", itemID), body)
}

func (b *booksServer) page(kindName, slug string) api.PublicItem {
	b.t.Helper()
	code, body := call(b.t, b.srv, "GET", "/public/items/"+kindName+"/"+slug, "", "")
	if code != http.StatusOK {
		b.t.Fatalf("%s %s: %d %s", kindName, slug, code, body)
	}
	var item api.PublicItem
	if err := json.Unmarshal([]byte(body), &item); err != nil {
		b.t.Fatal(err)
	}
	return item
}

func (b *booksServer) wantNoPage(kindName, slug string) {
	b.t.Helper()
	if code, body := call(b.t, b.srv, "GET", "/public/items/"+kindName+"/"+slug, "", ""); code != http.StatusNotFound {
		b.t.Errorf("%s %s: %d %s, want no page", kindName, slug, code, body)
	}
}

func (b *booksServer) publicList(query string) []api.PublicItem {
	b.t.Helper()
	code, body := call(b.t, b.srv, "GET", "/public/items?limit=100&"+query, "", "")
	if code != http.StatusOK {
		b.t.Fatalf("%s: %d %s", query, code, body)
	}
	var items []api.PublicItem
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		b.t.Fatal(err)
	}
	return items
}

func (b *booksServer) shownCount(kindName string) int {
	b.t.Helper()
	var counted api.PublicKind
	code, body := call(b.t, b.srv, "GET", "/public/kinds/"+kindName, "", "")
	if code != http.StatusOK {
		b.t.Fatalf("%s: %d %s", kindName, code, body)
	}
	if err := json.Unmarshal([]byte(body), &counted); err != nil {
		b.t.Fatal(err)
	}
	return counted.Shown
}

func (b *booksServer) authorAt(slug string) int64 {
	b.t.Helper()
	var id int64
	if err := b.d.QueryRow(`SELECT id FROM item WHERE kind = ? AND slug = ?`, kind.Author, slug).Scan(&id); err != nil {
		b.t.Fatalf("author %s: %v", slug, err)
	}
	return id
}

func slugsOf(items []api.PublicItem) []string {
	slugs := []string{}
	for _, item := range items {
		slugs = append(slugs, item.Slug)
	}
	return slugs
}

func anchorsOf(versions []api.PublicVersion) []string {
	anchors := []string{}
	for _, version := range versions {
		anchors = append(anchors, version.Anchor)
	}
	return anchors
}

func TestAWantedBookHasNoPageAndMakesNoAuthorPublic(t *testing.T) {
	b := newBooksServer(t)
	rutto := b.typed("Rutto", "Albert Camus")
	b.entry(rutto, `{"status":"want","visibility":"public"}`)
	work := b.slugOf(b.workOf(rutto))

	b.wantNoPage("book", work)
	b.wantNoPage("author", "albert-camus")
	if listed := b.publicList("kind=book"); len(listed) != 0 {
		t.Errorf("books listed = %v", slugsOf(listed))
	}
	if n := b.shownCount("book"); n != 0 {
		t.Errorf("%d books shown", n)
	}

	b.entry(rutto, `{"status":"reading"}`)
	if page := b.page("book", work); page.Fields["title"] != "Rutto" || page.Status != "reading" {
		t.Errorf("page = %+v", page)
	}
	if author := b.page("author", "albert-camus"); author.Status != "reading" {
		t.Errorf("author = %+v", author)
	}
}

func TestAnAuthorOfOneDroppedBookIsPublic(t *testing.T) {
	b := newBooksServer(t)
	b.entry(b.typed("Linna", "Franz Kafka"), `{"status":"dropped"}`)
	if author := b.page("author", "franz-kafka"); author.Status != "read" {
		t.Errorf("author = %+v", author)
	}
}

func TestADismissedAuthorIsANameWithoutALink(t *testing.T) {
	b := newBooksServer(t)
	linna := b.typed("Linna", "Franz Kafka")
	b.entry(linna, `{"status":"read"}`)
	page := b.page("book", b.slugOf(b.workOf(linna)))
	if len(page.By) != 1 || page.By[0].Slug != "franz-kafka" || page.By[0].Title != "Franz Kafka" {
		t.Fatalf("by = %+v", page.By)
	}
	b.entry(b.authorAt("franz-kafka"), `{"dismissal":"dismissed"}`)
	page = b.page("book", b.slugOf(b.workOf(linna)))
	if len(page.By) != 1 || page.By[0].Slug != "" || page.By[0].Title != "Franz Kafka" {
		t.Errorf("by = %+v", page.By)
	}
	b.wantNoPage("author", "franz-kafka")
}

func TestAnAuthorsWorksListOnlyPublicBooksEachOnce(t *testing.T) {
	b := newBooksServer(t)
	linna := b.typed("Linna", "Franz Kafka")
	muodonmuutos := b.typed("Muodonmuutos", "Franz Kafka")
	audio := b.versionOf("Muodonmuutos", muodonmuutos)
	oikeusjuttu := b.typed("Oikeusjuttu", "Franz Kafka")
	for _, id := range []int64{linna, muodonmuutos, audio} {
		b.entry(id, `{"status":"read"}`)
	}
	b.entry(oikeusjuttu, `{"status":"want"}`)

	author := b.page("author", "franz-kafka")
	if len(author.Works) != 1 || author.Works[0].Kind != "book" || author.Works[0].Shown != 2 {
		t.Fatalf("works = %+v", author.Works)
	}
	want := []string{b.slugOf(b.workOf(linna)), b.slugOf(b.workOf(muodonmuutos))}
	if got := slugsOf(author.Works[0].Items); !reflect.DeepEqual(sortedCopy(got), sortedCopy(want)) {
		t.Errorf("works listed = %v, want %v", got, want)
	}
}

func sortedCopy(texts []string) []string {
	return slices.Sorted(slices.Values(texts))
}

func TestABookIsAnsweredUnderItsWorksAddressWithItsVersions(t *testing.T) {
	b := newBooksServer(t)
	main := b.typed("Muodonmuutos", "Franz Kafka")
	second := b.versionOf("The Metamorphosis", main)
	b.entry(main, `{"status":"read","blurb":"kuoriainen","prose":"luin sen kahdesti","scores":{"prestige":"s"}}`)
	b.entry(second, `{"status":"read","blurb":"beetle","scores":{"prestige":"a"}}`)
	if err := b.st.SetSleevePhoto(b.t.Context(), second, store.SleeveFront, shelfPhoto); err != nil {
		t.Fatal(err)
	}
	work := b.slugOf(b.workOf(main))
	if b.slugOf(second) == work {
		t.Fatalf("the second version shares the work's address %s", work)
	}

	page := b.page("book", work)
	if page.Slug != work || page.Fields["title"] != "Muodonmuutos" || page.Blurb != "kuoriainen" || page.Prose != "luin sen kahdesti" ||
		page.Scores["prestige"] != "s" || page.Rank == nil || page.Rank.Place != 1 || page.Sleeve != nil {
		t.Errorf("page = %+v", page)
	}
	if got := anchorsOf(page.Versions); !reflect.DeepEqual(got, []string{b.slugOf(main), b.slugOf(second)}) {
		t.Fatalf("versions = %v", got)
	}
	other := page.Versions[1]
	if other.Fields["title"] != "The Metamorphosis" || other.Fields["format"] != "audio" || other.Status != "read" || other.Blurb != "beetle" ||
		other.Scores["prestige"] != "a" || other.Rank != nil || other.Sleeve == nil || other.Sleeve.Front != shelfPhoto.Display || other.Takes == nil {
		t.Errorf("second version = %+v", other)
	}
	if first := page.Versions[0]; first.Sleeve != nil || first.Prose != "luin sen kahdesti" || first.Rank == nil {
		t.Errorf("main version = %+v", first)
	}
	b.wantNoPage("book", b.slugOf(second))

	listed := b.publicList("kind=book")
	if len(listed) != 1 || listed[0].Slug != work || listed[0].Sleeve != nil {
		t.Errorf("listed = %+v", listed)
	}
	if tiered := b.publicList("kind=book&among=tiered"); len(tiered) != 1 {
		t.Errorf("tiered = %v", slugsOf(tiered))
	}
	if n := b.shownCount("book"); n != 1 {
		t.Errorf("%d books shown", n)
	}
}

func TestAPhotoBelongsToItsVersionAndStaysThroughAnEditionChange(t *testing.T) {
	b := newBooksServer(t)
	main := b.typed("Muodonmuutos", "Franz Kafka")
	b.entry(main, `{"status":"read"}`)
	if err := b.st.SetSleevePhoto(b.t.Context(), main, store.SleeveFront, shelfPhoto); err != nil {
		t.Fatal(err)
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", main), `{"typed":{"title":"Muodonmuutos ja muita kertomuksia","publisher":"Otava"}}`, http.StatusOK)
	work := b.slugOf(b.workOf(main))
	page := b.page("book", work)
	if page.Sleeve == nil || page.Sleeve.Front != shelfPhoto.Display || page.Fields["publisher"] != "Otava" {
		t.Errorf("page = %+v", page)
	}
	if listed := b.publicList("kind=book"); len(listed) != 1 || listed[0].Sleeve == nil || listed[0].Sleeve.Front != shelfPhoto.Display {
		t.Errorf("listed = %+v", listed)
	}
}

func TestAWantedVersionOfAPublicBookIsNoSectionUntilItIsRead(t *testing.T) {
	b := newBooksServer(t)
	main := b.typed("Muodonmuutos", "Franz Kafka")
	wanted := b.versionOf("The Metamorphosis", main)
	private := b.versionOf("Muodonmuutos : kuunnelma", main)
	b.entry(main, `{"status":"read"}`)
	b.entry(wanted, `{"status":"want","visibility":"public"}`)
	b.entry(private, `{"status":"read","visibility":"private"}`)
	work := b.slugOf(b.workOf(main))

	if got := anchorsOf(b.page("book", work).Versions); !reflect.DeepEqual(got, []string{b.slugOf(main)}) {
		t.Errorf("versions = %v", got)
	}
	b.entry(wanted, `{"status":"reading"}`)
	if got := anchorsOf(b.page("book", work).Versions); !reflect.DeepEqual(got, []string{b.slugOf(main), b.slugOf(wanted)}) {
		t.Errorf("versions after reading = %v", got)
	}
}

func TestAPrivateMainVersionGivesTheBookToTheOldestThatShows(t *testing.T) {
	b := newBooksServer(t)
	main := b.typed("Muodonmuutos", "Franz Kafka")
	second := b.versionOf("The Metamorphosis", main)
	third := b.versionOf("Muodonmuutos : kuunnelma", main)
	b.entry(main, `{"status":"read","scores":{"prestige":"s"}}`)
	b.entry(second, `{"status":"read","scores":{"prestige":"a"}}`)
	b.entry(third, `{"status":"read","scores":{"prestige":"b"}}`)
	b.entry(main, `{"visibility":"private"}`)
	work := b.slugOf(b.workOf(main))

	page := b.page("book", work)
	if page.Fields["title"] != "The Metamorphosis" || page.Scores["prestige"] != "a" || page.Rank != nil {
		t.Errorf("page = %+v", page)
	}
	if got := anchorsOf(page.Versions); !reflect.DeepEqual(got, []string{b.slugOf(second), b.slugOf(third)}) {
		t.Errorf("versions = %v", got)
	}
	listed := b.publicList("kind=book&among=tiered")
	if len(listed) != 1 || listed[0].Slug != work || listed[0].Scores["prestige"] != "a" || listed[0].Rank != nil || listed[0].Place != 0 {
		t.Errorf("tiered = %+v", listed)
	}
	author := b.page("author", "franz-kafka")
	if len(author.Works) != 1 || len(author.Works[0].Items) != 1 || author.Works[0].Items[0].Slug != work {
		t.Errorf("author's works = %+v", author.Works)
	}
}

func TestABookCollectionListsItsStoriesAndAStoryNamesItsPublicCollections(t *testing.T) {
	b := newBooksServer(t)
	stories := b.typed("Kertomukset", "Franz Kafka")
	heard := b.versionOf("Kertomukset", stories)
	hidden := b.typed("Kootut kertomukset", "Franz Kafka")
	metamorphosis := b.typed("Muodonmuutos", "Franz Kafka")
	wanted := b.typed("Linna", "Franz Kafka")
	b.put(fmt.Sprintf("/admin/books/%d/contents", heard), fmt.Sprintf(`[{"bookId":%d},{"title":"Nälkätaiteilija"},{"bookId":%d}]`, metamorphosis, wanted), http.StatusOK)
	b.put(fmt.Sprintf("/admin/books/%d/contents", hidden), fmt.Sprintf(`[{"bookId":%d}]`, metamorphosis), http.StatusOK)
	for _, id := range []int64{stories, heard, metamorphosis} {
		b.entry(id, `{"status":"read"}`)
	}
	b.entry(hidden, `{"status":"read","visibility":"private"}`)
	b.entry(wanted, `{"status":"want"}`)
	storiesWork := b.slugOf(b.workOf(stories))

	collection := b.page("book", storiesWork)
	want := []api.PublicContent{{Title: "Muodonmuutos", Slug: b.slugOf(b.workOf(metamorphosis))}, {Title: "Nälkätaiteilija"}, {Title: "Linna"}}
	if !reflect.DeepEqual(collection.Contents, want) {
		t.Errorf("contents = %+v, want %+v", collection.Contents, want)
	}
	story := b.page("book", b.slugOf(b.workOf(metamorphosis)))
	wantIn := []api.PublicWhole{{Kind: "book", Slug: storiesWork, Anchor: b.slugOf(heard), Title: "Kertomukset"}}
	if !reflect.DeepEqual(story.AlsoIn, wantIn) {
		t.Errorf("also in = %+v, want %+v", story.AlsoIn, wantIn)
	}
	if len(story.Contents) != 0 {
		t.Errorf("a story's contents = %+v", story.Contents)
	}
}

func TestABookReadInACollectionNamesIt(t *testing.T) {
	b := newBooksServer(t)
	stories := b.typed("Kertomukset", "Franz Kafka")
	metamorphosis := b.typed("Muodonmuutos", "Franz Kafka")
	b.put(fmt.Sprintf("/admin/books/%d/read-in", metamorphosis), fmt.Sprintf(`{"bookId":%d}`, stories), http.StatusOK)
	for _, id := range []int64{stories, metamorphosis} {
		b.entry(id, `{"status":"read"}`)
	}
	story := b.page("book", b.slugOf(b.workOf(metamorphosis)))
	wantIn := []api.PublicWhole{{Kind: "book", Slug: b.slugOf(b.workOf(stories)), Title: "Kertomukset"}}
	if !reflect.DeepEqual(story.AlsoIn, wantIn) {
		t.Errorf("also in = %+v, want %+v", story.AlsoIn, wantIn)
	}
}

func TestACoAuthorsPageListsTheBook(t *testing.T) {
	b := newBooksServer(t)
	diaries := b.added(`{"typed":{"title":"Päiväkirjat","author":"Franz Kafka","with":["Max Brod"]}}`)
	b.entry(diaries, `{"status":"read"}`)
	page := b.page("book", b.slugOf(b.workOf(diaries)))
	if len(page.By) != 2 || page.By[0].Title != "Franz Kafka" || page.By[1].Title != "Max Brod" || page.By[1].Slug != "max-brod" {
		t.Errorf("by = %+v", page.By)
	}
	coAuthor := b.page("author", "max-brod")
	if len(coAuthor.Works) != 1 || len(coAuthor.Works[0].Items) != 1 || coAuthor.Works[0].Items[0].Slug != b.slugOf(b.workOf(diaries)) {
		t.Errorf("works = %+v", coAuthor.Works)
	}
}

func TestAdminNamesTheAddressOfABooksWork(t *testing.T) {
	b := newBooksServer(t)
	main := b.typed("Muodonmuutos", "Franz Kafka")
	second := b.versionOf("The Metamorphosis", main)
	for _, path := range []string{fmt.Sprintf("/admin/items/%d", second), "/admin/items?q=metamorphosis"} {
		body := b.get(path)
		if want := fmt.Sprintf(`"workSlug":%q`, b.slugOf(b.workOf(main))); !strings.Contains(body, want) {
			t.Errorf("%s lacks %s: %s", path, want, body)
		}
	}
}

func (b *booksServer) hideReadBooksBySettings() {
	b.t.Helper()
	book, _ := kind.Get(kind.Book)
	settings, err := b.st.KindSettings(b.t.Context(), book)
	if err != nil {
		b.t.Fatal(err)
	}
	settings.StatusesShown = []string{kind.Reading}
	if _, err := b.st.SetKindSettings(b.t.Context(), book, settings); err != nil {
		b.t.Fatal(err)
	}
}

func TestAnAuthorShowsOnlyThroughAPublicBookUnlessApSaysSo(t *testing.T) {
	for _, hidden := range []struct {
		name string
		hide func(b *booksServer, linna int64)
	}{
		{"a private book", func(b *booksServer, linna int64) { b.entry(linna, `{"visibility":"private"}`) }},
		{"a book hidden by the book settings", func(b *booksServer, _ int64) { b.hideReadBooksBySettings() }},
	} {
		t.Run(hidden.name, func(t *testing.T) {
			b := newBooksServer(t)
			linna := b.typed("Linna", "Franz Kafka")
			b.entry(linna, `{"status":"read"}`)
			hidden.hide(b, linna)
			b.wantNoPage("author", "franz-kafka")
			if listed := b.publicList("kind=author"); len(listed) != 0 {
				t.Errorf("authors listed = %v", slugsOf(listed))
			}
			if n := b.shownCount("author"); n != 0 {
				t.Errorf("%d authors shown", n)
			}
			b.entry(b.authorAt("franz-kafka"), `{"visibility":"public"}`)
			if author := b.page("author", "franz-kafka"); author.Slug != "franz-kafka" {
				t.Errorf("author ap made public = %+v", author)
			}
		})
	}
}

func TestAnAuthorOfAPublicBookShows(t *testing.T) {
	b := newBooksServer(t)
	b.entry(b.typed("Linna", "Franz Kafka"), `{"status":"read"}`)
	if listed := b.publicList("kind=author"); len(listed) != 1 || listed[0].Slug != "franz-kafka" {
		t.Errorf("authors listed = %v", slugsOf(listed))
	}
}

func TestAnAuthorHiddenByTheirBooksTakesNoPlaceInTheRanking(t *testing.T) {
	b := newBooksServer(t)
	hidden := b.typed("Linna", "Franz Kafka")
	shown := b.typed("Rutto", "Albert Camus")
	b.entry(hidden, `{"status":"read","visibility":"private"}`)
	b.entry(shown, `{"status":"read"}`)
	b.entry(b.authorAt("franz-kafka"), `{"scores":{"prestige":"s"}}`)
	b.entry(b.authorAt("albert-camus"), `{"scores":{"prestige":"a"}}`)
	if author := b.page("author", "albert-camus"); author.Rank == nil || author.Rank.Place != 1 || author.Rank.Of != 1 {
		t.Errorf("rank = %+v", author.Rank)
	}
}

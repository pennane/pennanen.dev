package reading_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
)

func readDiscogs(t *testing.T, source, data string) map[string]any {
	t.Helper()
	values, err := reading.Read(source, json.RawMessage(data))
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func TestADiscogsReleaseReadsAsAnAlbum(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsRelease, `{"id":876796,"title":"Wild Frontier","artists":[{"id":41,"name":"Gary Moore (2)"}],"year":1987,"formats":[{"name":"Vinyl","qty":"1","descriptions":["LP","Album"]}],"labels":[{"name":"10 Records","catno":"DIX 56"}]}`)
	want := map[string]any{
		"title":            "Wild Frontier",
		"artists":          []string{"Gary Moore"},
		"artist_ids":       []string{"41"},
		"released":         "1987",
		"pressing_year":    "1987",
		"album_type":       "album",
		"format":           "LP",
		"label":            "10 Records",
		"catalogue_number": "DIX 56",
		"link":             "https://www.discogs.com/release/876796",
	}
	if !reflect.DeepEqual(values, want) {
		t.Errorf("values = %v", values)
	}
}

func TestAReissueShowsItsOriginalYear(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","year":2015,"originalYear":1967}`)
	if values["released"] != "1967" || values["pressing_year"] != "2015" {
		t.Errorf("values = %v", values)
	}
}

func TestAPressingWithoutAnOriginalYearIsItsOwnPressingYear(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","year":1987}`)
	if values["released"] != "1987" || values["pressing_year"] != "1987" {
		t.Errorf("values = %v", values)
	}
}

func TestADiscogsReleaseCoverIsItsDiscogsUrl(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","coverUrl":"https://i.discogs.com/abc.jpg"}`)
	if values["cover"] != "https://i.discogs.com/abc.jpg" {
		t.Errorf("cover = %v", values["cover"])
	}
}

func TestDiscogsAlbumTypes(t *testing.T) {
	cases := []struct{ name, formats, want string }{
		{"compilation", `[{"name":"Vinyl","qty":"1","descriptions":["LP","Compilation"]}]`, "compilation"},
		{"single description", `[{"name":"Vinyl","qty":"1","descriptions":["12\"","Single"]}]`, "single"},
		{"seven inch", `[{"name":"7\"","qty":"1","descriptions":[]}]`, "single"},
		{"seven inch album", `[{"name":"7\"","qty":"1","descriptions":["Album"]}]`, "album"},
		{"plain", `[{"name":"Vinyl","qty":"1","descriptions":["LP"]}]`, "album"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			values := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","formats":`+c.formats+`}`)
			if values["album_type"] != c.want {
				t.Errorf("album_type = %v", values["album_type"])
			}
		})
	}
}

func TestADoubleLPReadsAsTwoTimesLP(t *testing.T) {
	double := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","formats":[{"name":"Vinyl","qty":"2","descriptions":["LP"]}]}`)
	if double["format"] != "2×LP" {
		t.Errorf("format = %v", double["format"])
	}
	box := readDiscogs(t, record.SourceDiscogsRelease, `{"id":1,"title":"X","formats":[{"name":"Vinyl","qty":"6","descriptions":["7\""]},{"name":"Box Set"}]}`)
	if box["format"] != `6×7" + Box Set` {
		t.Errorf("format = %v", box["format"])
	}
}

func TestADiscogsArtistReadsItsNameWithoutSuffixes(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsArtist, `{"id":41,"name":"Gary Moore (2)"}`)
	if values["title"] != "Gary Moore" || values["link"] != "https://www.discogs.com/artist/41" {
		t.Errorf("values = %v", values)
	}
	star := readDiscogs(t, record.SourceDiscogsArtist, `{"id":5,"name":"Prince*"}`)
	if star["title"] != "Prince" {
		t.Errorf("title = %v", star["title"])
	}
}

func TestADiscogsTakeReadsItsDay(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsTake, `{"instanceId":7,"releaseId":876796,"dateAdded":"2021-05-10T08:38:44-07:00"}`)
	want := map[string]any{"release_id": "876796", "date_added": "2021-05-10"}
	if !reflect.DeepEqual(values, want) {
		t.Errorf("values = %v", values)
	}
}

func TestADiscogsTakeReadsItsFolder(t *testing.T) {
	values := readDiscogs(t, record.SourceDiscogsTake, `{"instanceId":7,"releaseId":876796,"dateAdded":"2021-05-10T08:38:44-07:00","folder":"For sale"}`)
	if values["folder"] != "For sale" {
		t.Errorf("folder = %v", values["folder"])
	}
}

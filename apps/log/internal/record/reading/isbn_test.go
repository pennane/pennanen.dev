package reading

import (
	"encoding/json"
	"testing"
)

func TestISBN13IsTheCheckedThirteenDigitFormOrNothing(t *testing.T) {
	for text, want := range map[string]string{
		"951200755X":               "9789512007554",
		"9789512007554":            "9789512007554",
		"978-951-20-0755-4":        "9789512007554",
		"978-951-0-50583-0 MP3":    "9789510505830",
		"9789512007555":            "",
		"951200755Y":               "",
		"951200755x":               "9789512007554",
		"b9-512-007-55-4-uid":      "",
		"951-0-12345-6 (sid.)":     "",
		"978-951-0-50583-0 (sid.)": "9789510505830",
		"3d5f1c7a-aaaa-bbbb":       "",
		"":                         "",
	} {
		if got := ISBN13(text); got != want {
			t.Errorf("ISBN13(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestAReviewKeepsItsHTMLInTheClaimAndReadsAsPlainText(t *testing.T) {
	for review, want := range map[string]string{
		"<div>Loistavia<br>esseitä</div>":  "Loistavia\nesseitä",
		"<p>One</p><p>Two &amp; three</p>": "One\nTwo & three",
		"4 < 5 and 6 > 5":                  "4 < 5 and 6 > 5",
		"just text":                        "just text",
	} {
		raw, _ := json.Marshal(BookSiteTake{Shelf: ShelfRead, Review: review})
		values, err := readBookSiteTake(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := values["review"]; got != want {
			t.Errorf("review %q reads as %q, want %q", review, got, want)
		}
	}
}

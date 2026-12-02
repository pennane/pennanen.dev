package spotify

import "testing"

func TestUnreadKeysAreDroppedAtEveryDepth(t *testing.T) {
	body := []byte(`{"albums":[{"available_markets":["FI"],"external_urls":{"spotify":"https://open.spotify.com/album/a"},"href":"https://api.spotify.com/v1/albums/a","id":"a","uri":"spotify:album:a","tracks":{"href":"h","next":"n","items":[{"artists":[{"external_urls":{"spotify":"s"},"href":"h","id":"r","name":"R","uri":"u"}],"available_markets":["SE"],"id":"t","duration_ms":215040,"linked_from":{"href":"h","id":"o","type":"track","uri":"u"},"preview_url":"p"}]}}],"name":"<&>"}`)
	want := `{"albums":[{"id":"a","tracks":{"items":[{"artists":[{"id":"r","name":"R"}],"duration_ms":215040,"id":"t","linked_from":{"id":"o","type":"track"}}],"next":"n"}}],"name":"<&>"}`
	if got := string(trimmed(body)); got != want {
		t.Fatalf("got %s", got)
	}
}

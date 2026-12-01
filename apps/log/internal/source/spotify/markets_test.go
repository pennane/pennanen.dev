package spotify

import "testing"

func TestMarketsAreDroppedAtEveryDepth(t *testing.T) {
	body := []byte(`{"albums":[{"available_markets":["FI"],"id":"a","tracks":{"items":[{"available_markets":["SE"],"id":"t","duration_ms":215040}]}}],"name":"<&>"}`)
	want := `{"albums":[{"id":"a","tracks":{"items":[{"duration_ms":215040,"id":"t"}]}}],"name":"<&>"}`
	if got := string(withoutMarkets(body)); got != want {
		t.Fatalf("got %s", got)
	}
}

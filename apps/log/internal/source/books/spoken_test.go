package books

import "testing"

func TestAValueIsSpokenAsAPersonWouldSayIt(t *testing.T) {
	for _, c := range []struct {
		value any
		want  string
	}{
		{nil, "nothing"},
		{[]string{}, "nothing"},
		{[]string{"Albert Camus", "A Friend"}, "Albert Camus, A Friend"},
		{"Pest", "Pest"},
		{1947, "1947"},
	} {
		if got := spoken(c.value); got != c.want {
			t.Errorf("spoken(%#v) = %q, want %q", c.value, got, c.want)
		}
	}
}

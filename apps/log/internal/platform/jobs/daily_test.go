package jobs

import (
	"testing"
	"time"
)

func TestNextWeekly(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	cases := []struct {
		name string
		from time.Time
		want time.Time
	}{
		{"wednesday waits for monday", at(16, 18), at(21, 5)},
		{"monday before the hour is today", at(21, 4), at(21, 5)},
		{"monday after the hour is next week", at(21, 6), at(28, 5)},
		{"sunday is tomorrow", at(20, 23), at(21, 5)},
	}
	for _, c := range cases {
		if got := nextWeekly(c.from, time.Monday, 5, 0); !got.Equal(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

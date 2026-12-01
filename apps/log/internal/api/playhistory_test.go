package api

import (
	"reflect"
	"testing"
)

func TestPlayHistoryCountsPlaysPerDayItWasPlayed(t *testing.T) {
	got := playHistoryOf([]string{"2026-11-14", "2026-09-03", "2026-11-14"})
	want := &PlayHistory{Plays: 3, FirstHeard: "2026-09", LastPlayed: "2026-11-14", ByDay: []DayPlays{{"2026-09-03", 1}, {"2026-11-14", 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("history = %+v, want %+v", got, want)
	}
}

func TestNoPlaysIsNoHistory(t *testing.T) {
	if got := playHistoryOf(nil); got != nil {
		t.Fatalf("history = %+v, want nil", got)
	}
}

package api

import (
	"reflect"
	"testing"
)

func TestPlayHistoryCountsEveryMonthBetweenFirstAndLast(t *testing.T) {
	got := playHistoryOf([]string{"2026-09-03", "2026-11-14", "2026-11-20"}, WithMonths)
	want := &PlayHistory{Plays: 3, FirstHeard: "2026-09", LastPlayed: "2026-11-20", ByMonth: []MonthPlays{{"2026-09", 1}, {"2026-10", 0}, {"2026-11", 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("history = %+v, want %+v", got, want)
	}
}

func TestPlayHistoryAcrossAYearEnd(t *testing.T) {
	got := playHistoryOf([]string{"2026-01-02", "2025-12-30"}, WithMonths)
	if got.FirstHeard != "2025-12" || !reflect.DeepEqual(got.ByMonth, []MonthPlays{{"2025-12", 1}, {"2026-01", 1}}) {
		t.Fatalf("history = %+v", got)
	}
}

func TestNoPlaysIsNoHistory(t *testing.T) {
	if got := playHistoryOf(nil, WithMonths); got != nil {
		t.Fatalf("history = %+v, want nil", got)
	}
}

func TestAPartsHistoryLeavesOutMonths(t *testing.T) {
	if got := playHistoryOf([]string{"2026-11-14"}, WithoutMonths); got.ByMonth != nil || got.Plays != 1 {
		t.Fatalf("history = %+v", got)
	}
}

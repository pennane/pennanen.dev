package spotify

import (
	"math"
	"testing"
)

func TestAPlayAYearBeforeTheLatestCountsHalf(t *testing.T) {
	latest := latestPlay([]play{{at: "2025-12-01T00:00:00Z"}, {at: "2026-12-01T00:00:00Z"}})
	if got := fadedSince("2026-12-01T00:00:00Z", latest); got != 1 {
		t.Fatalf("latest play counts %v", got)
	}
	if got := fadedSince("2025-12-01T00:00:00Z", latest); math.Abs(got-0.5) > 0.001 {
		t.Fatalf("a year old play counts %v", got)
	}
}

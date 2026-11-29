package api

import (
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type PlayHistory struct {
	Plays      int          `json:"plays"`
	FirstHeard string       `json:"firstHeard"`
	LastPlayed string       `json:"lastPlayed"`
	ByMonth    []MonthPlays `json:"byMonth,omitempty"`
}

type MonthPlays struct {
	Month string `json:"month"`
	Plays int    `json:"plays"`
}

type MonthSpan string

const (
	WithMonths    MonthSpan = "with-months"
	WithoutMonths MonthSpan = "without-months"
)

const (
	monthLayout = "2006-01"
	monthLength = len(monthLayout)
)

func playHistoryOf(days []string, months MonthSpan) *PlayHistory {
	if len(days) == 0 {
		return nil
	}
	sorted := slices.Sorted(slices.Values(days))
	history := &PlayHistory{
		Plays:      len(sorted),
		FirstHeard: sorted[0][:monthLength],
		LastPlayed: sorted[len(sorted)-1],
	}
	if months == WithMonths {
		history.ByMonth = playsByMonth(sorted)
	}
	return history
}

func playsByMonth(sortedDays []string) []MonthPlays {
	counts := map[string]int{}
	for _, day := range sortedDays {
		counts[day[:monthLength]]++
	}
	first, errFirst := time.Parse(monthLayout, sortedDays[0][:monthLength])
	last, errLast := time.Parse(monthLayout, sortedDays[len(sortedDays)-1][:monthLength])
	if errFirst != nil || errLast != nil {
		return nil
	}
	months := []MonthPlays{}
	for month := first; !month.After(last); month = month.AddDate(0, 1, 0) {
		key := month.Format(monthLayout)
		months = append(months, MonthPlays{Month: key, Plays: counts[key]})
	}
	return months
}

func (s *Server) playHistoryOfItem(r *http.Request, view store.ItemView) (*PlayHistory, error) {
	played, err := s.playedItemsOf(r, view)
	if err != nil || len(played) == 0 {
		return nil, err
	}
	days, err := s.Store.PlayDays(r.Context(), played)
	if err != nil {
		return nil, err
	}
	return playHistoryOf(slices.Concat(slices.Collect(maps.Values(days))...), WithMonths), nil
}

func (s *Server) playedItemsOf(r *http.Request, view store.ItemView) ([]int64, error) {
	switch view.Kind {
	case kind.Track:
		return []int64{view.ID}, nil
	case kind.Album:
		return s.Store.PartsOf(r.Context(), view.ID)
	}
	return nil, nil
}

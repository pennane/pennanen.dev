package api

import (
	"maps"
	"net/http"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type PlayHistory struct {
	Plays      int        `json:"plays"`
	FirstHeard string     `json:"firstHeard"`
	LastPlayed string     `json:"lastPlayed"`
	ByDay      []DayPlays `json:"byDay"`
}

type DayPlays struct {
	Day   string `json:"day"`
	Plays int    `json:"plays"`
}

const monthLength = len("2006-01")

func playHistoryOf(days []string) *PlayHistory {
	if len(days) == 0 {
		return nil
	}
	sorted := slices.Sorted(slices.Values(days))
	return &PlayHistory{
		Plays:      len(sorted),
		FirstHeard: sorted[0][:monthLength],
		LastPlayed: sorted[len(sorted)-1],
		ByDay:      playsByDay(sorted),
	}
}

func playsByDay(sortedDays []string) []DayPlays {
	byDay := []DayPlays{}
	for _, day := range sortedDays {
		if last := len(byDay) - 1; last >= 0 && byDay[last].Day == day {
			byDay[last].Plays++
			continue
		}
		byDay = append(byDay, DayPlays{Day: day, Plays: 1})
	}
	return byDay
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
	return playHistoryOf(slices.Concat(slices.Collect(maps.Values(days))...)), nil
}

func (s *Server) playedItemsOf(r *http.Request, view store.ItemView) ([]int64, error) {
	switch view.Kind {
	case kind.Track:
		return []int64{view.ID}, nil
	case kind.Album:
		return s.Store.PartsOf(r.Context(), view.ID)
	case kind.Artist:
		return s.Store.MadeOfKind(r.Context(), view.ID, kind.Track)
	}
	return nil, nil
}

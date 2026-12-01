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
	Plays      int    `json:"plays"`
	FirstHeard string `json:"firstHeard"`
	LastPlayed string `json:"lastPlayed"`
	Days       []int  `json:"days"`
}

const (
	monthLength = len("2006-01")
	hoursInADay = 24
)

func playHistoryOf(days []string) *PlayHistory {
	if len(days) == 0 {
		return nil
	}
	sorted := slices.Sorted(slices.Values(days))
	return &PlayHistory{
		Plays:      len(sorted),
		FirstHeard: sorted[0][:monthLength],
		LastPlayed: sorted[len(sorted)-1],
		Days:       packedDays(sorted),
	}
}

func packedDays(sortedDays []string) []int {
	packed := []int{}
	previous, last := 0, -1
	for _, day := range sortedDays {
		number := dayNumber(day)
		if last >= 0 && number == previous {
			packed[last]++
			continue
		}
		packed = append(packed, number-previous, 1)
		previous, last = number, len(packed)-1
	}
	return packed
}

func dayNumber(day string) int {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return 0
	}
	return int(t.Unix() / int64(time.Hour.Seconds()*hoursInADay))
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

func (s *Server) playHistoriesOf(r *http.Request, views []store.ItemView) ([]*PlayHistory, error) {
	playedBy := make([][]int64, len(views))
	everyPlayed := []int64{}
	for i, v := range views {
		played, err := s.playedItemsOf(r, v)
		if err != nil {
			return nil, err
		}
		playedBy[i] = played
		everyPlayed = append(everyPlayed, played...)
	}
	days, err := s.Store.PlayDays(r.Context(), slices.Compact(slices.Sorted(slices.Values(everyPlayed))))
	if err != nil {
		return nil, err
	}
	histories := make([]*PlayHistory, len(views))
	for i, played := range playedBy {
		each := [][]string{}
		for _, id := range played {
			each = append(each, days[id])
		}
		histories[i] = playHistoryOf(slices.Concat(each...))
	}
	return histories, nil
}

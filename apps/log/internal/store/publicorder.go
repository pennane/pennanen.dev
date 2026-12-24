package store

import (
	"cmp"
	"context"
	"math"
	"slices"
	"sync"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const everyKind = ""

type orderKey struct {
	kind  string
	reach Reach
}

type publicOrders struct {
	mu      sync.Mutex
	commits uint64
	byKey   map[orderKey][]int64
}

func (s *Store) publicOrder(ctx context.Context, kindName string, reach Reach) ([]int64, error) {
	s.orders.mu.Lock()
	defer s.orders.mu.Unlock()
	commits := db.Commits()
	if s.orders.byKey == nil || s.orders.commits != commits {
		s.orders.byKey = map[orderKey][]int64{}
		s.orders.commits = commits
	}
	key := orderKey{kind: kindName, reach: reach}
	if order, found := s.orders.byKey[key]; found {
		return order, nil
	}
	order, err := s.readPublicOrder(ctx, kindName, reach)
	if err == nil {
		order, err = s.rankedFirst(ctx, kindName, order)
	}
	if err == nil {
		order, err = s.oneVersionPerWork(ctx, kindName, reach, order)
	}
	if err != nil {
		return nil, err
	}
	s.orders.byKey[key] = order
	return order, nil
}

func (s *Store) readPublicOrder(ctx context.Context, kindName string, reach Reach) ([]int64, error) {
	where, args, err := s.publicWhere(ctx, kindName, reach)
	if err != nil {
		return nil, err
	}
	return s.itemIDs(ctx, `
		SELECT i.id FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+where+`
		ORDER BY `+leadingOf(kindName)+unrankedOrderOf(kindName)+` DESC, `+tieBreakOf(kindName), args...)
}

func (s *Store) rankedFirst(ctx context.Context, kindName string, order []int64) ([]int64, error) {
	k, known := kind.Get(kindName)
	if !known || k.Leading != kind.ScoredLead {
		return order, nil
	}
	ranks, err := s.ranksOf(ctx, k)
	if err != nil {
		return nil, err
	}
	rankOf := func(id int64) int {
		if rank, ranked := ranks[id]; ranked {
			return rank
		}
		return math.MaxInt
	}
	ranked := slices.Clone(order)
	slices.SortStableFunc(ranked, func(a, b int64) int { return cmp.Compare(rankOf(a), rankOf(b)) })
	return ranked, nil
}

func tieBreakOf(kindName string) string {
	k, known := kind.Get(kindName)
	if known && k.Leading == kind.MostMeasuredLeads {
		return `i.id DESC`
	}
	return `coalesce(e.updated_at, i.created_at) DESC, i.id DESC`
}

func leadingOf(kindName string) string {
	k, known := kind.Get(kindName)
	if known && k.Leading == kind.MostMeasuredLeads {
		return ""
	}
	return scoredFirst + ", "
}

func (s *Store) PublicOrder(ctx context.Context, kindName string, among Among) ([]int64, error) {
	return s.publicOrder(ctx, kindName, among.reach)
}

func (s *Store) publicIDs(ctx context.Context, kindName string, among Among) ([]int64, error) {
	order, err := s.publicOrder(ctx, kindName, among.reach)
	if err != nil {
		return nil, err
	}
	if among.madeBy == byAnyone {
		return order, nil
	}
	made, err := s.MadeOfKind(ctx, among.madeBy, kindName)
	if err != nil {
		return nil, err
	}
	return keptOf(order, made), nil
}

func keptOf(order, kept []int64) []int64 {
	keep := make(map[int64]struct{}, len(kept))
	for _, id := range kept {
		keep[id] = struct{}{}
	}
	found := []int64{}
	for _, id := range order {
		if _, on := keep[id]; on {
			found = append(found, id)
		}
	}
	return found
}

func pageOf(ids []int64, limit, offset int) []int64 {
	start := min(max(0, offset), len(ids))
	return ids[start:min(start+limit, len(ids))]
}

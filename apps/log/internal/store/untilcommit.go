package store

import (
	"sync"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
)

type untilNextCommit[K comparable, V any] struct {
	mu      sync.Mutex
	commits uint64
	byKey   map[K]V
}

func (m *untilNextCommit[K, V]) get(key K, read func() (V, error)) (V, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	commits := db.Commits()
	if m.byKey == nil || m.commits != commits {
		m.byKey = map[K]V{}
		m.commits = commits
	}
	if value, found := m.byKey[key]; found {
		return value, nil
	}
	value, err := read()
	if err != nil {
		return value, err
	}
	m.byKey[key] = value
	return value, nil
}

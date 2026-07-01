package limiter

import (
	"context"
	"sync"
	"time"
)

type mockStrategy struct {
	mu       sync.Mutex
	counters map[string]int64
	blocked  map[string]time.Time
}

func newMockStrategy() *mockStrategy {
	return &mockStrategy{
		counters: make(map[string]int64),
		blocked:  make(map[string]time.Time),
	}
}

func (m *mockStrategy) Increment(_ context.Context, key string, _ time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counters[key]++
	return m.counters[key], nil
}

func (m *mockStrategy) IsBlocked(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	until, ok := m.blocked[key]
	if !ok {
		return false, nil
	}
	if time.Now().After(until) {
		delete(m.blocked, key)
		return false, nil
	}
	return true, nil
}

func (m *mockStrategy) Block(_ context.Context, key string, duration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blocked[key] = time.Now().Add(duration)
	return nil
}

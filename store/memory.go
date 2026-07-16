package store

import (
	"context"
	"sync"
	"time"

	"billing/domain"
)

// InMemoryStore is a concurrency-safe, in-memory UsageStore. Reads and writes
// are guarded by an RWMutex so ingestion and invoicing may run concurrently.
type InMemoryStore struct {
	mu           sync.RWMutex
	byUser       map[string][]domain.UsageEvent
	seenEventIDs map[string]struct{} // idempotency set
}

// NewInMemoryStore returns an empty store ready for use.
func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		byUser:       make(map[string][]domain.UsageEvent),
		seenEventIDs: make(map[string]struct{}),
	}
}

// Add validates the event, normalizes its timestamp to UTC, and appends it.
// Duplicate EventIDs are silently ignored (idempotent).
func (s *InMemoryStore) Add(ctx context.Context, e domain.UsageEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.Validate(); err != nil {
		return err
	}
	e = e.Normalized()

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, seen := s.seenEventIDs[e.EventID]; seen {
		return nil // idempotent no-op
	}
	s.seenEventIDs[e.EventID] = struct{}{}
	s.byUser[e.UserID] = append(s.byUser[e.UserID], e)
	return nil
}

// EventsFor returns a snapshot of the user's events in [start, end). The filter
// is strict: an event at exactly start is included; at exactly end is excluded.
// Results are copied so callers cannot mutate stored state.
func (s *InMemoryStore) EventsFor(ctx context.Context, userID string, start, end time.Time) ([]domain.UsageEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start = start.UTC()
	end = end.UTC()

	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.UsageEvent
	for _, e := range s.byUser[userID] {
		ts := e.Timestamp
		// half-open: start <= ts < end
		if !ts.Before(start) && ts.Before(end) {
			out = append(out, e)
		}
	}
	return out, nil
}

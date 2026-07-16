// Package store defines the persistence seam for usage events. The engine
// depends only on the UsageStore interface, so an in-memory implementation can
// be swapped for a database-backed one at the composition root without touching
// the engine.
package store

import (
	"context"
	"time"

	"billing/domain"
)

// UsageStore is the storage abstraction the engine depends on.
type UsageStore interface {
	// Add records a usage event. It is idempotent on EventID: a duplicate
	// EventID is a no-op, not an error, so at-least-once delivery and replays
	// never double-bill.
	Add(ctx context.Context, e domain.UsageEvent) error

	// EventsFor returns the user's events whose timestamps fall in the
	// half-open interval [start, end). Order is unspecified; callers must not
	// depend on it.
	EventsFor(ctx context.Context, userID string, start, end time.Time) ([]domain.UsageEvent, error)
}

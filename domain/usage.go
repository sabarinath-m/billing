package domain

import (
	"fmt"
	"time"
)

// UsageEvent is a single metered usage record scoped to a (user, resource)
// pair. It is a value type, immutable after construction.
type UsageEvent struct {
	EventID     string    // idempotency key; caller- or ingest-generated
	UserID      string    // owning user
	ResourceID  string    // resource the usage is attributed to
	ServiceType string    // maps to a configured pricing strategy
	Quantity    Money     // exact; never float
	Unit        string    // e.g. "GB-hours", "requests"
	Timestamp   time.Time // normalized to UTC on ingest
}

// Normalized returns a copy with the timestamp converted to UTC, so period
// boundary comparisons never drift by timezone.
func (e UsageEvent) Normalized() UsageEvent {
	e.Timestamp = e.Timestamp.UTC()
	return e
}

// Validate enforces input hygiene at the ingest boundary. Quantity must be
// strictly positive, identifiers non-empty, and the timestamp set.
func (e UsageEvent) Validate() error {
	switch {
	case e.EventID == "":
		return fmt.Errorf("%w: empty EventID", ErrInvalidEvent)
	case e.UserID == "":
		return fmt.Errorf("%w: empty UserID (event %s)", ErrInvalidEvent, e.EventID)
	case e.ResourceID == "":
		return fmt.Errorf("%w: empty ResourceID (event %s)", ErrInvalidEvent, e.EventID)
	case e.ServiceType == "":
		return fmt.Errorf("%w: empty ServiceType (event %s)", ErrInvalidEvent, e.EventID)
	case e.Unit == "":
		return fmt.Errorf("%w: empty Unit (event %s)", ErrInvalidEvent, e.EventID)
	case e.Quantity.Sign() <= 0:
		return fmt.Errorf("%w: quantity must be positive, got %s (event %s)", ErrInvalidEvent, e.Quantity, e.EventID)
	case e.Timestamp.IsZero():
		return fmt.Errorf("%w: zero timestamp (event %s)", ErrInvalidEvent, e.EventID)
	}
	return nil
}

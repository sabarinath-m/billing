package store

import (
	"context"
	"sync"
	"testing"
	"time"

	"billing/domain"
)

func ev(id, user, res string, day int) domain.UsageEvent {
	return domain.UsageEvent{
		EventID:     id,
		UserID:      user,
		ResourceID:  res,
		ServiceType: "storage",
		Quantity:    domain.MustParseMoney("1"),
		Unit:        "GB",
		Timestamp:   time.Date(2026, 7, day, 0, 0, 0, 0, time.UTC),
	}
}

func TestHalfOpenBoundaries(t *testing.T) {
	ctx := context.Background()
	s := NewInMemoryStore()
	start := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC)

	atStart := ev("s", "u", "r", 10) // == start, included
	atEnd := ev("e", "u", "r", 20)   // == end, excluded
	inside := ev("i", "u", "r", 15)  // included
	before := ev("b", "u", "r", 9)   // excluded

	for _, e := range []domain.UsageEvent{atStart, atEnd, inside, before} {
		if err := s.Add(ctx, e); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.EventsFor(ctx, "u", start, end)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, e := range got {
		ids[e.EventID] = true
	}
	if !ids["s"] || !ids["i"] {
		t.Error("start and inside events must be included")
	}
	if ids["e"] || ids["b"] {
		t.Error("end and before events must be excluded")
	}
}

func TestIdempotentAdd(t *testing.T) {
	ctx := context.Background()
	s := NewInMemoryStore()
	e := ev("dup", "u", "r", 15)
	for i := 0; i < 3; i++ {
		if err := s.Add(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.EventsFor(ctx, "u",
		time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC))
	if len(got) != 1 {
		t.Errorf("duplicate EventID stored %d times, want 1", len(got))
	}
}

func TestUserIsolation(t *testing.T) {
	ctx := context.Background()
	s := NewInMemoryStore()
	_ = s.Add(ctx, ev("1", "alice", "r", 15))
	_ = s.Add(ctx, ev("2", "bob", "r", 15))
	got, _ := s.EventsFor(ctx, "alice",
		time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC))
	if len(got) != 1 || got[0].UserID != "alice" {
		t.Errorf("user isolation broken: %+v", got)
	}
}

func TestInvalidEventRejected(t *testing.T) {
	ctx := context.Background()
	s := NewInMemoryStore()
	bad := ev("x", "u", "r", 15)
	bad.Quantity = domain.MustParseMoney("0") // non-positive
	if err := s.Add(ctx, bad); err == nil {
		t.Error("expected validation error for non-positive quantity")
	}
}

func TestConcurrentAddAndRead(t *testing.T) {
	ctx := context.Background()
	s := NewInMemoryStore()
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		id := string(rune('a'+i%26)) + time.Duration(i).String()
		go func(id string) {
			defer wg.Done()
			_ = s.Add(ctx, ev(id, "u", "r", 15))
		}(id)
		go func() {
			defer wg.Done()
			_, _ = s.EventsFor(ctx, "u", start, end)
		}()
	}
	wg.Wait()
}

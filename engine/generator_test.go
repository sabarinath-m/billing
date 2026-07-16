package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"billing/config"
	"billing/domain"
	"billing/store"
)

const testConfig = `{
  "version": 1,
  "services": {
    "storage": { "billing_type": "flat_per_unit", "params": { "rate": "0.02" } },
    "compute": { "billing_type": "tiered", "params": { "tiers": [
      { "up_to": "100", "rate": "0.10" },
      { "up_to": "1000", "rate": "0.08" },
      { "up_to": null, "rate": "0.05" } ] } },
    "api": { "billing_type": "subscription_overage", "params": {
      "base_fee": "50", "included_units": "1000000", "overage_rate": "0.001" } }
  }
}`

var (
	pStart = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	pEnd   = time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
)

func mustConfig(t testing.TB) *config.PricingConfig {
	t.Helper()
	cfg, err := config.Parse([]byte(testConfig))
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	return cfg
}

func mkEvent(id, res, svc, qty string, day int) domain.UsageEvent {
	return domain.UsageEvent{
		EventID:     id,
		UserID:      "u",
		ResourceID:  res,
		ServiceType: svc,
		Quantity:    domain.MustParseMoney(qty),
		Unit:        "units",
		Timestamp:   time.Date(2026, 7, day, 0, 0, 0, 0, time.UTC),
	}
}

// sampleEvents spans three services with aggregation within resources.
func sampleEvents() []domain.UsageEvent {
	return []domain.UsageEvent{
		mkEvent("1", "vol-1", "storage", "300", 10),
		mkEvent("2", "vol-1", "storage", "200", 3),
		mkEvent("3", "vm-1", "compute", "1000", 5),
		mkEvent("4", "vm-1", "compute", "500", 20),
		mkEvent("5", "key-1", "api", "1500000", 15),
	}
}

func generate(t testing.TB, events []domain.UsageEvent) domain.Invoice {
	t.Helper()
	ctx := context.Background()
	st := store.NewInMemoryStore()
	for _, e := range events {
		if err := st.Add(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	gen := New(st, mustConfig(t), nil)
	inv, err := gen.Generate(ctx, "u", pStart, pEnd)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return inv
}

func TestEndToEndInvoice(t *testing.T) {
	inv := generate(t, sampleEvents())

	if len(inv.LineItems) != 3 {
		t.Fatalf("got %d line items, want 3", len(inv.LineItems))
	}
	// deterministic sorted resource order: key-1, vm-1, vol-1
	wantOrder := []string{"key-1", "vm-1", "vol-1"}
	for i, li := range inv.LineItems {
		if li.ResourceID != wantOrder[i] {
			t.Errorf("line item %d resource = %s, want %s", i, li.ResourceID, wantOrder[i])
		}
	}
	assertMoney(t, "storage subtotal", inv.ServiceSubtotal["storage"], "10.00")
	assertMoney(t, "compute subtotal", inv.ServiceSubtotal["compute"], "107.00")
	assertMoney(t, "api subtotal", inv.ServiceSubtotal["api"], "550.00")
	assertMoney(t, "total", inv.Total, "667.00")
}

func assertMoney(t *testing.T, label string, got domain.Money, want string) {
	t.Helper()
	if got.Cmp(domain.MustParseMoney(want)) != 0 {
		t.Errorf("%s = %s, want %s", label, got, want)
	}
}

func TestEmptyPeriodZeroInvoice(t *testing.T) {
	inv := generate(t, nil)
	if len(inv.LineItems) != 0 {
		t.Errorf("expected no line items, got %d", len(inv.LineItems))
	}
	if !inv.Total.IsZero() {
		t.Errorf("expected zero total, got %s", inv.Total)
	}
}

func TestUnknownServiceIsTypedError(t *testing.T) {
	ctx := context.Background()
	st := store.NewInMemoryStore()
	_ = st.Add(ctx, mkEvent("1", "r", "nonexistent-service", "5", 10))
	gen := New(st, mustConfig(t), nil)
	_, err := gen.Generate(ctx, "u", pStart, pEnd)
	if !errors.Is(err, domain.ErrUnknownService) {
		t.Errorf("got %v, want ErrUnknownService", err)
	}
}

func TestInvalidPeriod(t *testing.T) {
	gen := New(store.NewInMemoryStore(), mustConfig(t), nil)
	_, err := gen.Generate(context.Background(), "u", pEnd, pStart) // start > end
	if !errors.Is(err, domain.ErrInvalidPeriod) {
		t.Errorf("got %v, want ErrInvalidPeriod", err)
	}
	_, err = gen.Generate(context.Background(), "u", pStart, pStart) // start == end
	if !errors.Is(err, domain.ErrInvalidPeriod) {
		t.Errorf("equal bounds: got %v, want ErrInvalidPeriod", err)
	}
}

func TestConflictingServiceForResource(t *testing.T) {
	ctx := context.Background()
	st := store.NewInMemoryStore()
	_ = st.Add(ctx, mkEvent("1", "shared", "storage", "5", 10))
	_ = st.Add(ctx, mkEvent("2", "shared", "compute", "5", 11))
	gen := New(st, mustConfig(t), nil)
	_, err := gen.Generate(ctx, "u", pStart, pEnd)
	if !errors.Is(err, domain.ErrInvalidEvent) {
		t.Errorf("got %v, want ErrInvalidEvent", err)
	}
}

// TestOrderIndependence covers brief constraint #3: events arrive out of order,
// and correctness must not depend on insertion order. Several permutations of
// the same events must all produce the identical invoice.
func TestOrderIndependence(t *testing.T) {
	reference := generate(t, sampleEvents())

	events := sampleEvents()
	reversed := make([]domain.UsageEvent, len(events))
	for i, e := range events {
		reversed[len(events)-1-i] = e
	}
	// A fixed non-trivial shuffle in addition to the reversal.
	shuffled := sampleEvents()
	order := []int{4, 1, 3, 0, 2}
	reordered := make([]domain.UsageEvent, len(shuffled))
	for i, j := range order {
		reordered[i] = shuffled[j]
	}

	for name, perm := range map[string][]domain.UsageEvent{
		"reversed": reversed,
		"shuffled": reordered,
	} {
		got := generate(t, perm)
		if got.Total.Cmp(reference.Total) != 0 {
			t.Errorf("%s: total = %s, want %s", name, got.Total, reference.Total)
		}
		if len(got.LineItems) != len(reference.LineItems) {
			t.Errorf("%s: %d line items, want %d", name, len(got.LineItems), len(reference.LineItems))
		}
		for i := range got.LineItems {
			g, w := got.LineItems[i], reference.LineItems[i]
			if g.ResourceID != w.ResourceID || g.ServiceType != w.ServiceType ||
				g.Unit != w.Unit || g.Quantity.Cmp(w.Quantity) != 0 || g.Amount.Cmp(w.Amount) != 0 {
				t.Errorf("%s: line item %d = %+v, want %+v", name, i, g, w)
			}
		}
	}
}

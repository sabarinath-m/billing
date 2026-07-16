// Package engine assembles invoices from stored usage and configured pricing.
// It depends only on interfaces (store.UsageStore, pricing.Strategy) and data
// (config, domain) — never on any concrete store or strategy — so both are
// swappable at the composition root.
package engine

import (
	"context"
	"fmt"
	"sort"
	"time"

	"billing/config"
	"billing/domain"
	"billing/internal/obs"
	"billing/store"
)

// InvoiceGenerator produces invoices for a user over a billing period. It holds
// only immutable references, so a single instance may serve many goroutines.
type InvoiceGenerator struct {
	store   store.UsageStore
	config  *config.PricingConfig
	metrics obs.Metrics
}

// New builds an InvoiceGenerator. A nil metrics is replaced with a no-op.
func New(s store.UsageStore, cfg *config.PricingConfig, metrics obs.Metrics) *InvoiceGenerator {
	if metrics == nil {
		metrics = obs.NopMetrics{}
	}
	return &InvoiceGenerator{store: s, config: cfg, metrics: metrics}
}

// aggregate accumulates a resource's total quantity along with the service and
// unit it belongs to.
type aggregate struct {
	serviceType string
	unit        string
	quantity    domain.Money
}

// Generate assembles the invoice for userID over the half-open period
// [start, end). Aggregation is by summation, so event arrival order is
// irrelevant. Line items are emitted in sorted resource order for determinism.
func (g *InvoiceGenerator) Generate(ctx context.Context, userID string, start, end time.Time) (domain.Invoice, error) {
	if !start.Before(end) {
		return domain.Invoice{}, fmt.Errorf("%w: [%s, %s)", domain.ErrInvalidPeriod, start, end)
	}

	events, err := g.store.EventsFor(ctx, userID, start, end)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("engine: loading events: %w", err)
	}

	// Aggregate quantity per resource (order-independent summation).
	byResource := make(map[string]*aggregate)
	for _, e := range events {
		agg, ok := byResource[e.ResourceID]
		if !ok {
			byResource[e.ResourceID] = &aggregate{
				serviceType: e.ServiceType,
				unit:        e.Unit,
				quantity:    e.Quantity,
			}
			continue
		}
		if agg.serviceType != e.ServiceType {
			return domain.Invoice{}, fmt.Errorf("%w: resource %q has conflicting service types %q and %q",
				domain.ErrInvalidEvent, e.ResourceID, agg.serviceType, e.ServiceType)
		}
		agg.quantity = agg.quantity.Add(e.Quantity)
	}

	// Deterministic order.
	resources := make([]string, 0, len(byResource))
	for id := range byResource {
		resources = append(resources, id)
	}
	sort.Strings(resources)

	inv := domain.Invoice{
		UserID:          userID,
		PeriodStart:     start.UTC(),
		PeriodEnd:       end.UTC(),
		ServiceSubtotal: make(map[string]domain.Money),
		Total:           domain.Zero(),
	}

	for _, resID := range resources {
		agg := byResource[resID]

		pricer, ok := g.config.Pricer(agg.serviceType)
		if !ok {
			return domain.Invoice{}, fmt.Errorf("%w: %q (resource %q)", domain.ErrUnknownService, agg.serviceType, resID)
		}

		charge, err := pricer.Price(agg.quantity)
		if err != nil {
			return domain.Invoice{}, fmt.Errorf("engine: pricing resource %q: %w", resID, err)
		}
		amount := charge.Round()

		inv.LineItems = append(inv.LineItems, domain.LineItem{
			ResourceID:  resID,
			ServiceType: agg.serviceType,
			Quantity:    agg.quantity,
			Unit:        agg.unit,
			Amount:      amount,
		})

		subtotal := inv.ServiceSubtotal[agg.serviceType]
		inv.ServiceSubtotal[agg.serviceType] = subtotal.Add(amount)
		inv.Total = inv.Total.Add(amount)
	}

	g.metrics.ObserveInvoice(userID, len(inv.LineItems), inv.Total)
	return inv, nil
}

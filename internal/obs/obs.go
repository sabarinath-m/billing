// Package obs provides observability helpers built only on the standard
// library: structured logging via log/slog and a small Metrics seam that a real
// backend can implement later without touching call sites.
package obs

import (
	"io"
	"log/slog"

	"billing/domain"
)

// NewLogger returns a text slog.Logger writing to w at the given level.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

// Metrics is the metric-emission seam. The default is a no-op; the demo wires a
// slog-backed implementation. A production backend (Prometheus, StatsD) can
// implement this interface and be injected at the composition root.
type Metrics interface {
	IncrEventsIngested(service string, n int)
	ObserveInvoice(user string, lineItems int, total domain.Money)
}

// NopMetrics discards all metrics. Safe as a zero-config default.
type NopMetrics struct{}

func (NopMetrics) IncrEventsIngested(string, int)           {}
func (NopMetrics) ObserveInvoice(string, int, domain.Money) {}

// SlogMetrics logs metric events through an slog.Logger.
type SlogMetrics struct{ Log *slog.Logger }

func (m SlogMetrics) IncrEventsIngested(service string, n int) {
	m.Log.Info("events.ingested", "service", service, "count", n)
}

func (m SlogMetrics) ObserveInvoice(user string, lineItems int, total domain.Money) {
	m.Log.Info("invoice.generated", "user", user, "line_items", lineItems, "total", total.String())
}

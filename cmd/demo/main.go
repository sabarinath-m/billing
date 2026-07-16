// Command demo is the composition root: it wires the concrete InMemoryStore and
// the configured strategies into the engine, seeds sample usage, and prints
// invoices. The engine never sees these concrete types directly — they are
// injected here.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"billing/config"
	"billing/domain"
	"billing/engine"
	"billing/internal/obs"
	"billing/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "demo failed:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()

	logger := obs.NewLogger(os.Stderr, slog.LevelInfo)
	metrics := obs.SlogMetrics{Log: logger}

	cfg, err := config.Load("config/pricing.json")
	if err != nil {
		return err
	}
	logger.Info("config.loaded", "version", cfg.Version, "services", len(cfg.Services))

	st := store.NewInMemoryStore()
	gen := engine.New(st, cfg, metrics)

	period := struct{ start, end time.Time }{
		start: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		end:   time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
	}

	for _, e := range seedEvents(period.start) {
		if err := st.Add(ctx, e); err != nil {
			return err
		}
		metrics.IncrEventsIngested(e.ServiceType, 1)
	}

	// Demonstrate idempotency: re-adding a seeded event is a no-op.
	dup := seedEvents(period.start)[0]
	if err := st.Add(ctx, dup); err != nil {
		return err
	}

	for _, user := range []string{"user-alice", "user-bob"} {
		inv, err := gen.Generate(ctx, user, period.start, period.end)
		if err != nil {
			return err
		}
		printInvoice(inv)
	}
	return nil
}

// seedEvents returns a fixed, out-of-order set of events across two users and
// four services (one per billing type). Some services receive multiple events
// for the same resource to exercise aggregation.
func seedEvents(base time.Time) []domain.UsageEvent {
	at := func(days int) time.Time { return base.AddDate(0, 0, days) }
	q := domain.MustParseMoney

	return []domain.UsageEvent{
		// Alice — storage (flat), split across two events, one resource.
		{EventID: "a1", UserID: "user-alice", ResourceID: "vol-1", ServiceType: "storage", Quantity: q("300"), Unit: "GB-months", Timestamp: at(10)},
		{EventID: "a2", UserID: "user-alice", ResourceID: "vol-1", ServiceType: "storage", Quantity: q("200"), Unit: "GB-months", Timestamp: at(2)},
		// Alice — compute (tiered), one resource crossing bands (1500 units).
		{EventID: "a3", UserID: "user-alice", ResourceID: "vm-1", ServiceType: "compute", Quantity: q("1000"), Unit: "vCPU-hours", Timestamp: at(5)},
		{EventID: "a4", UserID: "user-alice", ResourceID: "vm-1", ServiceType: "compute", Quantity: q("500"), Unit: "vCPU-hours", Timestamp: at(20)},
		// Alice — api (subscription+overage), over the included allowance.
		{EventID: "a5", UserID: "user-alice", ResourceID: "key-1", ServiceType: "api", Quantity: q("1500000"), Unit: "requests", Timestamp: at(15)},

		// Bob — bandwidth (graduated_capped), enough to hit the cap.
		{EventID: "b1", UserID: "user-bob", ResourceID: "cdn-1", ServiceType: "bandwidth", Quantity: q("50000"), Unit: "GB", Timestamp: at(3)},
		// Bob — storage below any threshold.
		{EventID: "b2", UserID: "user-bob", ResourceID: "vol-2", ServiceType: "storage", Quantity: q("42"), Unit: "GB-months", Timestamp: at(1)},

		// Out-of-period event (should never bill): after end.
		{EventID: "b3", UserID: "user-bob", ResourceID: "vol-2", ServiceType: "storage", Quantity: q("9999"), Unit: "GB-months", Timestamp: base.AddDate(0, 2, 0)},
	}
}

// printInvoice renders an invoice as an aligned, human-readable table. Column
// widths are computed from the data so nothing is truncated or ragged, money is
// right-aligned, and large numbers carry thousands separators.
func printInvoice(inv domain.Invoice) {
	const gutter = 2 // spaces between columns

	// Pre-format every cell as it will appear.
	type row struct{ resource, service, qty, unit, amount string }
	rows := make([]row, len(inv.LineItems))
	for i, li := range inv.LineItems {
		rows[i] = row{
			resource: li.ResourceID,
			service:  li.ServiceType,
			qty:      group(li.Quantity.Decimal()),
			unit:     li.Unit,
			amount:   money(li.Amount),
		}
	}

	// Column widths, headers included.
	wRes, wSvc, wQty, wUnit, wAmt := len("RESOURCE"), len("SERVICE"), len("QUANTITY"), len("UNIT"), len("AMOUNT")
	for _, r := range rows {
		wRes = max(wRes, len(r.resource))
		wSvc = max(wSvc, len(r.service))
		wQty = max(wQty, len(r.qty))
		wUnit = max(wUnit, len(r.unit))
		wAmt = max(wAmt, len(r.amount))
	}
	services := sortedKeys(inv.ServiceSubtotal)
	for _, svc := range services {
		wAmt = max(wAmt, len(money(inv.ServiceSubtotal[svc])))
	}
	wAmt = max(wAmt, len(money(inv.Total)))

	// Total printable width of a table line, used for rules and right-flush rows.
	width := wRes + wSvc + wQty + wUnit + wAmt + 4*gutter
	rule := strings.Repeat("─", width)
	rowFmt := fmt.Sprintf("%%-%ds%s%%-%ds%s%%%ds%s%%-%ds%s%%%ds\n",
		wRes, sp(gutter), wSvc, sp(gutter), wQty, sp(gutter), wUnit, sp(gutter), wAmt)

	fmt.Println()
	fmt.Println(rule)
	fmt.Printf("Invoice · %s\n", inv.UserID)
	fmt.Printf("Period %s → %s  (end exclusive)\n",
		inv.PeriodStart.Format("2006-01-02"), inv.PeriodEnd.Format("2006-01-02"))
	fmt.Println(rule)

	fmt.Printf(rowFmt, "RESOURCE", "SERVICE", "QUANTITY", "UNIT", "AMOUNT")
	fmt.Println()
	for _, r := range rows {
		fmt.Printf(rowFmt, r.resource, r.service, r.qty, r.unit, r.amount)
	}
	fmt.Println(rule)

	fmt.Println("Subtotals by service")
	for _, svc := range services {
		fmt.Println(rightFlush("  "+svc, money(inv.ServiceSubtotal[svc]), width))
	}
	fmt.Println(rule)
	fmt.Println(rightFlush("TOTAL", money(inv.Total), width))
	fmt.Println(rule)
	fmt.Println()
	fmt.Println()
}

// money formats a Money amount for display: "$1,234.50".
func money(m domain.Money) string { return "$" + group(m.String()) }

// group inserts thousands separators into the integer part of a decimal string,
// preserving any fractional part and leading sign.
func group(s string) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	intPart, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, frac = s[:dot], s[dot:]
	}
	n := len(intPart)
	if n <= 3 {
		return sign + intPart + frac
	}
	var b strings.Builder
	head := n % 3
	if head > 0 {
		b.WriteString(intPart[:head])
	}
	for i := head; i < n; i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	return sign + b.String() + frac
}

// rightFlush lays out a label on the left and an amount flush to totalWidth.
func rightFlush(label, amount string, totalWidth int) string {
	pad := totalWidth - len(label) - len(amount)
	if pad < 1 {
		pad = 1
	}
	return label + sp(pad) + amount
}

func sp(n int) string { return strings.Repeat(" ", n) }

func sortedKeys(m map[string]domain.Money) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

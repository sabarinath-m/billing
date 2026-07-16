# Usage-Based Billing Engine

Metered usage → config-driven pricing → invoices. Go standard library only,
in-memory persistence, exact money.

## Run

```bash
go run ./cmd/demo         # seed 2 users, 4 services, print invoices
go test ./...             # full suite
go test -race ./...       # concurrency safety
go vet ./...
```

A `Makefile` wraps these (`make demo`, `make test`, `make race`, ...).

## Layout

| Package         | Responsibility                                              |
|-----------------|------------------------------------------------------------|
| `domain`        | Pure types + `Money` (exact, `math/big.Rat`); error taxonomy |
| `store`         | `UsageStore` interface + concurrency-safe in-memory impl    |
| `pricing`       | `Strategy` interface + registry + one file per billing type |
| `config`        | Typed JSON loader with load-time validation                 |
| `engine`        | `InvoiceGenerator` — depends only on interfaces + data      |
| `internal/obs`  | `slog` logging + `Metrics` seam (no-op default)             |
| `cmd/demo`      | Composition root: wires concrete types into the engine      |

## Adding a billing type (a new file only)

1. Create `pricing/<name>.go` defining: its own params struct, a `Strategy`
   whose `Compile(json.RawMessage) (Pricer, error)` validates those params, a
   `Pricer` that prices a quantity, and `func init() { Register("<name>", ...) }`.
2. Add a service entry to `config/pricing.json` with `"billing_type": "<name>"`.

Because each strategy owns its own parameter type (params are opaque
`json.RawMessage` everywhere else), **no existing file changes** — not
`strategy.go`, not `config`, not the engine. `graduated_capped` was added
exactly this way; see `pricing/graduated_capped.go`.

## Design notes

- **Money never touches float64.** Config numbers are JSON *strings*; a custom
  `UnmarshalJSON` rejects bare floats at decode time. Rounding is HALF_UP, applied
  once per line item; the total is the sum of rounded line items. Quantities use
  `Money.Decimal()` (full precision) for display, never the 2-dp money formatter.
- **Params validated once, then trusted.** A strategy's `Compile` validates its
  params at config-load time and returns a `Pricer`; runtime pricing does no
  re-validation.
- **Order-independent.** Aggregation is by summation, so event arrival order is
  irrelevant (covered by `TestOrderIndependence`).
- **Half-open period `[start, end)`.** An event at exactly `start` bills; at
  exactly `end` does not.
- **Idempotent ingest.** Duplicate `EventID` is a no-op, so at-least-once
  delivery and replays never double-bill.
- **Swappable store.** The engine references only `store.UsageStore` in its
  source and never names `InMemoryStore`; a DB-backed store is injected at the
  composition root. (Per the spec's package layout, the interface and in-memory
  impl share the `store` package; splitting them is the trivial next step if you
  want `go list` to show zero transitive coupling.)

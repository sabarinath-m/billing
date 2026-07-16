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

## Requirements → implementation

Functional requirements, in the order the brief lists them:

| Requirement | Implementation |
|---|---|
| Usage event: user, resource, service, quantity, unit, timestamp | `domain.UsageEvent` (`domain/usage.go`) — all six fields, plus `EventID` for idempotency |
| Flat per-unit pricing | `pricing/flat.go` |
| Tiered pricing | `pricing/tiered.go` — shared `priceTiers` walks bands by cumulative lower bound |
| Fixed subscription + overage | `pricing/subscription.go` — `base_fee + max(0, qty − included) × overage_rate` |
| 4th model, no changes to existing pricing code | `pricing/graduated_capped.go` — new file, self-registers via `init()`, reuses `tiered.go`'s `Tier`/`priceTiers`; zero lines touched in any other pricing file |
| Invoice: per-resource line items, per-service subtotals, total | `engine/generator.go` → `domain.Invoice` |
| Only events in `[start, end)` billed | Half-open filter in `store/memory.go`, boundary enforced in `engine.Generate` |
| Money safe (no binary float) | `domain.Money` (`domain/money.go`) — backed by `math/big.Rat`, exact rational arithmetic, HALF_UP rounding applied once per line item |
| Pricing config external, not hardcoded | `config/pricing.json` + `config/config.go`; billing type strings resolve through the `pricing` registry, never a switch |
| Out-of-order events don't break correctness | Store has no ordering assumption; engine aggregates by summation — order-independent by construction, proven by `TestOrderIndependence` |
| In-memory store behind an interface | `store.UsageStore` (`store/store.go`) + `store.InMemoryStore` (`store/memory.go`) |
| No external billing libraries | `go.mod` has zero third-party dependencies |
| Demo: 2 users, ≥3 services covering all 3 models, 1 invoice | `cmd/demo/main.go` ships 2 users × **4** services/models and prints 2 invoices |

Evaluation criteria the brief calls out explicitly:

- **Extensibility** — `pricing.Register(name, Strategy)` is a map-keyed registry (`pricing/strategy.go`); there is no switch over billing types anywhere in the codebase. `graduated_capped` answers the brief's own probe ("add a graduated-with-cap model live") — it already exists as a single additional file.
- **Modularity** — three layers, each behind an interface: ingestion (`store`), pricing (`pricing`), invoice assembly (`engine`). The engine never imports a concrete store or pricing type.
- **Config-driven design** — rates and tiers live only in `config/pricing.json`; a new service or rate change is a JSON edit, never a code change.
- **Correctness** — period boundaries (`TestHalfOpenBoundaries`, `TestInvalidPeriod`), tier-boundary arithmetic (100/101/1000/1500-unit cases in `pricing/pricing_test.go`), and money exactness (`TestRoundHalfUp`, including the classic `2.675 → 2.68` binary-float trap) are each covered by dedicated tests.
- **Readability** — one file per pricing model, `Strategy` (compile-time validation) kept separate from `Pricer` (runtime pricing), small single-purpose types throughout.

Test suite: 29 test functions across `domain`, `config`, `pricing`, `store`, `engine` — money exactness/rounding, config validation (7 rejection cases), all 4 pricing models at their edge cases, store idempotency/concurrency/boundaries, and engine-level end-to-end/period/conflict/order-independence checks. Verify with `go vet ./... && go test ./...`.

package domain

import "errors"

// Typed error taxonomy shared across layers. Callers match with errors.Is;
// concrete sites wrap these with fmt.Errorf("...: %w", ErrX) and include the
// offending field/value so nothing is silently coerced.
var (
	// ErrUnknownService is returned when an event references a service type that
	// has no configuration entry.
	ErrUnknownService = errors.New("billing: unknown service type")
	// ErrUnknownStrategy is returned when a config references a billing type
	// with no registered pricing strategy.
	ErrUnknownStrategy = errors.New("billing: unknown billing type")
	// ErrInvalidPeriod is returned when an invoice period is not start < end.
	ErrInvalidPeriod = errors.New("billing: period start must precede end")
	// ErrInvalidConfig is returned when pricing configuration fails validation.
	ErrInvalidConfig = errors.New("billing: invalid pricing configuration")
	// ErrInvalidEvent is returned when a usage event fails validation.
	ErrInvalidEvent = errors.New("billing: invalid usage event")
	// ErrInvalidMoney is returned when a money value cannot be parsed or is of a
	// disallowed JSON kind (e.g. a bare float).
	ErrInvalidMoney = errors.New("billing: invalid money value")
)

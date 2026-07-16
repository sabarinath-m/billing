// Package pricing holds the pluggable, config-driven pricing strategies. Each
// strategy lives in its own file, owns its own parameter type, and
// self-registers in an init() function. Adding a billing type is therefore a
// single new file plus a config entry — no existing file (this one included) is
// touched, and there is no switch statement anywhere.
package pricing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"billing/domain"
)

// Strategy compiles a raw, service-specific parameter block into a ready-to-use
// Pricer. Compile validates the params once, at config-load time; the returned
// Pricer is then trusted at runtime. Implementations are stateless.
type Strategy interface {
	Compile(params json.RawMessage) (Pricer, error)
}

// Pricer turns an aggregated quantity into an unrounded charge using parameters
// already validated at compile time. Pricers are immutable and safe for
// concurrent use.
type Pricer interface {
	Price(quantity domain.Money) (domain.Money, error)
}

// registry maps a billing_type name to its Strategy. Populated only by Register
// from strategy init() functions; never mutated after program start.
var registry = map[string]Strategy{}

// Register wires a strategy under a billing-type name. Called from each strategy
// file's init(). A duplicate name is a programming error and panics.
func Register(name string, s Strategy) {
	if name == "" {
		panic("pricing: Register with empty name")
	}
	if _, dup := registry[name]; dup {
		panic(fmt.Sprintf("pricing: duplicate strategy registration for %q", name))
	}
	registry[name] = s
}

// Get resolves a strategy by billing-type name.
func Get(name string) (Strategy, error) {
	s, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", domain.ErrUnknownStrategy, name)
	}
	return s, nil
}

// Registered returns the sorted names of all registered strategies.
func Registered() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// decodeParams strictly unmarshals a strategy's raw parameter block into dst.
// Unknown keys are rejected so config typos fail loudly. An absent params block
// decodes as empty, leaving required-field checks to the strategy.
func decodeParams(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalidConfig, err)
	}
	return nil
}

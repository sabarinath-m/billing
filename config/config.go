// Package config loads and validates the data-driven pricing configuration.
// Rates, tiers and thresholds live entirely in JSON; a rate change or a new
// service is a data edit, never a code change. Each service's params block is
// opaque here (json.RawMessage) — only the owning strategy knows its shape — so
// adding a billing type never touches this package. Invalid configuration fails
// fast at load time and never reaches the engine.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"billing/domain"
	"billing/pricing"
)

// ServiceConfig binds a service to a billing type and its raw parameter block.
// Params is left opaque; the strategy named by BillingType decodes and validates
// it at load time.
type ServiceConfig struct {
	BillingType string          `json:"billing_type"`
	Params      json.RawMessage `json:"params"`
}

// PricingConfig is the top-level, versioned configuration. After a successful
// Parse/Load it also holds a compiled Pricer per service, ready for the engine.
type PricingConfig struct {
	Version  int                      `json:"version"`
	Services map[string]ServiceConfig `json:"services"`

	pricers map[string]pricing.Pricer // resolved at load; not serialized
}

// Pricer returns the compiled pricer for a service type.
func (c *PricingConfig) Pricer(serviceType string) (pricing.Pricer, bool) {
	p, ok := c.pricers[serviceType]
	return p, ok
}

// Load reads, decodes, validates and compiles the pricing config at path.
func Load(path string) (*PricingConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s: %v", domain.ErrInvalidConfig, path, err)
	}
	return Parse(raw)
}

// Parse decodes, validates and compiles config from raw JSON bytes. Split from
// Load so tests can exercise it without the filesystem.
func Parse(raw []byte) (*PricingConfig, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // top-level typos fail loudly

	var cfg PricingConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%w: decoding: %v", domain.ErrInvalidConfig, err)
	}

	if err := cfg.compile(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// compile validates structure and, for each service, resolves its strategy and
// compiles its raw params into a Pricer. Any strategy-level validation error
// surfaces here, at load time.
func (c *PricingConfig) compile() error {
	if c.Version < 1 {
		return fmt.Errorf("%w: version must be >= 1, got %d", domain.ErrInvalidConfig, c.Version)
	}
	if len(c.Services) == 0 {
		return fmt.Errorf("%w: no services configured", domain.ErrInvalidConfig)
	}

	c.pricers = make(map[string]pricing.Pricer, len(c.Services))
	for name, sc := range c.Services {
		if sc.BillingType == "" {
			return fmt.Errorf("%w: service %q has empty billing_type", domain.ErrInvalidConfig, name)
		}
		strat, err := pricing.Get(sc.BillingType)
		if err != nil {
			return fmt.Errorf("%w: service %q: %v", domain.ErrInvalidConfig, name, err)
		}
		pricer, err := strat.Compile(sc.Params)
		if err != nil {
			return fmt.Errorf("service %q: %w", name, err)
		}
		c.pricers[name] = pricer
	}
	return nil
}

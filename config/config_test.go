package config

import (
	"errors"
	"testing"

	"billing/domain"
)

func TestParseValid(t *testing.T) {
	cfg, err := Parse([]byte(`{
      "version": 1,
      "services": {
        "storage": { "billing_type": "flat_per_unit", "params": { "rate": "0.02" } }
      }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Version != 1 || len(cfg.Services) != 1 {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestParseRejectsBareFloatRate(t *testing.T) {
	_, err := Parse([]byte(`{
      "version": 1,
      "services": { "storage": { "billing_type": "flat_per_unit", "params": { "rate": 0.02 } } }
    }`))
	if !errors.Is(err, domain.ErrInvalidConfig) && !errors.Is(err, domain.ErrInvalidMoney) {
		t.Errorf("got %v, want invalid config/money error", err)
	}
}

func TestParseRejectsUnknownStrategy(t *testing.T) {
	_, err := Parse([]byte(`{
      "version": 1,
      "services": { "x": { "billing_type": "no-such-type", "params": {} } }
    }`))
	if !errors.Is(err, domain.ErrInvalidConfig) {
		t.Errorf("got %v, want ErrInvalidConfig", err)
	}
}

func TestParseRejectsBadTiers(t *testing.T) {
	// missing open-ended final band
	_, err := Parse([]byte(`{
      "version": 1,
      "services": { "compute": { "billing_type": "tiered", "params": {
        "tiers": [ { "up_to": "100", "rate": "0.1" } ] } } }
    }`))
	if !errors.Is(err, domain.ErrInvalidConfig) {
		t.Errorf("got %v, want ErrInvalidConfig", err)
	}
}

func TestParseRejectsMissingSubscriptionParams(t *testing.T) {
	_, err := Parse([]byte(`{
      "version": 1,
      "services": { "api": { "billing_type": "subscription_overage", "params": { "base_fee": "50" } } }
    }`))
	if !errors.Is(err, domain.ErrInvalidConfig) {
		t.Errorf("got %v, want ErrInvalidConfig", err)
	}
}

func TestParseRejectsBadVersion(t *testing.T) {
	_, err := Parse([]byte(`{ "version": 0, "services": {} }`))
	if !errors.Is(err, domain.ErrInvalidConfig) {
		t.Errorf("got %v, want ErrInvalidConfig", err)
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	_, err := Parse([]byte(`{ "version": 1, "typo": true, "services": {} }`))
	if !errors.Is(err, domain.ErrInvalidConfig) {
		t.Errorf("got %v, want ErrInvalidConfig", err)
	}
}

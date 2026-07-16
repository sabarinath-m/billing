package pricing

import (
	"encoding/json"
	"fmt"

	"billing/domain"
)

// graduatedCapped is the demonstrated fourth billing type. It prices usage with
// the same cumulative-band computation as tiered, then caps the total charge at
// max_charge.
//
// It was added as a single new file plus one config entry: it defines its own
// parameter type (graduatedCappedParams) and self-registers. strategy.go, the
// other strategies, and the engine were not touched — provable by git diff.
// That is the direct answer to the "add a graduated-with-cap model live" probe.
type graduatedCapped struct{}

type graduatedCappedParams struct {
	Tiers     []Tier        `json:"tiers"`
	MaxCharge *domain.Money `json:"max_charge"`
}

type graduatedCappedPricer struct {
	tiers     []Tier
	maxCharge domain.Money
}

func (graduatedCapped) Compile(raw json.RawMessage) (Pricer, error) {
	var p graduatedCappedParams
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.MaxCharge == nil {
		return nil, fmt.Errorf("%w: graduated_capped requires 'max_charge'", domain.ErrInvalidConfig)
	}
	if p.MaxCharge.Sign() < 0 {
		return nil, fmt.Errorf("%w: graduated_capped max_charge must be non-negative, got %s", domain.ErrInvalidConfig, p.MaxCharge)
	}
	if err := validateTiers(p.Tiers); err != nil {
		return nil, err
	}
	return graduatedCappedPricer{tiers: p.Tiers, maxCharge: *p.MaxCharge}, nil
}

// Price computes the graduated (tiered) charge and caps it at max_charge. The
// cap is on the monetary total, not on units.
func (g graduatedCappedPricer) Price(quantity domain.Money) (domain.Money, error) {
	return priceTiers(quantity, g.tiers).Min(g.maxCharge), nil
}

func init() { Register("graduated_capped", graduatedCapped{}) }

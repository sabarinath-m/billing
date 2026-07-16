package pricing

import (
	"encoding/json"
	"fmt"

	"billing/domain"
)

// subscription prices usage as base_fee + max(0, quantity − included) ×
// overage_rate.
type subscription struct{}

type subscriptionParams struct {
	BaseFee       *domain.Money `json:"base_fee"`
	IncludedUnits *domain.Money `json:"included_units"`
	OverageRate   *domain.Money `json:"overage_rate"`
}

type subscriptionPricer struct {
	baseFee       domain.Money
	includedUnits domain.Money
	overageRate   domain.Money
}

func (subscription) Compile(raw json.RawMessage) (Pricer, error) {
	var p subscriptionParams
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}

	missing := make([]string, 0, 3)
	if p.BaseFee == nil {
		missing = append(missing, "base_fee")
	}
	if p.IncludedUnits == nil {
		missing = append(missing, "included_units")
	}
	if p.OverageRate == nil {
		missing = append(missing, "overage_rate")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: subscription_overage requires %v", domain.ErrInvalidConfig, missing)
	}
	if p.BaseFee.Sign() < 0 {
		return nil, fmt.Errorf("%w: subscription_overage base_fee must be non-negative, got %s", domain.ErrInvalidConfig, p.BaseFee)
	}
	if p.IncludedUnits.Sign() < 0 {
		return nil, fmt.Errorf("%w: subscription_overage included_units must be non-negative, got %s", domain.ErrInvalidConfig, p.IncludedUnits)
	}
	if p.OverageRate.Sign() < 0 {
		return nil, fmt.Errorf("%w: subscription_overage overage_rate must be non-negative, got %s", domain.ErrInvalidConfig, p.OverageRate)
	}

	return subscriptionPricer{
		baseFee:       *p.BaseFee,
		includedUnits: *p.IncludedUnits,
		overageRate:   *p.OverageRate,
	}, nil
}

func (s subscriptionPricer) Price(quantity domain.Money) (domain.Money, error) {
	overage := quantity.Sub(s.includedUnits).Max(domain.Zero())
	return s.baseFee.Add(overage.Mul(s.overageRate)), nil
}

func init() { Register("subscription_overage", subscription{}) }

package pricing

import (
	"encoding/json"
	"fmt"

	"billing/domain"
)

// flat prices usage as quantity × rate.
type flat struct{}

type flatParams struct {
	Rate *domain.Money `json:"rate"`
}

type flatPricer struct {
	rate domain.Money
}

func (flat) Compile(raw json.RawMessage) (Pricer, error) {
	var p flatParams
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.Rate == nil {
		return nil, fmt.Errorf("%w: flat_per_unit requires 'rate'", domain.ErrInvalidConfig)
	}
	if p.Rate.Sign() < 0 {
		return nil, fmt.Errorf("%w: flat_per_unit rate must be non-negative, got %s", domain.ErrInvalidConfig, p.Rate)
	}
	return flatPricer{rate: *p.Rate}, nil
}

func (f flatPricer) Price(quantity domain.Money) (domain.Money, error) {
	return quantity.Mul(f.rate), nil
}

func init() { Register("flat_per_unit", flat{}) }

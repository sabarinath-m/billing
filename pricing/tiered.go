package pricing

import (
	"encoding/json"
	"fmt"

	"billing/domain"
)

// Tier is one cumulative band in a tiered schedule. UpTo is the inclusive
// cumulative upper bound; a nil UpTo marks the final, open-ended (infinite)
// band. Tier is shared by the tiered and graduated_capped strategies.
type Tier struct {
	UpTo *domain.Money `json:"up_to"`
	Rate domain.Money  `json:"rate"`
}

// tiered prices usage across cumulative bands. Each band charges its rate for
// the portion of the quantity that falls within it. A quantity landing exactly
// on a threshold stays in the lower band (bands are half-open at the top).
type tiered struct{}

type tieredParams struct {
	Tiers []Tier `json:"tiers"`
}

type tieredPricer struct {
	tiers []Tier
}

func (tiered) Compile(raw json.RawMessage) (Pricer, error) {
	var p tieredParams
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if err := validateTiers(p.Tiers); err != nil {
		return nil, err
	}
	return tieredPricer{tiers: p.Tiers}, nil
}

func (t tieredPricer) Price(quantity domain.Money) (domain.Money, error) {
	return priceTiers(quantity, t.tiers), nil
}

func init() { Register("tiered", tiered{}) }

// priceTiers computes the cumulative-band charge for quantity. Its tiers are
// assumed already validated by validateTiers at compile time.
func priceTiers(quantity domain.Money, tiers []Tier) domain.Money {
	remaining := quantity
	prev := domain.Zero() // cumulative lower bound of the current band
	total := domain.Zero()

	for _, t := range tiers {
		if remaining.Sign() <= 0 {
			break
		}

		var band domain.Money
		if t.UpTo == nil {
			// Final open-ended band absorbs everything left.
			band = remaining
		} else {
			capacity := t.UpTo.Sub(prev) // width of this band
			band = remaining.Min(capacity)
			prev = *t.UpTo
		}

		total = total.Add(band.Mul(t.Rate))
		remaining = remaining.Sub(band)
	}

	return total
}

// validateTiers enforces: non-empty; strictly ascending finite UpTo bounds;
// exactly one open-ended (nil UpTo) band, and it must be last; non-negative
// rates and bounds.
func validateTiers(tiers []Tier) error {
	if len(tiers) == 0 {
		return fmt.Errorf("%w: tier list is empty", domain.ErrInvalidConfig)
	}

	var prev *domain.Money
	for i, t := range tiers {
		last := i == len(tiers)-1

		if t.Rate.Sign() < 0 {
			return fmt.Errorf("%w: tier %d rate must be non-negative, got %s", domain.ErrInvalidConfig, i, t.Rate)
		}

		if t.UpTo == nil {
			if !last {
				return fmt.Errorf("%w: open-ended tier (up_to null) must be last, found at index %d", domain.ErrInvalidConfig, i)
			}
			continue
		}

		// Require the final band to be open-ended so the schedule is total.
		if last {
			return fmt.Errorf("%w: final tier must be open-ended (up_to null); got %s", domain.ErrInvalidConfig, t.UpTo)
		}

		if t.UpTo.Sign() <= 0 {
			return fmt.Errorf("%w: tier %d up_to must be positive, got %s", domain.ErrInvalidConfig, i, t.UpTo)
		}
		if prev != nil && t.UpTo.Cmp(*prev) <= 0 {
			return fmt.Errorf("%w: tier up_to bounds must be strictly ascending; %s follows %s", domain.ErrInvalidConfig, t.UpTo, prev)
		}
		prev = t.UpTo
	}
	return nil
}

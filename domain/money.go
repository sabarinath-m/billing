package domain

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// Money is an exact monetary/quantity value backed by math/big.Rat.
//
// No float64 ever enters a money path: values are parsed from decimal strings
// and all arithmetic stays rational until an explicit Round at a reporting
// boundary. Money is treated as immutable — every operation returns a fresh
// value and never mutates the receiver's underlying big.Rat.
//
// The zero value (nil r) behaves as exactly 0.
type Money struct {
	r *big.Rat
}

// hundred is reused by Round; big.Rat values are never mutated in place here.
var hundred = big.NewRat(100, 1)

// rat returns the receiver's value as a non-nil *big.Rat, treating the zero
// value as 0. The returned pointer must never be mutated by callers.
func (m Money) rat() *big.Rat {
	if m.r == nil {
		return new(big.Rat)
	}
	return m.r
}

// Zero returns a Money equal to 0.
func Zero() Money { return Money{r: new(big.Rat)} }

// ParseMoney builds a Money from a decimal string such as "123.45", "50" or
// "0.001". It never accepts a float64 — callers hold decimal strings from
// config or ingest. Fractions (e.g. "1/3") are accepted since big.Rat is exact,
// but the common case is plain decimals.
func ParseMoney(s string) (Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Money{}, fmt.Errorf("%w: empty money string", ErrInvalidMoney)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return Money{}, fmt.Errorf("%w: cannot parse %q", ErrInvalidMoney, s)
	}
	return Money{r: r}, nil
}

// MustParseMoney is ParseMoney that panics on error. For tests and trusted
// literals only.
func MustParseMoney(s string) Money {
	m, err := ParseMoney(s)
	if err != nil {
		panic(err)
	}
	return m
}

// Add returns m + o.
func (m Money) Add(o Money) Money {
	return Money{r: new(big.Rat).Add(m.rat(), o.rat())}
}

// Sub returns m - o.
func (m Money) Sub(o Money) Money {
	return Money{r: new(big.Rat).Sub(m.rat(), o.rat())}
}

// Mul returns m * o.
func (m Money) Mul(o Money) Money {
	return Money{r: new(big.Rat).Mul(m.rat(), o.rat())}
}

// Max returns the greater of m and o.
func (m Money) Max(o Money) Money {
	if m.Cmp(o) >= 0 {
		return m
	}
	return o
}

// Min returns the lesser of m and o.
func (m Money) Min(o Money) Money {
	if m.Cmp(o) <= 0 {
		return m
	}
	return o
}

// Cmp compares m and o: -1 if m<o, 0 if equal, +1 if m>o.
func (m Money) Cmp(o Money) int { return m.rat().Cmp(o.rat()) }

// Sign reports the sign of m: -1, 0, or +1.
func (m Money) Sign() int { return m.rat().Sign() }

// IsZero reports whether m == 0.
func (m Money) IsZero() bool { return m.rat().Sign() == 0 }

// Round rounds m to 2 decimal places using HALF_UP (ties away from zero) and
// returns the result. This is applied once, at reporting boundaries.
func (m Money) Round() Money {
	// scaled = m * 100
	scaled := new(big.Rat).Mul(m.rat(), hundred)
	num := scaled.Num()
	den := scaled.Denom()

	// q, rem = num / den (rem carries the sign of num)
	q := new(big.Int)
	rem := new(big.Int)
	q.QuoRem(num, den, rem)

	// Round half away from zero: if |rem|*2 >= den, step q away from zero.
	twiceRem := new(big.Int).Abs(rem)
	twiceRem.Lsh(twiceRem, 1) // *2
	if twiceRem.Cmp(den) >= 0 {
		if num.Sign() >= 0 {
			q.Add(q, big.NewInt(1))
		} else {
			q.Sub(q, big.NewInt(1))
		}
	}

	// result = q / 100
	return Money{r: new(big.Rat).SetFrac(q, big.NewInt(100))}
}

// String renders m as a fixed 2-decimal string, e.g. "123.45". Use this for
// monetary amounts. FloatString rounds ties away from zero, matching Round's
// policy.
func (m Money) String() string { return m.rat().FloatString(2) }

// quantityPrec is the maximum fractional precision rendered by Decimal. Usage
// quantities are sums of decimal-string inputs and therefore terminate well
// within this bound; it is large enough that no realistic quantity is truncated.
const quantityPrec = 12

// Decimal renders m at full precision for display of quantities, where the
// 2-decimal money rounding of String would misreport the value (e.g. a 0.005
// quantity must not print as "0.01"). Trailing zeros are trimmed, so integers
// render without a decimal point.
func (m Money) Decimal() string {
	s := m.rat().FloatString(quantityPrec)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// MarshalJSON emits Money as a decimal string so round-tripped config/invoices
// never pass through a binary float.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

// UnmarshalJSON accepts only a JSON string and rejects bare JSON numbers. This
// is the decode-time guard that keeps float64 out of every money path: a config
// author who writes `"rate": 0.02` instead of `"rate": "0.02"` fails loudly.
func (m *Money) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		return fmt.Errorf("%w: null is not a valid money value", ErrInvalidMoney)
	}
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return fmt.Errorf("%w: money must be a quoted string, got %s (bare JSON numbers are rejected)", ErrInvalidMoney, trimmed)
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidMoney, err)
	}
	parsed, err := ParseMoney(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

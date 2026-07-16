package pricing

import (
	"errors"
	"testing"

	"billing/domain"
)

func m(s string) domain.Money { return domain.MustParseMoney(s) }

// compile resolves a strategy and compiles its raw params, failing the test on
// error. Params are written as the config author would write them: JSON with
// string numbers.
func compile(t *testing.T, billingType, params string) Pricer {
	t.Helper()
	s, err := Get(billingType)
	if err != nil {
		t.Fatalf("Get(%q): %v", billingType, err)
	}
	p, err := s.Compile([]byte(params))
	if err != nil {
		t.Fatalf("Compile(%q): %v", billingType, err)
	}
	return p
}

func priceOK(t *testing.T, p Pricer, qty string) domain.Money {
	t.Helper()
	got, err := p.Price(m(qty))
	if err != nil {
		t.Fatalf("Price(%s): %v", qty, err)
	}
	return got
}

func TestFlat(t *testing.T) {
	p := compile(t, "flat_per_unit", `{"rate":"0.02"}`)
	for _, c := range []struct{ qty, want string }{
		{"0", "0"},
		{"1", "0.02"},
		{"500", "10"},
	} {
		if got := priceOK(t, p, c.qty); got.Cmp(m(c.want)) != 0 {
			t.Errorf("flat(%s) = %s, want %s", c.qty, got, c.want)
		}
	}
}

func TestTiered(t *testing.T) {
	p := compile(t, "tiered", `{"tiers":[
		{"up_to":"100","rate":"0.10"},
		{"up_to":"1000","rate":"0.08"},
		{"up_to":null,"rate":"0.05"}]}`)
	for _, c := range []struct{ name, qty, want string }{
		{"zero", "0", "0"},
		{"within first band", "50", "5"},             // 50*0.10
		{"exactly on first boundary", "100", "10"},   // all in band 1
		{"just over first boundary", "101", "10.08"}, // 100*0.10 + 1*0.08
		{"exactly second boundary", "1000", "82"},    // 10 + 900*0.08
		{"into open band", "1500", "107"},            // 10 + 72 + 500*0.05
	} {
		if got := priceOK(t, p, c.qty); got.Cmp(m(c.want)) != 0 {
			t.Errorf("tiered %s (%s) = %s, want %s", c.name, c.qty, got, c.want)
		}
	}
}

func TestSubscriptionOverage(t *testing.T) {
	p := compile(t, "subscription_overage",
		`{"base_fee":"50","included_units":"1000000","overage_rate":"0.001"}`)
	for _, c := range []struct{ name, qty, want string }{
		{"zero usage", "0", "50"},             // just base
		{"at allowance", "1000000", "50"},     // no overage
		{"above allowance", "1500000", "550"}, // 50 + 500000*0.001
	} {
		if got := priceOK(t, p, c.qty); got.Cmp(m(c.want)) != 0 {
			t.Errorf("subscription %s (%s) = %s, want %s", c.name, c.qty, got, c.want)
		}
	}
}

func TestGraduatedCapped(t *testing.T) {
	p := compile(t, "graduated_capped", `{"max_charge":"500","tiers":[
		{"up_to":"1000","rate":"0.05"},
		{"up_to":null,"rate":"0.03"}]}`)
	for _, c := range []struct{ name, qty, want string }{
		{"cap not hit", "1000", "50"},      // 1000*0.05, below cap
		{"cap hit", "50000", "500"},        // 50 + 49000*0.03 = 1520 -> capped
		{"exactly at cap", "15000", "470"}, // 50 + 14000*0.03 = 470, below cap
	} {
		if got := priceOK(t, p, c.qty); got.Cmp(m(c.want)) != 0 {
			t.Errorf("graduated_capped %s (%s) = %s, want %s", c.name, c.qty, got, c.want)
		}
	}
}

func TestCompileRejectsBadParams(t *testing.T) {
	cases := []struct{ name, billingType, params string }{
		{"flat missing rate", "flat_per_unit", `{}`},
		{"flat bare float", "flat_per_unit", `{"rate":0.02}`},
		{"flat unknown field", "flat_per_unit", `{"rate":"0.02","typo":"x"}`},
		{"tiered empty", "tiered", `{"tiers":[]}`},
		{"tiered no open-ended final", "tiered", `{"tiers":[{"up_to":"100","rate":"0.1"}]}`},
		{"tiered open-ended not last", "tiered", `{"tiers":[{"up_to":null,"rate":"0.1"},{"up_to":"100","rate":"0.2"}]}`},
		{"tiered not ascending", "tiered", `{"tiers":[{"up_to":"100","rate":"0.1"},{"up_to":"50","rate":"0.2"},{"up_to":null,"rate":"0.3"}]}`},
		{"subscription missing params", "subscription_overage", `{"base_fee":"50"}`},
		{"graduated missing cap", "graduated_capped", `{"tiers":[{"up_to":null,"rate":"0.1"}]}`},
	}
	for _, c := range cases {
		s, err := Get(c.billingType)
		if err != nil {
			t.Fatalf("%s: Get: %v", c.name, err)
		}
		if _, err := s.Compile([]byte(c.params)); !errors.Is(err, domain.ErrInvalidConfig) {
			t.Errorf("%s: got %v, want ErrInvalidConfig", c.name, err)
		}
	}
}

func TestGetUnknownStrategy(t *testing.T) {
	if _, err := Get("does-not-exist"); !errors.Is(err, domain.ErrUnknownStrategy) {
		t.Errorf("got %v, want ErrUnknownStrategy", err)
	}
}

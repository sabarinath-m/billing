package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseMoneyRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "  ", "abc", "1.2.3", "$5"} {
		if _, err := ParseMoney(s); err == nil {
			t.Errorf("ParseMoney(%q) = nil error, want error", s)
		}
	}
}

func TestRoundHalfUp(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0.005", "0.01"}, // tie rounds away from zero
		{"0.004", "0.00"},
		{"0.015", "0.02"},
		{"2.675", "2.68"}, // classic binary-float trap; exact here
		{"1.005", "1.01"},
		{"123.454", "123.45"},
		{"123.455", "123.46"},
		{"-0.005", "-0.01"}, // ties away from zero, symmetric
		{"10", "10.00"},
	}
	for _, c := range cases {
		got := MustParseMoney(c.in).Round().String()
		if got != c.want {
			t.Errorf("ParseMoney(%q).Round() = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestArithmeticExact(t *testing.T) {
	// 0.1 + 0.2 must equal exactly 0.3 (fails with binary float).
	sum := MustParseMoney("0.1").Add(MustParseMoney("0.2"))
	if sum.Cmp(MustParseMoney("0.3")) != 0 {
		t.Errorf("0.1 + 0.2 = %s, want 0.3", sum)
	}
}

func TestSumAssociativity(t *testing.T) {
	a, b, c := MustParseMoney("0.1"), MustParseMoney("0.2"), MustParseMoney("0.3")
	left := a.Add(b).Add(c)
	right := a.Add(b.Add(c))
	if left.Cmp(right) != 0 {
		t.Errorf("(a+b)+c = %s, a+(b+c) = %s", left, right)
	}
}

func TestMaxMinSign(t *testing.T) {
	a, b := MustParseMoney("3"), MustParseMoney("5")
	if a.Max(b).Cmp(b) != 0 {
		t.Error("Max wrong")
	}
	if a.Min(b).Cmp(a) != 0 {
		t.Error("Min wrong")
	}
	if !Zero().IsZero() {
		t.Error("Zero should be zero")
	}
	if MustParseMoney("-1").Sign() != -1 {
		t.Error("Sign wrong")
	}
}

func TestZeroValueBehavesAsZero(t *testing.T) {
	var z Money // nil r
	if !z.IsZero() {
		t.Error("zero-value Money should be zero")
	}
	if got := z.Add(MustParseMoney("5")).String(); got != "5.00" {
		t.Errorf("zero + 5 = %q, want 5.00", got)
	}
}

func TestDecimalDoesNotRoundQuantities(t *testing.T) {
	// The bug this guards: quantity displayed via money's 2-dp String() would
	// misreport a fractional quantity as "0.01".
	cases := []struct{ in, want string }{
		{"0.005", "0.005"},
		{"1500000", "1500000"},
		{"300", "300"},
		{"0.125", "0.125"},
		{"10.50", "10.5"},
		{"0", "0"},
	}
	for _, c := range cases {
		if got := MustParseMoney(c.in).Decimal(); got != c.want {
			t.Errorf("Decimal(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// And String still rounds money to 2 dp, unchanged.
	if got := MustParseMoney("0.005").String(); got != "0.01" {
		t.Errorf("String(0.005) = %q, want 0.01", got)
	}
}

func TestJSONRejectsBareFloat(t *testing.T) {
	var m Money
	err := json.Unmarshal([]byte(`0.02`), &m)
	if !errors.Is(err, ErrInvalidMoney) {
		t.Errorf("unmarshal bare float: got %v, want ErrInvalidMoney", err)
	}
}

func TestJSONAcceptsString(t *testing.T) {
	var m Money
	if err := json.Unmarshal([]byte(`"0.02"`), &m); err != nil {
		t.Fatalf("unmarshal string: %v", err)
	}
	if m.Cmp(MustParseMoney("0.02")) != 0 {
		t.Errorf("got %s, want 0.02", m)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	m := MustParseMoney("123.45")
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `"123.45"` {
		t.Errorf("marshal = %s, want quoted string", b)
	}
}

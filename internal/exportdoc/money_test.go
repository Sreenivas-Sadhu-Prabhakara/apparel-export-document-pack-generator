package exportdoc

import (
	"errors"
	"testing"
)

func TestParseDecimal(t *testing.T) {
	cases := []struct {
		in     string
		places int
		want   int64
		bad    bool
	}{
		{"3.85", 2, 385, false},
		{"3.8", 2, 380, false},
		{"3", 2, 300, false},
		{".5", 2, 50, false},
		{"1,234.56", 2, 123456, false},
		{" 84.5 ", 4, 845000, false},
		{"-2.25", 2, -225, false},
		{"10.8", 3, 10800, false},
		{"0.1", 0, 0, true},   // JPY has no minor unit
		{"1.234", 2, 0, true}, // refuses to round away a typed digit
		{"12a", 2, 0, true},
		{".", 2, 0, true},
		{"99999999999999999999", 2, 0, true},
	}
	for _, c := range cases {
		got, err := ParseDecimal(c.in, c.places)
		if c.bad {
			if err == nil {
				t.Errorf("ParseDecimal(%q,%d) = %d, want error", c.in, c.places, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("ParseDecimal(%q,%d) = %d, %v; want %d", c.in, c.places, got, err, c.want)
		}
	}
	if _, err := ParseDecimal("  ", 2); !errors.Is(err, ErrEmpty) {
		t.Errorf("blank should be ErrEmpty, got %v", err)
	}
}

func TestFormatDecimal(t *testing.T) {
	cases := []struct {
		n      int64
		places int
		indian bool
		want   string
	}{
		{906000, 2, false, "9,060.00"},
		{76557000, 2, true, "7,65,570.00"},
		{76557000, 2, false, "765,570.00"},
		{1234567890, 2, true, "1,23,45,678.90"},
		{5, 2, false, "0.05"},
		{-150, 2, false, "-1.50"},
		{999, 0, false, "999"},
		{1000, 0, false, "1,000"},
		{10800, 3, false, "10.800"},
	}
	for _, c := range cases {
		if got := FormatDecimal(c.n, c.places, c.indian); got != c.want {
			t.Errorf("FormatDecimal(%d,%d,%v) = %q, want %q", c.n, c.places, c.indian, got, c.want)
		}
	}
}

func TestToPaise(t *testing.T) {
	// USD 9,060.00 at ₹84.50 = ₹7,65,570.00
	if got := ToPaise(906000, 2, 845000); got != 76557000 {
		t.Errorf("got %d", got)
	}
	// USD 0.01 at ₹83.3333 = 83.3333 paise → 83
	if got := ToPaise(1, 2, 833333); got != 83 {
		t.Errorf("got %d", got)
	}
	// half rounds up: USD 0.01 at ₹83.5 = 83.5 paise → 84
	if got := ToPaise(1, 2, 835000); got != 84 {
		t.Errorf("got %d", got)
	}
	// JPY has no minor unit: ¥1,000 at ₹0.5612 = ₹561.20
	if got := ToPaise(1000, 0, 5612); got != 56120 {
		t.Errorf("got %d", got)
	}
	// a large invoice does not overflow
	if got := ToPaise(9_000_000_000_00, 2, 99_9999); got != 89_999_910_000_000 {
		t.Errorf("got %d", got)
	}
}

func TestPercentOf(t *testing.T) {
	if got := PercentOf(76557000, 500); got != 3827850 {
		t.Errorf("5%% of ₹7,65,570 = %d", got)
	}
	if got := PercentOf(101, 1250); got != 13 { // 12.625 → 13
		t.Errorf("got %d", got)
	}
}

func TestLookupCurrency(t *testing.T) {
	if c, ok := LookupCurrency(" usd "); !ok || c.Exp != 2 {
		t.Errorf("usd: %+v %v", c, ok)
	}
	if c, ok := LookupCurrency("JPY"); !ok || c.Exp != 0 {
		t.Errorf("jpy: %+v %v", c, ok)
	}
	if _, ok := LookupCurrency("XYZ"); ok {
		t.Error("XYZ should be unknown")
	}
	list := Currencies()
	for i := 1; i < len(list); i++ {
		if list[i-1].Code >= list[i].Code {
			t.Fatal("currencies not sorted")
		}
	}
}

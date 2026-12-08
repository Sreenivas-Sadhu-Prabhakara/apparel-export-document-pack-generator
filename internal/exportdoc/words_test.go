package exportdoc

import "testing"

func TestNumberWords(t *testing.T) {
	cases := []struct {
		n      int64
		indian bool
		want   string
	}{
		{0, false, "Zero"},
		{7, false, "Seven"},
		{15, false, "Fifteen"},
		{40, false, "Forty"},
		{99, false, "Ninety-Nine"},
		{100, false, "One Hundred"},
		{9060, false, "Nine Thousand Sixty"},
		{1_000_001, false, "One Million One"},
		{2_500_000_000, false, "Two Billion Five Hundred Million"},
		{765570, true, "Seven Lakh Sixty-Five Thousand Five Hundred Seventy"},
		{12_34_56_789, true, "Twelve Crore Thirty-Four Lakh Fifty-Six Thousand Seven Hundred Eighty-Nine"},
		{1500_00_00_000, true, "One Thousand Five Hundred Crore"},
	}
	for _, c := range cases {
		if got := NumberWords(c.n, c.indian); got != c.want {
			t.Errorf("NumberWords(%d,%v) = %q, want %q", c.n, c.indian, got, c.want)
		}
	}
}

func TestAmountWords(t *testing.T) {
	usd, _ := LookupCurrency("USD")
	inr, _ := LookupCurrency("INR")
	jpy, _ := LookupCurrency("JPY")
	cases := []struct {
		minor int64
		c     Currency
		want  string
	}{
		{906000, usd, "US Dollars Nine Thousand Sixty Only"},
		{906050, usd, "US Dollars Nine Thousand Sixty and Cents Fifty Only"},
		{5, usd, "US Dollars Zero and Cents Five Only"},
		{76557025, inr, "Rupees Seven Lakh Sixty-Five Thousand Five Hundred Seventy and Paise Twenty-Five Only"},
		{1200, jpy, "Japanese Yen One Thousand Two Hundred Only"},
	}
	for _, c := range cases {
		if got := AmountWords(c.minor, c.c); got != c.want {
			t.Errorf("AmountWords(%d,%s) = %q, want %q", c.minor, c.c.Code, got, c.want)
		}
	}
}

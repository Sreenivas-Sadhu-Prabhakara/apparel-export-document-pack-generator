package exportdoc

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Currency is an invoicing currency: its ISO 4217 code, how many decimal
// places its minor unit has, and the words used when an amount is written out.
type Currency struct {
	Code  string `json:"code"`
	Exp   int    `json:"exp"`
	Major string `json:"major"`
	Minor string `json:"minor"`
}

// currencies is the short list an Indian garment unit actually invoices in.
// Anything else is refused rather than guessed: a wrong exponent would move
// every amount on the invoice by a factor of a hundred.
var currencies = map[string]Currency{
	"USD": {"USD", 2, "US Dollars", "Cents"},
	"EUR": {"EUR", 2, "Euros", "Cents"},
	"GBP": {"GBP", 2, "Pounds Sterling", "Pence"},
	"AUD": {"AUD", 2, "Australian Dollars", "Cents"},
	"CAD": {"CAD", 2, "Canadian Dollars", "Cents"},
	"SGD": {"SGD", 2, "Singapore Dollars", "Cents"},
	"AED": {"AED", 2, "UAE Dirhams", "Fils"},
	"SAR": {"SAR", 2, "Saudi Riyals", "Halalas"},
	"JPY": {"JPY", 0, "Japanese Yen", ""},
	"INR": {"INR", 2, "Rupees", "Paise"},
}

// LookupCurrency finds a currency by its code, case-insensitively.
func LookupCurrency(code string) (Currency, bool) {
	c, ok := currencies[strings.ToUpper(strings.TrimSpace(code))]
	return c, ok
}

// Currencies lists the supported currencies in code order.
func Currencies() []Currency {
	out := make([]Currency, 0, len(currencies))
	for _, c := range currencies {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// ErrEmpty marks a decimal field the user left blank.
var ErrEmpty = errors.New("empty")

// ParseDecimal reads a plain decimal like "1,234.5" into an integer scaled by
// 10^places, exactly. It refuses more decimal places than the field holds
// instead of rounding them away, and never touches a binary float.
func ParseDecimal(s string, places int) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, ErrEmpty
	}
	neg := false
	if s[0] == '-' {
		neg, s = true, s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not a number", s)
	}
	if len(frac) > places {
		return 0, fmt.Errorf("%q has more than %d decimal places", s, places)
	}
	digits := whole + frac + strings.Repeat("0", places-len(frac))
	if len(digits) > 17 {
		return 0, fmt.Errorf("%q is too large", s)
	}
	var n int64
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a number", s)
		}
		n = n*10 + int64(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

// FormatDecimal writes an integer scaled by 10^places with thousands
// separators: international grouping (1,234,567.89) or Indian grouping
// (12,34,567.89) for rupee figures.
func FormatDecimal(n int64, places int, indian bool) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits := fmt.Sprintf("%0*d", places+1, n)
	whole, frac := digits[:len(digits)-places], digits[len(digits)-places:]
	out := group(whole, indian)
	if places > 0 {
		out += "." + frac
	}
	return sign + out
}

func group(whole string, indian bool) string {
	if len(whole) <= 3 {
		return whole
	}
	head, tail := whole[:len(whole)-3], whole[len(whole)-3:]
	step := 3
	if indian {
		step = 2
	}
	var parts []string
	for len(head) > step {
		parts = append([]string{head[len(head)-step:]}, parts...)
		head = head[:len(head)-step]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(append(parts, tail), ",")
}

// pow10 is 10^n for the small n used here.
func pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}

// mulDivRound returns a*b/d rounded half away from zero, computed in big
// integers so a large invoice at a high rate cannot overflow.
func mulDivRound(a, b, d int64) int64 {
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	den := big.NewInt(d)
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(new(big.Int).Abs(r), big.NewInt(2)).Cmp(new(big.Int).Abs(den)) >= 0 {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

// RatePlaces is how many decimals an exchange rate is held to.
const RatePlaces = 4

// ToPaise converts an amount in a currency's minor units to rupee paise at an
// exchange rate held in ten-thousandths of a rupee per unit of the currency.
func ToPaise(minor int64, exp int, rate int64) int64 {
	return mulDivRound(minor, rate*100, pow10(exp)*pow10(RatePlaces))
}

// PercentOf returns amount × rate, where rate is a percentage held in
// hundredths (500 = 5.00 %), rounded half up to the unit.
func PercentOf(amount, rateHundredths int64) int64 {
	return mulDivRound(amount, rateHundredths, 10000)
}

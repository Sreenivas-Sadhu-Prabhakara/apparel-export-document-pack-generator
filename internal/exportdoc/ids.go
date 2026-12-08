package exportdoc

import (
	"fmt"
	"strings"
)

const base36 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// GSTINCheckChar computes the fifteenth character of a GSTIN from its first
// fourteen: each character's base-36 value is weighted 1, 2, 1, 2 …, each
// product is folded to quotient + remainder by 36, and the check character
// brings the sum to a multiple of 36.
func GSTINCheckChar(first14 string) (byte, error) {
	if len(first14) != 14 {
		return 0, fmt.Errorf("need 14 characters, got %d", len(first14))
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(base36, first14[i])
		if v < 0 {
			return 0, fmt.Errorf("%q is not a GSTIN character", first14[i])
		}
		p := v * (1 + i%2)
		sum += p/36 + p%36
	}
	return base36[(36-sum%36)%36], nil
}

// isPAN reports whether s has the shape of a PAN: five letters, four digits,
// one letter.
func isPAN(s string) bool {
	if len(s) != 10 {
		return false
	}
	for i := 0; i < 10; i++ {
		c := s[i]
		letter := c >= 'A' && c <= 'Z'
		digit := c >= '0' && c <= '9'
		if (i < 5 || i == 9) && !letter || (i >= 5 && i < 9) && !digit {
			return false
		}
	}
	return true
}

// CheckGSTIN validates a GSTIN's shape and check character. It cannot say
// whether the registration is active; only the GST portal knows that.
func CheckGSTIN(g string) error {
	g = strings.ToUpper(strings.TrimSpace(g))
	if len(g) != 15 {
		return fmt.Errorf("a GSTIN has 15 characters; this has %d", len(g))
	}
	if g[0] < '0' || g[0] > '9' || g[1] < '0' || g[1] > '9' {
		return fmt.Errorf("a GSTIN starts with a two-digit state code")
	}
	if !isPAN(g[2:12]) {
		return fmt.Errorf("characters 3 to 12 of a GSTIN are the holder's PAN, and %q is not shaped like one", g[2:12])
	}
	want, err := GSTINCheckChar(g[:14])
	if err != nil {
		return err
	}
	if g[14] != want {
		return fmt.Errorf("the check character does not match — a character has probably been mistyped")
	}
	return nil
}

// CheckIEC validates an Importer-Exporter Code's shape: ten capital letters
// or digits. DGFT now issues the IEC as the firm's PAN, so a PAN-shaped code
// is the expected case, but older all-digit codes are still accepted.
func CheckIEC(iec string) error {
	iec = strings.ToUpper(strings.TrimSpace(iec))
	if len(iec) != 10 {
		return fmt.Errorf("an IEC has 10 characters; this has %d", len(iec))
	}
	for i := 0; i < len(iec); i++ {
		if strings.IndexByte(base36, iec[i]) < 0 {
			return fmt.Errorf("an IEC is letters and digits only")
		}
	}
	return nil
}

// HSChapter returns the two-digit chapter of a tariff code.
func HSChapter(code string) string {
	if len(code) < 2 {
		return ""
	}
	return code[:2]
}

// CheckHS validates a tariff code: India's ITC(HS) classification runs to
// eight digits, the first six of which are the international HS subheading.
func CheckHS(code string) error {
	if code == "" {
		return fmt.Errorf("no HS code")
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return fmt.Errorf("%q: an HS code is digits only (no dots or spaces)", code)
		}
	}
	if len(code) != 8 {
		return fmt.Errorf("%q has %d digits; an Indian ITC(HS) code has 8", code, len(code))
	}
	return nil
}

// headings is a short, deliberately incomplete list of four-digit HS
// headings a garment or made-up unit meets most often, used only to show
// what a code means beside it. It is not a classification tool.
var headings = map[string]string{
	"6104": "Women's or girls' suits, ensembles, jackets, dresses, skirts, trousers — knitted or crocheted",
	"6105": "Men's or boys' shirts — knitted or crocheted",
	"6106": "Women's or girls' blouses, shirts — knitted or crocheted",
	"6109": "T-shirts, singlets and other vests — knitted or crocheted",
	"6110": "Jerseys, pullovers, cardigans, waistcoats — knitted or crocheted",
	"6111": "Babies' garments and clothing accessories — knitted or crocheted",
	"6203": "Men's or boys' suits, ensembles, jackets, trousers, shorts — not knitted",
	"6204": "Women's or girls' suits, ensembles, jackets, dresses, skirts, trousers — not knitted",
	"6205": "Men's or boys' shirts — not knitted",
	"6206": "Women's or girls' blouses, shirts — not knitted",
	"6209": "Babies' garments and clothing accessories — not knitted",
	"6214": "Shawls, scarves, mufflers, veils and the like — not knitted",
	"6302": "Bed linen, table linen, toilet linen and kitchen linen",
	"6304": "Other furnishing articles",
}

// HeadingHint describes a code's four-digit heading if it is one of the
// common garment headings; otherwise it returns "".
func HeadingHint(code string) string {
	if len(code) < 4 {
		return ""
	}
	return headings[code[:4]]
}

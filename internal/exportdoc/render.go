package exportdoc

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"slices"
	"strings"
)

//go:embed templates/doc.html
var templateFS embed.FS

// Endorsements an export invoice carries under the proviso to rule 46 of the
// CGST Rules, 2017, depending on whether IGST is paid.
const (
	EndorseLUT  = "SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX"
	EndorseIGST = "SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED TAX"
)

// Titles of the three documents.
var titles = map[string]string{
	docProforma: "Proforma Invoice",
	docInvoice:  "Commercial Invoice",
	docPacking:  "Packing List",
}

var docTemplate = template.Must(template.New("doc.html").Funcs(template.FuncMap{
	"inr": func(paise int64) string { return FormatDecimal(paise, 2, true) },
	"kg":  func(g int64) string { return FormatDecimal(g, WeightPlaces, false) },
	"cbm": func(cm3 int64) string { return FormatDecimal(mulDivRound(cm3, 1, 1000), 3, false) },
	"pct": func(h int64) string {
		return strings.TrimSuffix(strings.TrimSuffix(FormatDecimal(h, 2, false), "0"), ".0")
	},
	"lines": func(s string) []string { return strings.Split(strings.TrimSpace(s), "\n") },
	"sizes": func(sz []SizeQty) string {
		parts := make([]string, 0, len(sz))
		for _, s := range sz {
			parts = append(parts, fmt.Sprintf("%s:%d", s.Size, s.Qty))
		}
		return strings.Join(parts, " ")
	},
	"add": func(a, b int) int { return a + b },
}).ParseFS(templateFS, "templates/doc.html"))

type view struct {
	Pack
	Doc       string
	Title     string
	Problems  []Issue
	ErrCount  int
	Endorse   string
	Consignee Party
	FY        string
}

// Money formats an amount in the pack's invoice currency.
func (v view) Money(minor int64) string {
	return FormatDecimal(minor, v.Currency.Exp, v.Currency.Code == "INR")
}

// ShowFreight and ShowInsurance say whether the Incoterm puts each charge
// into the invoice total.
func (v view) ShowFreight() bool   { return IncludesFreight(v.Shipment.Incoterm) }
func (v view) ShowInsurance() bool { return IncludesInsurance(v.Shipment.Incoterm) }

// Render writes one document of the pack as a standalone printable HTML page.
// A document with errors still renders, marked as a draft and listing what is
// wrong, so the user can see it — but cannot mistake it for a finished one.
func Render(w io.Writer, p Pack, doc string) error {
	if !slices.Contains(Documents(), doc) {
		return fmt.Errorf("%q is not a document in the pack", doc)
	}
	v := view{Pack: p, Doc: doc, Title: titles[doc], Problems: p.IssuesFor(doc), ErrCount: p.Errors(doc), Consignee: p.Shipment.Consignee}
	if strings.TrimSpace(v.Consignee.Name) == "" {
		v.Consignee = p.Shipment.Buyer
	}
	v.Endorse = EndorseLUT
	if p.Shipment.GSTMode == GSTPaidIGST {
		v.Endorse = EndorseIGST
	}
	if d, err := parseDate(p.Shipment.InvoiceDate); err == nil && !d.IsZero() {
		v.FY = FinancialYear(d)
	}
	return docTemplate.Execute(w, v)
}

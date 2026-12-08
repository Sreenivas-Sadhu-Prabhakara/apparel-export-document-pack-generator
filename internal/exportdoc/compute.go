package exportdoc

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Line is one invoiced style with its amounts worked out.
type Line struct {
	Style
	UnitMinor   int64  `json:"unitMinor"`
	AmountMinor int64  `json:"amountMinor"`
	Pieces      int64  `json:"pieces"` // quantity in pieces (a dozen is 12)
	PackedPcs   int64  `json:"packedPcs"`
	AmountPaise int64  `json:"amountPaise"`
	IGSTHundr   int64  `json:"igstRateHundredths"`
	IGSTPaise   int64  `json:"igstPaise"`
	Heading     string `json:"heading"`
}

// CartonLine is one run of cartons with its counts and weights worked out.
type CartonLine struct {
	Carton
	Count        int64  `json:"count"`
	PcsPerCarton int64  `json:"pcsPerCarton"`
	TotalPcs     int64  `json:"totalPcs"`
	NetGrams     int64  `json:"netGrams"`   // per carton
	GrossGrams   int64  `json:"grossGrams"` // per carton
	TotalNet     int64  `json:"totalNetGrams"`
	TotalGross   int64  `json:"totalGrossGrams"`
	VolumeCm3    int64  `json:"volumeCm3"` // all cartons in the run
	Numbers      string `json:"numbers"`
}

// SizeBreakdown is how many pieces of each size were packed for one style.
type SizeBreakdown struct {
	StyleNo string    `json:"styleNo"`
	Sizes   []SizeQty `json:"sizes"`
	Total   int64     `json:"total"`
}

// Totals are the figures that must agree across all three documents.
type Totals struct {
	GoodsMinor     int64 `json:"goodsMinor"`
	FreightMinor   int64 `json:"freightMinor"`
	InsuranceMinor int64 `json:"insuranceMinor"`
	InvoiceMinor   int64 `json:"invoiceMinor"`
	FOBMinor       int64 `json:"fobMinor"`
	Rate           int64 `json:"rateTenThousandths"`
	HasRate        bool  `json:"hasRate"`
	InvoicePaise   int64 `json:"invoicePaise"`
	FOBPaise       int64 `json:"fobPaise"`
	IGSTPaise      int64 `json:"igstPaise"`
	Pieces         int64 `json:"pieces"`
	PackedPcs      int64 `json:"packedPcs"`
	Cartons        int64 `json:"cartons"`
	NetGrams       int64 `json:"netGrams"`
	GrossGrams     int64 `json:"grossGrams"`
	VolumeCm3      int64 `json:"volumeCm3"`
}

// Pack is a shipment with everything derived from it: the single source the
// proforma, the commercial invoice and the packing list are all printed from.
type Pack struct {
	Exporter Exporter        `json:"exporter"`
	Shipment Shipment        `json:"shipment"`
	Currency Currency        `json:"currency"`
	Lines    []Line          `json:"lines"`
	Cartons  []CartonLine    `json:"cartons"`
	Sizes    []SizeBreakdown `json:"sizes"`
	Totals   Totals          `json:"totals"`
	Words    string          `json:"words"`
	INRWords string          `json:"inrWords"`
	Issues   []Issue         `json:"issues"`
}

// piecesPer is how many pieces one invoiced unit is.
func piecesPer(unit string) int64 {
	if unit == "DOZ" {
		return 12
	}
	return 1
}

// Build derives the pack for a shipment. It never fails: anything that
// cannot be computed is left at nought and reported as an issue, so a
// half-entered shipment still shows how far it has got.
func Build(exp Exporter, s Shipment) Pack {
	s.Normalise()
	cur, ok := LookupCurrency(s.Currency)
	if !ok {
		cur = currencies["USD"]
	}
	p := Pack{Exporter: exp, Shipment: s, Currency: cur, Lines: []Line{}, Cartons: []CartonLine{}, Sizes: []SizeBreakdown{}}
	is := &issues{}
	t := &p.Totals

	rate, err := ParseDecimal(s.ExchangeRate, RatePlaces)
	switch {
	case errors.Is(err, ErrEmpty):
		is.warn("shipment.exchangeRate", "No exchange rate: rupee values (FOB in INR) are left blank. Use the rate notified by CBIC for the date — check current rules.", docInvoice)
	case err != nil:
		is.err("shipment.exchangeRate", "Exchange rate: "+err.Error(), docInvoice)
	case rate <= 0 || rate > 100_000*pow10(RatePlaces):
		is.err("shipment.exchangeRate", "Exchange rate must be above nought and at most ₹1,00,000 per unit.", docInvoice)
	default:
		t.Rate, t.HasRate = rate, true
	}

	// Packed pieces per style, from the cartons, so the invoice can show them
	// against what was invoiced.
	packed := map[string]int64{}
	sizeMap := map[string]map[string]int64{}
	sizeOrder := map[string][]string{}

	for i, c := range s.Cartons {
		where := fmt.Sprintf("cartons[%d]", i)
		cl := CartonLine{Carton: c}
		if c.From > 0 && c.To >= c.From {
			cl.Count = c.To - c.From + 1
		}
		if c.From == c.To {
			cl.Numbers = fmt.Sprint(c.From)
		} else {
			cl.Numbers = fmt.Sprintf("%d–%d", c.From, c.To)
		}
		for _, sz := range c.Sizes {
			cl.PcsPerCarton += sz.Qty
			key := strings.TrimSpace(sz.Size)
			if sizeMap[c.StyleNo] == nil {
				sizeMap[c.StyleNo] = map[string]int64{}
			}
			if _, seen := sizeMap[c.StyleNo][key]; !seen {
				sizeOrder[c.StyleNo] = append(sizeOrder[c.StyleNo], key)
			}
			sizeMap[c.StyleNo][key] += sz.Qty * cl.Count
		}
		cl.TotalPcs = cl.PcsPerCarton * cl.Count
		cl.NetGrams = parseWeight(c.NetKg, where+".netKg", "Net weight", is)
		cl.GrossGrams = parseWeight(c.GrossKg, where+".grossKg", "Gross weight", is)
		cl.TotalNet = cl.NetGrams * cl.Count
		cl.TotalGross = cl.GrossGrams * cl.Count
		cl.VolumeCm3 = c.LengthCm * c.WidthCm * c.HeightCm * cl.Count
		packed[c.StyleNo] += cl.TotalPcs

		t.Cartons += cl.Count
		t.PackedPcs += cl.TotalPcs
		t.NetGrams += cl.TotalNet
		t.GrossGrams += cl.TotalGross
		t.VolumeCm3 += cl.VolumeCm3
		p.Cartons = append(p.Cartons, cl)
	}

	for i, st := range s.Styles {
		where := fmt.Sprintf("styles[%d]", i)
		ln := Line{Style: st, Heading: HeadingHint(st.HSCode), PackedPcs: packed[st.StyleNo]}
		ln.Pieces = st.Quantity * piecesPer(st.Unit)
		unit, err := ParseDecimal(st.UnitPrice, cur.Exp)
		switch {
		case errors.Is(err, ErrEmpty):
			is.err(where+".unitPrice", fmt.Sprintf("Style %s has no unit price.", name(st.StyleNo, i)), docProforma, docInvoice)
		case err != nil:
			is.err(where+".unitPrice", fmt.Sprintf("Style %s unit price: %v (%s has %d decimal places).", name(st.StyleNo, i), err, cur.Code, cur.Exp), docProforma, docInvoice)
		case unit <= 0:
			is.err(where+".unitPrice", fmt.Sprintf("Style %s unit price must be above nought.", name(st.StyleNo, i)), docProforma, docInvoice)
		default:
			ln.UnitMinor = unit
		}
		ln.AmountMinor = ln.UnitMinor * st.Quantity
		if t.HasRate {
			ln.AmountPaise = ToPaise(ln.AmountMinor, cur.Exp, t.Rate)
		}
		if s.GSTMode == GSTPaidIGST {
			r, err := ParseDecimal(st.IGSTRate, 2)
			switch {
			case errors.Is(err, ErrEmpty):
				is.err(where+".igstRate", fmt.Sprintf("Style %s: exporting on payment of IGST, but no IGST rate is entered. Enter the rate for this HS code — check current rules.", name(st.StyleNo, i)), docInvoice)
			case err != nil || r < 0 || r > 10000:
				is.err(where+".igstRate", fmt.Sprintf("Style %s: IGST rate %q is not a percentage between 0 and 100.", name(st.StyleNo, i), st.IGSTRate), docInvoice)
			default:
				ln.IGSTHundr = r
				ln.IGSTPaise = PercentOf(ln.AmountPaise, r)
			}
		}
		t.GoodsMinor += ln.AmountMinor
		t.Pieces += ln.Pieces
		t.IGSTPaise += ln.IGSTPaise
		p.Lines = append(p.Lines, ln)
	}

	t.FreightMinor = parseCharge(s.Freight, "shipment.freight", "Freight", cur, is)
	t.InsuranceMinor = parseCharge(s.Insurance, "shipment.insurance", "Insurance", cur, is)
	t.InvoiceMinor = t.GoodsMinor
	if IncludesFreight(s.Incoterm) {
		t.InvoiceMinor += t.FreightMinor
	}
	if IncludesInsurance(s.Incoterm) {
		t.InvoiceMinor += t.InsuranceMinor
	}
	t.FOBMinor = t.GoodsMinor
	if t.HasRate {
		t.InvoicePaise = ToPaise(t.InvoiceMinor, cur.Exp, t.Rate)
		t.FOBPaise = ToPaise(t.FOBMinor, cur.Exp, t.Rate)
	}

	p.Words = AmountWords(t.InvoiceMinor, cur)
	if t.HasRate {
		p.INRWords = AmountWords(t.InvoicePaise, currencies["INR"])
	}

	styles := make([]string, 0, len(sizeMap))
	for k := range sizeMap {
		styles = append(styles, k)
	}
	sort.Strings(styles)
	for _, k := range styles {
		sb := SizeBreakdown{StyleNo: k}
		for _, size := range sizeOrder[k] {
			sb.Sizes = append(sb.Sizes, SizeQty{Size: size, Qty: sizeMap[k][size]})
			sb.Total += sizeMap[k][size]
		}
		p.Sizes = append(p.Sizes, sb)
	}

	check(exp, s, &p, is)
	p.Issues = is.list
	return p
}

func name(styleNo string, i int) string {
	if styleNo == "" {
		return fmt.Sprintf("line %d", i+1)
	}
	return styleNo
}

func parseWeight(v, where, label string, is *issues) int64 {
	g, err := ParseDecimal(v, WeightPlaces)
	switch {
	case errors.Is(err, ErrEmpty):
		is.warn(where, label+" per carton is blank.", docPacking)
		return 0
	case err != nil:
		is.err(where, label+": "+err.Error(), docPacking)
		return 0
	case g < 0:
		is.err(where, label+" cannot be negative.", docPacking)
		return 0
	}
	return g
}

func parseCharge(v, where, label string, cur Currency, is *issues) int64 {
	m, err := ParseDecimal(v, cur.Exp)
	switch {
	case errors.Is(err, ErrEmpty):
		return 0
	case err != nil:
		is.err(where, label+": "+err.Error(), docProforma, docInvoice)
		return 0
	case m < 0:
		is.err(where, label+" cannot be negative.", docProforma, docInvoice)
		return 0
	}
	return m
}

// Document identifiers, used to say which printed document an issue spoils.
const (
	docProforma = "proforma"
	docInvoice  = "invoice"
	docPacking  = "packing"
)

// Documents lists the documents in the pack.
func Documents() []string { return []string{docProforma, docInvoice, docPacking} }

// Issue is one problem found in a shipment. Errors make a document wrong;
// warnings make it incomplete or worth a second look.
type Issue struct {
	Level   string   `json:"level"` // error or warn
	Where   string   `json:"where"`
	Message string   `json:"message"`
	Docs    []string `json:"docs"`
}

type issues struct{ list []Issue }

func (is *issues) add(level, where, msg string, docs []string) {
	if len(docs) == 0 {
		docs = Documents()
	}
	is.list = append(is.list, Issue{Level: level, Where: where, Message: msg, Docs: docs})
}
func (is *issues) err(where, msg string, docs ...string)  { is.add("error", where, msg, docs) }
func (is *issues) warn(where, msg string, docs ...string) { is.add("warn", where, msg, docs) }

// IssuesFor returns the issues that affect one document.
func (p Pack) IssuesFor(doc string) []Issue {
	var out []Issue
	for _, i := range p.Issues {
		if slices.Contains(i.Docs, doc) {
			out = append(out, i)
		}
	}
	return out
}

// Errors counts the error-level issues affecting a document ("" for all).
func (p Pack) Errors(doc string) int {
	n := 0
	for _, i := range p.Issues {
		if i.Level == "error" && (doc == "" || slices.Contains(i.Docs, doc)) {
			n++
		}
	}
	return n
}

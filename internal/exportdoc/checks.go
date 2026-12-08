package exportdoc

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// check runs every cross-document consistency rule. These are the mistakes
// that hold a shipment at the port or a refund at the GST office: a packed
// quantity that does not match the invoice, an HS code in the wrong chapter
// for the fabric, an invoice dated outside the LUT it claims.
func check(exp Exporter, s Shipment, p *Pack, is *issues) {
	checkExporter(exp, s, is)
	checkShipment(s, p, is)
	checkStyles(s, p, is)
	checkCartons(s, p, is)
}

func blank(v string) bool { return strings.TrimSpace(v) == "" }

func checkExporter(e Exporter, s Shipment, is *issues) {
	if blank(e.Name) || blank(e.Address) {
		is.err("exporter.name", "Exporter name and address are needed on every document.")
	}
	if blank(e.IEC) {
		is.err("exporter.iec", "No IEC. The Importer-Exporter Code from DGFT is needed to export and goes on the invoice.", docInvoice)
	} else if err := CheckIEC(e.IEC); err != nil {
		is.err("exporter.iec", "IEC: "+err.Error()+".", docInvoice)
	}
	if blank(e.GSTIN) {
		is.err("exporter.gstin", "No GSTIN. An export invoice is a GST tax invoice and carries the supplier's GSTIN.", docInvoice)
	} else if err := CheckGSTIN(e.GSTIN); err != nil {
		is.err("exporter.gstin", "GSTIN: "+err.Error()+".", docInvoice)
	} else if CheckIEC(e.IEC) == nil && isPAN(strings.ToUpper(e.IEC)) && strings.ToUpper(e.GSTIN)[2:12] != strings.ToUpper(e.IEC) {
		is.warn("exporter.iec", "The IEC is PAN-shaped but is not the PAN inside the GSTIN. DGFT issues the IEC as the firm's PAN — check both were copied from the same entity.", docInvoice)
	}
	if blank(e.RCMC) {
		is.warn("exporter.rcmc", "No RCMC number. Registration with your export promotion council (AEPC for garments, HEPC for handloom) is needed to claim export benefits under the Foreign Trade Policy.", docInvoice)
	} else if until, err := parseDate(e.RCMCValidUntil); err == nil && !until.IsZero() {
		if inv, _ := parseDate(s.InvoiceDate); !inv.IsZero() && inv.After(until) {
			is.warn("exporter.rcmcValidUntil", fmt.Sprintf("The RCMC runs to %s, before the invoice date %s. Renew it with your council.", e.RCMCValidUntil, s.InvoiceDate), docInvoice)
		}
	}
	if s.GSTMode == GSTUnderLUT {
		if blank(e.LUTARN) {
			is.err("exporter.lutArn", "Exporting under LUT, but no LUT ARN is entered. The LUT is filed on the GST portal in form GST RFD-11 for each financial year.", docInvoice)
		}
		from, errF := parseDate(e.LUTFrom)
		to, errT := parseDate(e.LUTTo)
		inv, _ := parseDate(s.InvoiceDate)
		switch {
		case errF != nil || errT != nil:
			is.err("exporter.lutFrom", "LUT validity dates are not in YYYY-MM-DD form.", docInvoice)
		case from.IsZero() || to.IsZero():
			is.warn("exporter.lutFrom", "LUT validity dates are blank, so the invoice date cannot be checked against them.", docInvoice)
		case !inv.IsZero() && (inv.Before(from) || inv.After(to)):
			is.err("exporter.lutTo", fmt.Sprintf("The invoice date %s (financial year %s) is outside the LUT's validity (%s to %s). Export under a LUT that covers the date, or on payment of IGST.", s.InvoiceDate, FinancialYear(inv), e.LUTFrom, e.LUTTo), docInvoice)
		}
	}
	if blank(e.ADCode) {
		is.warn("exporter.adCode", "No AD code. The authorised-dealer bank code is registered with customs at the port and is needed for the shipping bill.", docInvoice)
	}
	if blank(e.BankAccount) || blank(e.BankSWIFT) {
		is.warn("exporter.bankAccount", "Bank account or SWIFT code missing: the buyer needs them to pay.", docProforma, docInvoice)
	}
}

func checkShipment(s Shipment, p *Pack, is *issues) {
	if blank(s.Buyer.Name) || blank(s.Buyer.Address) || blank(s.Buyer.Country) {
		is.err("shipment.buyer", "Buyer name, address and country are needed on every document.")
	}
	if blank(s.ProformaNo) || blank(s.ProformaDate) {
		is.err("shipment.proformaNo", "Proforma invoice number and date are blank.", docProforma)
	}
	if blank(s.InvoiceNo) || blank(s.InvoiceDate) {
		is.err("shipment.invoiceNo", "Commercial invoice number and date are blank.", docInvoice, docPacking)
	}
	pro, _ := parseDate(s.ProformaDate)
	inv, _ := parseDate(s.InvoiceDate)
	ord, _ := parseDate(s.BuyerOrderDate)
	if !pro.IsZero() && !inv.IsZero() && inv.Before(pro) {
		is.warn("shipment.invoiceDate", fmt.Sprintf("The commercial invoice (%s) is dated before the proforma (%s).", s.InvoiceDate, s.ProformaDate), docInvoice)
	}
	if !ord.IsZero() && !inv.IsZero() && inv.Before(ord) {
		is.warn("shipment.invoiceDate", fmt.Sprintf("The commercial invoice (%s) is dated before the buyer's order (%s).", s.InvoiceDate, s.BuyerOrderDate), docInvoice)
	}
	if blank(s.PortOfLoading) || blank(s.PortOfDischarge) {
		is.warn("shipment.portOfLoading", "Port of loading or port of discharge is blank.", docInvoice, docPacking)
	}
	if blank(s.DestCountry) {
		is.warn("shipment.countryOfDestination", "Country of final destination is blank.", docInvoice)
	}
	if blank(s.NamedPlace) {
		is.warn("shipment.namedPlace", fmt.Sprintf("An Incoterms rule needs a named place: %s <port or place>, Incoterms 2020.", s.Incoterm), docProforma, docInvoice)
	}
	if blank(s.PaymentTerms) {
		is.warn("shipment.paymentTerms", "Payment terms are blank (advance, LC at sight, DA 60 days …).", docProforma, docInvoice)
	}
	t := p.Totals
	if t.FreightMinor > 0 && !IncludesFreight(s.Incoterm) {
		is.warn("shipment.freight", fmt.Sprintf("Freight is entered but %s leaves main carriage to the buyer, so it is not added to the invoice.", s.Incoterm), docProforma, docInvoice)
	}
	if IncludesFreight(s.Incoterm) && t.FreightMinor == 0 {
		is.warn("shipment.freight", fmt.Sprintf("%s puts freight in your price, but none is entered.", s.Incoterm), docProforma, docInvoice)
	}
	if t.InsuranceMinor > 0 && !IncludesInsurance(s.Incoterm) {
		is.warn("shipment.insurance", fmt.Sprintf("Insurance is entered but %s does not oblige you to insure, so it is not added to the invoice.", s.Incoterm), docProforma, docInvoice)
	}
	if IncludesInsurance(s.Incoterm) && t.InsuranceMinor == 0 {
		is.warn("shipment.insurance", fmt.Sprintf("%s obliges you to insure the goods, but no insurance is entered.", s.Incoterm), docProforma, docInvoice)
	}
	if s.Currency == "INR" {
		is.warn("shipment.currency", "Invoicing in rupees: check that INR invoicing is permitted for this buyer's country and payment route before you ship.", docProforma, docInvoice)
	}
	if len(s.Styles) == 0 {
		is.err("shipment.styles", "No styles: the invoice has nothing on it.")
	}
	if len(s.Cartons) == 0 {
		is.err("shipment.cartons", "No cartons: the packing list is empty.", docPacking, docInvoice)
	}
}

func checkStyles(s Shipment, p *Pack, is *issues) {
	seen := map[string]int{}
	for i, st := range s.Styles {
		where := fmt.Sprintf("styles[%d]", i)
		label := name(st.StyleNo, i)
		if st.StyleNo == "" {
			is.err(where+".styleNo", fmt.Sprintf("Style line %d has no style number, so cartons cannot be matched to it.", i+1))
		} else if j, dup := seen[st.StyleNo]; dup {
			is.err(where+".styleNo", fmt.Sprintf("Style %s appears on lines %d and %d. Give each colourway its own style number (e.g. %s-NVY).", st.StyleNo, j+1, i+1, st.StyleNo))
		} else {
			seen[st.StyleNo] = i
		}
		if blank(st.Description) {
			is.err(where+".description", fmt.Sprintf("Style %s has no description of goods.", label))
		}
		if blank(st.Fabric) {
			is.warn(where+".fabric", fmt.Sprintf("Style %s has no fabric composition. Customs and the buyer's broker classify garments by fibre and construction.", label), docInvoice)
		}
		if st.Quantity <= 0 {
			is.err(where+".quantity", fmt.Sprintf("Style %s has no quantity.", label))
		}
		if err := CheckHS(st.HSCode); err != nil {
			is.err(where+".hsCode", fmt.Sprintf("Style %s: %v.", label, err))
		} else {
			ch := HSChapter(st.HSCode)
			switch {
			case ch < "50" || ch > "63":
				is.warn(where+".hsCode", fmt.Sprintf("Style %s: chapter %s is outside Section XI (textiles, chapters 50–63). Check the code.", label, ch))
			case st.Construction == "knitted" && ch == "62":
				is.err(where+".hsCode", fmt.Sprintf("Style %s is knitted but %s is in chapter 62, which is for garments that are not knitted or crocheted. Knitted garments are chapter 61.", label, st.HSCode))
			case st.Construction == "woven" && ch == "61":
				is.err(where+".hsCode", fmt.Sprintf("Style %s is woven but %s is in chapter 61, which is for knitted or crocheted garments. Woven garments are chapter 62.", label, st.HSCode))
			}
		}
		if st.Construction == "" {
			is.warn(where+".construction", fmt.Sprintf("Style %s: say whether it is knitted or woven, so the HS chapter can be checked.", label))
		}
	}
	// Invoiced against packed, style by style: the one mismatch that
	// guarantees a query at the port.
	for _, ln := range p.Lines {
		if ln.StyleNo == "" || len(s.Cartons) == 0 {
			continue
		}
		if ln.PackedPcs != ln.Pieces {
			is.err("styles."+ln.StyleNo, fmt.Sprintf("Style %s: invoiced %d pieces but %d are packed in the cartons (%+d).", ln.StyleNo, ln.Pieces, ln.PackedPcs, ln.PackedPcs-ln.Pieces), docInvoice, docPacking)
		}
	}
}

func checkCartons(s Shipment, p *Pack, is *issues) {
	known := map[string]bool{}
	for _, st := range s.Styles {
		known[st.StyleNo] = true
	}
	type span struct {
		from, to int64
		line     int
	}
	var spans []span
	for i, cl := range p.Cartons {
		where := fmt.Sprintf("cartons[%d]", i)
		if cl.From <= 0 || cl.To < cl.From {
			is.err(where+".from", fmt.Sprintf("Carton line %d: numbers run %d to %d; they must start at 1 or more and not run backwards.", i+1, cl.From, cl.To), docPacking)
			continue
		}
		spans = append(spans, span{cl.From, cl.To, i})
		if !known[cl.StyleNo] {
			is.err(where+".styleNo", fmt.Sprintf("Cartons %s hold style %q, which is not on the invoice.", cl.Numbers, cl.StyleNo), docPacking, docInvoice)
		}
		if cl.PcsPerCarton == 0 {
			is.err(where+".sizes", fmt.Sprintf("Cartons %s have no pieces in them.", cl.Numbers), docPacking)
		}
		if cl.GrossGrams > 0 && cl.GrossGrams < cl.NetGrams {
			is.err(where+".grossKg", fmt.Sprintf("Cartons %s: gross weight is less than net weight.", cl.Numbers), docPacking)
		}
		if cl.LengthCm == 0 || cl.WidthCm == 0 || cl.HeightCm == 0 {
			is.warn(where+".lengthCm", fmt.Sprintf("Cartons %s: dimensions are incomplete, so volume (CBM) is understated.", cl.Numbers), docPacking)
		}
	}
	sort.Slice(spans, func(a, b int) bool { return spans[a].from < spans[b].from })
	var next int64 = 1
	for i, sp := range spans {
		if i > 0 && sp.from <= spans[i-1].to {
			is.err(fmt.Sprintf("cartons[%d].from", sp.line), fmt.Sprintf("Carton numbers %d–%d overlap an earlier line: one carton number would be on two lines.", sp.from, min(sp.to, spans[i-1].to)), docPacking)
		} else if sp.from > next {
			is.warn(fmt.Sprintf("cartons[%d].from", sp.line), fmt.Sprintf("Carton numbers %d–%d are missing from the sequence.", next, sp.from-1), docPacking)
		}
		next = max(next, sp.to+1)
	}
}

// FinancialYear returns the Indian financial year (April to March) a date
// falls in, as "2026-27", which is the period an LUT is furnished for.
func FinancialYear(d time.Time) string {
	y := d.Year()
	if d.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

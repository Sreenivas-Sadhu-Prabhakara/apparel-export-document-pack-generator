package exportdoc

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// hasIssue reports whether the pack has an issue at a level whose message
// contains all the given fragments.
func hasIssue(p Pack, level string, frags ...string) bool {
	for _, i := range p.Issues {
		if i.Level != level {
			continue
		}
		ok := true
		for _, f := range frags {
			if !strings.Contains(i.Message, f) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func dump(t *testing.T, p Pack) {
	t.Helper()
	for _, i := range p.Issues {
		t.Logf("%s %s: %s", i.Level, i.Where, i.Message)
	}
}

func TestSampleIsClean(t *testing.T) {
	p := Build(SampleExporter(), SampleShipment())
	if len(p.Issues) != 0 {
		dump(t, p)
		t.Fatalf("the worked example should have no issues, has %d", len(p.Issues))
	}
	tt := p.Totals
	want := Totals{
		GoodsMinor: 906000, InvoiceMinor: 906000, FOBMinor: 906000,
		Rate: 845000, HasRate: true, InvoicePaise: 76557000, FOBPaise: 76557000,
		Pieces: 1800, PackedPcs: 1800, Cartons: 32,
		NetGrams: 20*10800 + 12*10000, GrossGrams: 20*11600 + 12*10900,
		VolumeCm3: 20*60*40*30 + 12*60*40*35,
	}
	if tt != want {
		t.Errorf("totals\n got %+v\nwant %+v", tt, want)
	}
	if p.Lines[0].AmountMinor != 462000 || p.Lines[1].AmountMinor != 444000 {
		t.Errorf("line amounts %d %d", p.Lines[0].AmountMinor, p.Lines[1].AmountMinor)
	}
	if p.Words != "US Dollars Nine Thousand Sixty Only" {
		t.Errorf("words %q", p.Words)
	}
	if p.INRWords != "Rupees Seven Lakh Sixty-Five Thousand Five Hundred Seventy Only" {
		t.Errorf("inr words %q", p.INRWords)
	}
	if len(p.Sizes) != 2 || p.Sizes[1].StyleNo != "TS-101" || p.Sizes[1].Total != 1200 ||
		p.Sizes[1].Sizes[1] != (SizeQty{"M", 400}) {
		t.Errorf("size breakdown %+v", p.Sizes)
	}
	if p.Cartons[0].Numbers != "1–20" || p.Cartons[0].Count != 20 || p.Cartons[0].PcsPerCarton != 60 {
		t.Errorf("carton line %+v", p.Cartons[0])
	}
}

func TestPackedMustMatchInvoiced(t *testing.T) {
	s := SampleShipment()
	s.Cartons[1].To = 31 // one carton short: 550 packed against 600 invoiced
	p := Build(SampleExporter(), s)
	if !hasIssue(p, "error", "SH-220", "invoiced 600", "550 are packed", "-50") {
		dump(t, p)
		t.Fatal("short packing not reported")
	}
	if p.Errors(docPacking) == 0 || p.Errors(docInvoice) == 0 || p.Errors(docProforma) != 0 {
		t.Errorf("a packing mismatch spoils the invoice and packing list but not the proforma: %d %d %d",
			p.Errors(docProforma), p.Errors(docInvoice), p.Errors(docPacking))
	}
}

func TestDozenIsTwelvePieces(t *testing.T) {
	s := SampleShipment()
	s.Styles[0].Unit = "doz"
	s.Styles[0].Quantity = 100 // 1,200 pieces, matching the cartons
	s.Styles[0].UnitPrice = "46.20"
	p := Build(SampleExporter(), s)
	if p.Errors("") != 0 {
		dump(t, p)
		t.Fatal("100 dozen against 1,200 packed pieces should agree")
	}
	if p.Lines[0].AmountMinor != 462000 || p.Totals.Pieces != 1800 {
		t.Errorf("amount %d pieces %d", p.Lines[0].AmountMinor, p.Totals.Pieces)
	}
}

func TestHSChapterAgainstConstruction(t *testing.T) {
	s := SampleShipment()
	s.Styles[0].HSCode = "6205.20.00" // woven men's shirt code on a knitted T-shirt
	p := Build(SampleExporter(), s)
	if !hasIssue(p, "error", "TS-101 is knitted", "chapter 62") {
		dump(t, p)
		t.Fatal("knitted in chapter 62 not reported")
	}
	s = SampleShipment()
	s.Styles[1].HSCode = "61061000"
	if p := Build(SampleExporter(), s); !hasIssue(p, "error", "SH-220 is woven", "chapter 61") {
		t.Fatal("woven in chapter 61 not reported")
	}
	s = SampleShipment()
	s.Styles[0].HSCode = "42022200"
	if p := Build(SampleExporter(), s); !hasIssue(p, "warn", "outside Section XI") {
		t.Fatal("non-textile chapter not flagged")
	}
	s = SampleShipment()
	s.Styles[0].HSCode = "610910"
	if p := Build(SampleExporter(), s); !hasIssue(p, "error", "has 6 digits") {
		t.Fatal("six-digit code not refused")
	}
}

func TestCartonSequence(t *testing.T) {
	s := SampleShipment()
	s.Cartons[1].From, s.Cartons[1].To = 20, 31 // overlaps carton 20
	p := Build(SampleExporter(), s)
	if !hasIssue(p, "error", "overlap") {
		dump(t, p)
		t.Fatal("overlap not reported")
	}
	s = SampleShipment()
	s.Cartons[1].From, s.Cartons[1].To = 23, 34 // 21–22 missing
	p = Build(SampleExporter(), s)
	if !hasIssue(p, "warn", "21–22 are missing") {
		dump(t, p)
		t.Fatal("gap not reported")
	}
	s = SampleShipment()
	s.Cartons[0].StyleNo = "TS-999"
	if p := Build(SampleExporter(), s); !hasIssue(p, "error", "TS-999", "not on the invoice") {
		t.Fatal("unknown style in cartons not reported")
	}
	s = SampleShipment()
	s.Cartons[0].GrossKg = "10.0"
	if p := Build(SampleExporter(), s); !hasIssue(p, "error", "gross weight is less than net") {
		t.Fatal("gross < net not reported")
	}
	s = SampleShipment()
	s.Cartons[0].From, s.Cartons[0].To = 5, 1
	if p := Build(SampleExporter(), s); !hasIssue(p, "error", "run backwards") {
		t.Fatal("backwards range not reported")
	}
}

func TestLUTValidity(t *testing.T) {
	s := SampleShipment()
	s.InvoiceDate = "2027-04-02"
	p := Build(SampleExporter(), s)
	if !hasIssue(p, "error", "outside the LUT", "2027-28") {
		dump(t, p)
		t.Fatal("invoice outside LUT not reported")
	}
	e := SampleExporter()
	e.LUTARN = ""
	if p := Build(e, SampleShipment()); !hasIssue(p, "error", "no LUT ARN") {
		t.Fatal("missing LUT not reported")
	}
	// Paying IGST, the LUT does not matter, but a rate per line does.
	s = SampleShipment()
	s.GSTMode = GSTPaidIGST
	p = Build(e, s)
	if hasIssue(p, "error", "LUT") {
		t.Error("LUT should not be needed when IGST is paid")
	}
	if !hasIssue(p, "error", "no IGST rate") {
		t.Error("missing IGST rate not reported")
	}
	s.Styles[0].IGSTRate, s.Styles[1].IGSTRate = "5", "12.5"
	p = Build(e, s)
	if p.Errors("") != 0 {
		dump(t, p)
		t.Fatal("unexpected errors")
	}
	// TS-101 ₹3,90,390.00 × 5 % = ₹19,519.50; SH-220 ₹3,75,180.00 × 12.5 % = ₹46,897.50
	if p.Lines[0].IGSTPaise != 1951950 || p.Lines[1].IGSTPaise != 4689750 || p.Totals.IGSTPaise != 6641700 {
		t.Errorf("IGST %d %d %d", p.Lines[0].IGSTPaise, p.Lines[1].IGSTPaise, p.Totals.IGSTPaise)
	}
}

func TestIncotermCharges(t *testing.T) {
	s := SampleShipment()
	s.Incoterm, s.NamedPlace = "CIF", "Hamburg"
	s.Freight, s.Insurance = "640.00", "45.30"
	p := Build(SampleExporter(), s)
	if p.Totals.InvoiceMinor != 906000+64000+4530 || p.Totals.FOBMinor != 906000 {
		t.Errorf("CIF total %d FOB %d", p.Totals.InvoiceMinor, p.Totals.FOBMinor)
	}
	if hasIssue(p, "warn", "Freight") || hasIssue(p, "warn", "insur") {
		dump(t, p)
		t.Error("CIF with both charges should not warn")
	}

	s.Incoterm = "CFR"
	p = Build(SampleExporter(), s)
	if p.Totals.InvoiceMinor != 906000+64000 || !hasIssue(p, "warn", "Insurance is entered but CFR") {
		t.Errorf("CFR total %d", p.Totals.InvoiceMinor)
	}

	s.Incoterm = "FOB"
	p = Build(SampleExporter(), s)
	if p.Totals.InvoiceMinor != 906000 || !hasIssue(p, "warn", "Freight is entered but FOB") {
		t.Errorf("FOB total %d", p.Totals.InvoiceMinor)
	}

	s.Incoterm, s.Freight, s.Insurance = "CIP", "", ""
	p = Build(SampleExporter(), s)
	if !hasIssue(p, "warn", "CIP puts freight") || !hasIssue(p, "warn", "CIP obliges you to insure") {
		t.Error("CIP without charges should warn")
	}
}

func TestExporterChecks(t *testing.T) {
	e := SampleExporter()
	e.GSTIN = "33ABCDE1234F1Z8"
	if p := Build(e, SampleShipment()); !hasIssue(p, "error", "check character") {
		t.Error("bad GSTIN check not reported")
	}
	e = SampleExporter()
	e.IEC = "ZZZZZ9999Z"
	if p := Build(e, SampleShipment()); !hasIssue(p, "warn", "not the PAN inside the GSTIN") {
		t.Error("IEC/GSTIN PAN mismatch not reported")
	}
	e = SampleExporter()
	e.RCMCValidUntil = "2026-11-30"
	if p := Build(e, SampleShipment()); !hasIssue(p, "warn", "RCMC runs to 2026-11-30") {
		t.Error("expired RCMC not reported")
	}
	e = SampleExporter()
	e.IEC, e.RCMC = "", ""
	p := Build(e, SampleShipment())
	if !hasIssue(p, "error", "No IEC") || !hasIssue(p, "warn", "No RCMC") {
		t.Error("missing IEC/RCMC not reported")
	}
}

func TestBadInputsReportedNotCrashed(t *testing.T) {
	s := SampleShipment()
	s.Styles[0].UnitPrice = "3.855"
	s.ExchangeRate = "eighty"
	s.Cartons[0].NetKg = "ten"
	s.Styles = append(s.Styles, Style{StyleNo: "TS-101", Quantity: 0})
	p := Build(SampleExporter(), s)
	for _, frag := range []string{"more than 2 decimal places", "Exchange rate", "Net weight", "appears on lines 1 and 3", "has no quantity", "no unit price"} {
		if !hasIssue(p, "error", frag) {
			dump(t, p)
			t.Errorf("missing error %q", frag)
		}
	}
	if p.Totals.HasRate || p.Totals.InvoicePaise != 0 {
		t.Error("a bad rate must not produce rupee values")
	}
}

func TestEmptyShipment(t *testing.T) {
	p := Build(Exporter{}, Shipment{ID: "x"})
	if p.Errors("") == 0 {
		t.Fatal("an empty shipment must have errors")
	}
	if p.Lines == nil || p.Cartons == nil || p.Sizes == nil {
		t.Error("slices should be empty, not nil, so JSON carries []")
	}
}

func TestValidateAndBook(t *testing.T) {
	var b Book
	b.Normalise()
	if _, err := b.Put(Shipment{}); err == nil {
		t.Error("shipment without id accepted")
	}
	for _, mut := range []func(*Shipment){
		func(s *Shipment) { s.Currency = "XYZ" },
		func(s *Shipment) { s.Incoterm = "FOR" },
		func(s *Shipment) { s.GSTMode = "bond" },
		func(s *Shipment) { s.InvoiceDate = "10/12/2026" },
		func(s *Shipment) { s.Styles[0].Quantity = -1 },
		func(s *Shipment) { s.Cartons[0].LengthCm = 5000 },
		func(s *Shipment) { s.Cartons[0].Sizes[0].Qty = -3 },
	} {
		s := SampleShipment()
		mut(&s)
		if _, err := b.Put(s); err == nil {
			t.Errorf("invalid shipment accepted: %+v", s)
		}
	}
	saved, err := b.Put(SampleShipment())
	if err != nil {
		t.Fatal(err)
	}
	saved.InvoiceNo = "EXP/26-27/008"
	if _, err := b.Put(saved); err != nil || len(b.Shipments) != 1 {
		t.Fatalf("upsert: %v, %d shipments", err, len(b.Shipments))
	}
	if got, ok := b.Find("example-1"); !ok || got.InvoiceNo != "EXP/26-27/008" {
		t.Error("find after upsert")
	}
	if !b.Remove("example-1") || b.Remove("example-1") || len(b.Shipments) != 0 {
		t.Error("remove")
	}
}

func TestNormaliseDefaults(t *testing.T) {
	s := Shipment{ID: " a ", Styles: []Style{{HSCode: " 6109.10 00 ", Construction: " Knitted"}}}
	s.Normalise()
	if s.ID != "a" || s.Currency != "USD" || s.Incoterm != "FOB" || s.GSTMode != GSTUnderLUT || s.OriginCountry != "India" {
		t.Errorf("defaults %+v", s)
	}
	if s.Styles[0].HSCode != "61091000" || s.Styles[0].Construction != "knitted" || s.Styles[0].Unit != "PCS" {
		t.Errorf("style %+v", s.Styles[0])
	}
}

func TestFinancialYear(t *testing.T) {
	cases := map[string]string{"2026-04-01": "2026-27", "2027-03-31": "2026-27", "2027-04-01": "2027-28", "2000-01-15": "1999-00"}
	for d, want := range cases {
		tm, _ := time.Parse(time.DateOnly, d)
		if got := FinancialYear(tm); got != want {
			t.Errorf("%s: %s want %s", d, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	p := Build(SampleExporter(), SampleShipment())
	var buf bytes.Buffer
	if err := Render(&buf, p, "invoice"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Commercial Invoice", EndorseLUT, "33ABCDE1234F1Z7", "ABCDE1234F", "61091000", "9,060.00", "7,65,570.00", "US Dollars Nine Thousand Sixty Only", "FY 2026-27", "AEPC", "We declare that this invoice shows the actual price"} {
		if !strings.Contains(out, want) {
			t.Errorf("invoice is missing %q", want)
		}
	}
	if strings.Contains(out, "DRAFT") {
		t.Error("a clean pack should not be marked draft")
	}

	buf.Reset()
	if err := Render(&buf, p, "packing"); err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	for _, want := range []string{"Packing List", "1–20", "S:10 M:20 L:20 XL:10", "1800", "336.000", "362.800", "2.448"} {
		if !strings.Contains(out, want) {
			t.Errorf("packing list is missing %q", want)
		}
	}

	buf.Reset()
	if err := Render(&buf, p, "proforma"); err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	if !strings.Contains(out, "Proforma Invoice") || !strings.Contains(out, "PI/26-27/014") || strings.Contains(out, EndorseLUT) {
		t.Error("proforma content wrong")
	}

	s := SampleShipment()
	s.Cartons[1].To = 31
	s.Buyer.Name = `<script>alert(1)</script>`
	buf.Reset()
	if err := Render(&buf, Build(SampleExporter(), s), "packing"); err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	if !strings.Contains(out, "DRAFT") {
		t.Error("a pack with errors must render as a draft")
	}
	if strings.Contains(out, "<script>alert") {
		t.Error("user text must be escaped")
	}
	if err := Render(&buf, p, "bill-of-lading"); err == nil {
		t.Error("unknown document accepted")
	}
}

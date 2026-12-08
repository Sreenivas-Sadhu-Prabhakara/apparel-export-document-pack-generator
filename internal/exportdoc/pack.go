// Package exportdoc holds one garment export shipment — exporter, buyer,
// styles and cartons — entered once, and derives from it the three documents
// a first export order needs: the proforma invoice, the commercial invoice and
// the packing list. Every document is computed from the same record, so a
// quantity, an HS code or a total cannot differ between them, and Check
// reports every field that would make a document wrong before it is printed.
//
// Amounts the user types are kept as the text they typed and parsed exactly
// into integer minor units (cents, paise) when computed; no binary float ever
// touches money, weight or a rate.
package exportdoc

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Exporter is the shipping firm's standing details, entered once and reused
// on every shipment.
type Exporter struct {
	Name           string `json:"name"`
	Address        string `json:"address"`
	State          string `json:"state"`
	IEC            string `json:"iec"`
	GSTIN          string `json:"gstin"`
	Council        string `json:"council"` // AEPC, HEPC or another export promotion council
	RCMC           string `json:"rcmc"`
	RCMCValidUntil string `json:"rcmcValidUntil"`
	LUTARN         string `json:"lutArn"`
	LUTFrom        string `json:"lutFrom"`
	LUTTo          string `json:"lutTo"`
	ADCode         string `json:"adCode"`
	BankName       string `json:"bankName"`
	BankAccount    string `json:"bankAccount"`
	BankSWIFT      string `json:"bankSwift"`
	BankIFSC       string `json:"bankIfsc"`
	Signatory      string `json:"signatory"`
}

// Party is a buyer, consignee or notify party.
type Party struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Country string `json:"country"`
	Contact string `json:"contact"`
}

// Style is one line of the order: a garment style in one colourway.
type Style struct {
	StyleNo      string `json:"styleNo"`
	Description  string `json:"description"`
	Colour       string `json:"colour"`
	Fabric       string `json:"fabric"`       // composition, e.g. "100% cotton single jersey 160 gsm"
	Construction string `json:"construction"` // knitted, woven or other
	HSCode       string `json:"hsCode"`
	Unit         string `json:"unit"`
	Quantity     int64  `json:"quantity"`
	UnitPrice    string `json:"unitPrice"` // in the invoice currency, as typed
	IGSTRate     string `json:"igstRate"`  // percent, only when exporting on payment of IGST
}

// SizeQty is how many pieces of one size go into a single carton.
type SizeQty struct {
	Size string `json:"size"`
	Qty  int64  `json:"qty"`
}

// Carton is a run of identically packed cartons, numbered From to To.
type Carton struct {
	From     int64     `json:"from"`
	To       int64     `json:"to"`
	StyleNo  string    `json:"styleNo"`
	Colour   string    `json:"colour"`
	Sizes    []SizeQty `json:"sizes"`
	NetKg    string    `json:"netKg"`   // per carton
	GrossKg  string    `json:"grossKg"` // per carton
	LengthCm int64     `json:"lengthCm"`
	WidthCm  int64     `json:"widthCm"`
	HeightCm int64     `json:"heightCm"`
}

// GST treatment of the export.
const (
	GSTUnderLUT   = "lut"
	GSTPaidIGST   = "igst"
	WeightPlaces  = 3 // kilograms to the gram
	maxQuantity   = 100_000_000
	maxCartonNo   = 1_000_000
	maxDimensionC = 1_000
)

// Shipment is one export order: everything the three documents are made from.
type Shipment struct {
	ID              string   `json:"id"`
	ProformaNo      string   `json:"proformaNo"`
	ProformaDate    string   `json:"proformaDate"`
	ProformaValid   int      `json:"proformaValidDays"`
	InvoiceNo       string   `json:"invoiceNo"`
	InvoiceDate     string   `json:"invoiceDate"`
	BuyerOrderNo    string   `json:"buyerOrderNo"`
	BuyerOrderDate  string   `json:"buyerOrderDate"`
	Buyer           Party    `json:"buyer"`
	Consignee       Party    `json:"consignee"` // empty means the buyer
	NotifyParty     Party    `json:"notifyParty"`
	Currency        string   `json:"currency"`
	Incoterm        string   `json:"incoterm"`
	NamedPlace      string   `json:"namedPlace"`
	Freight         string   `json:"freight"`
	Insurance       string   `json:"insurance"`
	ExchangeRate    string   `json:"exchangeRate"` // rupees per unit of the currency
	GSTMode         string   `json:"gstMode"`
	PortOfLoading   string   `json:"portOfLoading"`
	PortOfDischarge string   `json:"portOfDischarge"`
	FinalDest       string   `json:"finalDestination"`
	OriginCountry   string   `json:"countryOfOrigin"`
	DestCountry     string   `json:"countryOfDestination"`
	Mode            string   `json:"mode"`
	Vessel          string   `json:"vessel"`
	PaymentTerms    string   `json:"paymentTerms"`
	DeliveryTerms   string   `json:"deliveryTerms"`
	Marks           string   `json:"marks"`
	Styles          []Style  `json:"styles"`
	Cartons         []Carton `json:"cartons"`
}

// Book is the whole data file: the exporter's standing details and the
// shipments made under them.
type Book struct {
	Exporter  Exporter   `json:"exporter"`
	Shipments []Shipment `json:"shipments"`
}

// Incoterms 2020 rules, and which of them put main-carriage freight and
// insurance into the seller's invoice price.
var incoterms = []string{"EXW", "FCA", "FAS", "FOB", "CFR", "CIF", "CPT", "CIP", "DAP", "DPU", "DDP"}

// Incoterms lists the Incoterms 2020 rules.
func Incoterms() []string { return slices.Clone(incoterms) }

func incotermKnown(t string) bool { return slices.Contains(incoterms, t) }

// IncludesFreight reports whether the seller pays main carriage under t.
func IncludesFreight(t string) bool {
	return slices.Contains([]string{"CFR", "CIF", "CPT", "CIP", "DAP", "DPU", "DDP"}, t)
}

// IncludesInsurance reports whether t obliges the seller to insure the goods.
func IncludesInsurance(t string) bool { return t == "CIF" || t == "CIP" }

// Normalise tidies a shipment as it is saved: trims, upper-cases the codes,
// and fills the defaults a blank form would otherwise leave empty.
func (s *Shipment) Normalise() {
	s.ID = strings.TrimSpace(s.ID)
	s.Currency = strings.ToUpper(strings.TrimSpace(s.Currency))
	if s.Currency == "" {
		s.Currency = "USD"
	}
	s.Incoterm = strings.ToUpper(strings.TrimSpace(s.Incoterm))
	if s.Incoterm == "" {
		s.Incoterm = "FOB"
	}
	s.GSTMode = strings.ToLower(strings.TrimSpace(s.GSTMode))
	if s.GSTMode == "" {
		s.GSTMode = GSTUnderLUT
	}
	if strings.TrimSpace(s.OriginCountry) == "" {
		s.OriginCountry = "India"
	}
	if s.Styles == nil {
		s.Styles = []Style{}
	}
	if s.Cartons == nil {
		s.Cartons = []Carton{}
	}
	for i := range s.Styles {
		st := &s.Styles[i]
		st.StyleNo = strings.TrimSpace(st.StyleNo)
		st.HSCode = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(st.HSCode), ".", ""), " ", "")
		st.Construction = strings.ToLower(strings.TrimSpace(st.Construction))
		st.Unit = strings.ToUpper(strings.TrimSpace(st.Unit))
		if st.Unit == "" {
			st.Unit = "PCS"
		}
	}
	for i := range s.Cartons {
		c := &s.Cartons[i]
		c.StyleNo = strings.TrimSpace(c.StyleNo)
		if c.Sizes == nil {
			c.Sizes = []SizeQty{}
		}
	}
}

// Validate refuses a shipment that cannot be stored at all — as opposed to
// one that is merely incomplete, which is saved and reported by Check.
func (s *Shipment) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("a shipment needs an id")
	}
	if _, ok := LookupCurrency(s.Currency); !ok {
		return fmt.Errorf("currency %q is not one this tool knows the decimal places of", s.Currency)
	}
	if !incotermKnown(s.Incoterm) {
		return fmt.Errorf("%q is not an Incoterms 2020 rule", s.Incoterm)
	}
	if s.GSTMode != GSTUnderLUT && s.GSTMode != GSTPaidIGST {
		return fmt.Errorf("GST treatment must be %q or %q", GSTUnderLUT, GSTPaidIGST)
	}
	for _, d := range []string{s.ProformaDate, s.InvoiceDate, s.BuyerOrderDate} {
		if _, err := parseDate(d); err != nil {
			return err
		}
	}
	for i, st := range s.Styles {
		if st.Quantity < 0 || st.Quantity > maxQuantity {
			return fmt.Errorf("style line %d: quantity must be between 0 and %d", i+1, maxQuantity)
		}
	}
	for i, c := range s.Cartons {
		if c.From < 0 || c.To < 0 || c.From > maxCartonNo || c.To > maxCartonNo {
			return fmt.Errorf("carton line %d: carton numbers must be between 1 and %d", i+1, maxCartonNo)
		}
		for _, d := range []int64{c.LengthCm, c.WidthCm, c.HeightCm} {
			if d < 0 || d > maxDimensionC {
				return fmt.Errorf("carton line %d: a dimension must be between 0 and %d cm", i+1, maxDimensionC)
			}
		}
		for _, sz := range c.Sizes {
			if sz.Qty < 0 || sz.Qty > maxQuantity {
				return fmt.Errorf("carton line %d: a size quantity must be between 0 and %d", i+1, maxQuantity)
			}
		}
	}
	return nil
}

// parseDate reads YYYY-MM-DD; an empty string is the zero time.
func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", s)
	}
	return t, nil
}

// Put adds or replaces a shipment by id.
func (b *Book) Put(s Shipment) (Shipment, error) {
	s.Normalise()
	if err := s.Validate(); err != nil {
		return Shipment{}, err
	}
	for i := range b.Shipments {
		if b.Shipments[i].ID == s.ID {
			b.Shipments[i] = s
			return s, nil
		}
	}
	b.Shipments = append(b.Shipments, s)
	return s, nil
}

// Find returns a shipment by id.
func (b *Book) Find(id string) (Shipment, bool) {
	for _, s := range b.Shipments {
		if s.ID == id {
			return s, true
		}
	}
	return Shipment{}, false
}

// Remove deletes a shipment by id and reports whether it was there.
func (b *Book) Remove(id string) bool {
	for i := range b.Shipments {
		if b.Shipments[i].ID == id {
			b.Shipments = slices.Delete(b.Shipments, i, i+1)
			return true
		}
	}
	return false
}

// Normalise tidies a loaded book.
func (b *Book) Normalise() {
	if b.Shipments == nil {
		b.Shipments = []Shipment{}
	}
	b.Exporter.IEC = strings.ToUpper(strings.TrimSpace(b.Exporter.IEC))
	b.Exporter.GSTIN = strings.ToUpper(strings.TrimSpace(b.Exporter.GSTIN))
	for i := range b.Shipments {
		b.Shipments[i].Normalise()
	}
}

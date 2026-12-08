package exportdoc

// SampleExporter and SampleShipment are a worked example: a fictitious
// knitwear unit shipping two styles to a fictitious buyer. Every identifier
// is made up — the GSTIN has a valid check character but belongs to nobody —
// and the HS codes and exchange rate are illustrative, not advice.
func SampleExporter() Exporter {
	return Exporter{
		Name:           "Sample Knit Garments (example)",
		Address:        "12 Example Mill Road\nTiruppur 641601",
		State:          "Tamil Nadu (33)",
		IEC:            "ABCDE1234F",
		GSTIN:          "33ABCDE1234F1Z7",
		Council:        "AEPC",
		RCMC:           "AEPC/EXAMPLE/0001",
		RCMCValidUntil: "2030-03-31",
		LUTARN:         "AD3304260000000",
		LUTFrom:        "2026-04-01",
		LUTTo:          "2027-03-31",
		ADCode:         "0000000",
		BankName:       "Example Bank, Tiruppur branch",
		BankAccount:    "000000000000",
		BankSWIFT:      "EXAMINBBXXX",
		BankIFSC:       "EXAM0000001",
		Signatory:      "A. Proprietor",
	}
}

// SampleShipment is the worked example's order.
func SampleShipment() Shipment {
	s := Shipment{
		ID:             "example-1",
		ProformaNo:     "PI/26-27/014",
		ProformaDate:   "2026-10-15",
		ProformaValid:  30,
		InvoiceNo:      "EXP/26-27/007",
		InvoiceDate:    "2026-12-10",
		BuyerOrderNo:   "PO-88123",
		BuyerOrderDate: "2026-10-20",
		Buyer: Party{
			Name:    "Nordlicht Mode (example buyer)",
			Address: "Beispielstrasse 4\n20095 Hamburg",
			Country: "Germany",
			Contact: "buying@example.com",
		},
		Currency:        "USD",
		Incoterm:        "FOB",
		NamedPlace:      "Chennai",
		ExchangeRate:    "84.50",
		GSTMode:         GSTUnderLUT,
		PortOfLoading:   "Chennai, India",
		PortOfDischarge: "Hamburg, Germany",
		FinalDest:       "Hamburg",
		DestCountry:     "Germany",
		Mode:            "sea",
		PaymentTerms:    "30% advance, balance against copy of bill of lading",
		Marks:           "NORDLICHT\nPO-88123\nHAMBURG",
		Styles: []Style{
			{StyleNo: "TS-101", Description: "Men's crew-neck T-shirt", Colour: "Navy", Fabric: "100% cotton single jersey, 160 GSM", Construction: "knitted", HSCode: "61091000", Unit: "PCS", Quantity: 1200, UnitPrice: "3.85"},
			{StyleNo: "SH-220", Description: "Women's long-sleeve shirt", Colour: "White", Fabric: "100% cotton poplin", Construction: "woven", HSCode: "62063000", Unit: "PCS", Quantity: 600, UnitPrice: "7.40"},
		},
		Cartons: []Carton{
			{From: 1, To: 20, StyleNo: "TS-101", Colour: "Navy", Sizes: []SizeQty{{"S", 10}, {"M", 20}, {"L", 20}, {"XL", 10}}, NetKg: "10.8", GrossKg: "11.6", LengthCm: 60, WidthCm: 40, HeightCm: 30},
			{From: 21, To: 32, StyleNo: "SH-220", Colour: "White", Sizes: []SizeQty{{"S", 10}, {"M", 15}, {"L", 15}, {"XL", 10}}, NetKg: "10.0", GrossKg: "10.9", LengthCm: 60, WidthCm: 40, HeightCm: 35},
		},
	}
	s.Normalise()
	return s
}

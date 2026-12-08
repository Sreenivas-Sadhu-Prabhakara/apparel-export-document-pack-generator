# Apparel Export Document Pack Generator

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/apparel-export-document-pack-generator/

## What it does

Enter the buyer, the styles and the cartons of a garment export order once, and print a **proforma invoice**, a **commercial invoice** and a **packing list** from that one record — with HS codes, IEC, GSTIN, RCMC (AEPC/HEPC) and the GST export endorsement on them. Because all three are computed from the same data, a quantity, HS code or total cannot differ between them.

Before anything is printed the shipment is checked, and any document with an error is marked **DRAFT** with the problems listed:

- pieces packed per style (counted from the carton runs, dozens = 12) must equal pieces invoiced;
- carton numbers must not overlap (gaps are flagged);
- HS codes must be 8-digit ITC(HS); a knitted style in chapter 62 or a woven style in chapter 61 is an error; codes outside Section XI (chapters 50–63) are flagged;
- the GSTIN's check character is verified, and a PAN-shaped IEC is compared with the PAN in the GSTIN;
- under LUT, the invoice date must fall within the LUT validity entered;
- freight/insurance are added only under Incoterms that include them, and flagged when missing or misplaced;
- gross below net weight, missing dimensions, unknown styles in cartons, duplicate style numbers, invoice dated before the proforma/order, lapsed RCMC.

It also gives the amount in words (lakh/crore for rupees), FOB and invoice values in INR at the rate you enter, IGST per line if you export on payment of IGST, total net/gross weight, CBM, a size breakdown per style, and a packing-list CSV.

## Who it's for

Small garment exporters, merchandisers and handloom export aspirants in India preparing their first (or fiftieth) export order without an export-documentation department.

## The named rules it implements

| Rule | Source | What the tool does with it |
|------|--------|----------------------------|
| Exports are zero-rated supplies | IGST Act, 2017, section 16 | Offers export under LUT without IGST, or on payment of IGST |
| LUT furnished for a financial year | CGST Rules, 2017, rule 96A; form GST RFD-11 | Records the LUT ARN and validity; errors if the invoice date is outside it |
| Export invoice endorsement | CGST Rules, 2017, rule 46 (proviso) | Prints "SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX" or "… ON PAYMENT OF INTEGRATED TAX" |
| GSTIN structure and check character | GST registration number format | Validates state code, PAN segment and the 15th (check) character |
| Importer-Exporter Code | DGFT (IEC is issued as the firm's PAN) | Validates shape; compares with the GSTIN's PAN |
| RCMC from the export promotion council | Foreign Trade Policy; AEPC (garments), HEPC (handloom) | Prints council and RCMC; flags a missing or lapsed RCMC |
| ITC(HS) classification | 8-digit Indian extension of the WCO Harmonized System; Section XI, chapters 61 (knitted) / 62 (not knitted) / 63 | Validates 8 digits; checks chapter against knit/woven; shows common heading descriptions |
| Incoterms® 2020 | ICC | Includes freight under C- and D-rules, insurance under CIF/CIP; always shows FOB value |

**Not shipped, deliberately (check current rules):** GST/IGST rates (entered per style), exchange rates (enter the CBIC-notified rate for the date), duty drawback/RoDTEP rates, any fee.

## Install and run

Go 1.25+, standard library only.

```sh
go build -o apparel-export-document-pack-generator .
./apparel-export-document-pack-generator            # http://127.0.0.1:8080
./apparel-export-document-pack-generator -addr 127.0.0.1:8137 -data ~/exports.json

gofmt -l . && go vet ./... && go test ./...
```

Press **Load the worked example** for a finished two-style pack. Data is one JSON file (`-data`), written atomically with owner-only permissions. Nothing is sent anywhere.

Layout: `internal/exportdoc/` is the pure logic (money, words, IDs, build, checks, document templates) with tests; `server.go`/`store.go` are the local HTTP API and JSON store; `web/` is the embedded UI; `docs/` is the Pages explainer.

## Scope and accuracy

- It prepares documents from what you type. It **does not** file a shipping bill, talk to ICEGATE, DGFT or the GST portal, or verify that an IEC, GSTIN, LUT or RCMC is active.
- It **does not classify goods**. The HS check is shape plus chapter-vs-construction; the heading list is a short reminder, not a tariff.
- It **does not** produce a certificate of origin, bill of lading, airway bill or shipping bill, and does not compute drawback, RoDTEP or other incentives.
- IGST on exports is computed per line on the rupee value at the rate you enter; confirm the taxable value and rate with your CA.
- Currencies offered: USD, EUR, GBP, AUD, CAD, SGD, AED, SAR, JPY, INR — anything else is refused rather than guessed. Money is held in integer minor units; no floats.
- One exporter per data file (use `-data` for a second firm). Amounts are as typed; unit prices are limited to the currency's decimal places.
- The worked example's firm, buyer, GSTIN, IEC, LUT ARN, HS codes and exchange rate are fictitious/illustrative.
- Calls made on my own judgement: AEPC/HEPC are recorded as the exporter's council rather than checked against product type; "DOZ" is the only unit converted to pieces for the packing match.

Not legal or tax advice. Confirm with your customs broker, CA or export promotion council before shipping.

## License

MIT — see [LICENSE](LICENSE).

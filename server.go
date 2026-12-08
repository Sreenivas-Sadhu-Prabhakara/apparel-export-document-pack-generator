package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/apparel-export-document-pack-generator/internal/exportdoc"
)

// maxBodyBytes caps every request body; a shipment with hundreds of carton
// lines is well inside it.
const maxBodyBytes = 2 << 20

// Server wires the local web interface, the printable documents and the JSON
// API over one Store. Everything is same-origin on the loopback address.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/exporter", s.handlePutExporter)
	s.mux.HandleFunc("GET /api/shipment", s.handleGetShipment)
	s.mux.HandleFunc("PUT /api/shipment", s.handlePutShipment)
	s.mux.HandleFunc("DELETE /api/shipment", s.handleDeleteShipment)
	s.mux.HandleFunc("POST /api/sample", s.handleSample)
	s.mux.HandleFunc("GET /api/packing-list.csv", s.handlePackingCSV)
	s.mux.HandleFunc("GET /doc/{kind}", s.handleDoc)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A page on another origin must not be able to post to this API: the
	// browser sends Origin on cross-site writes, and anything but our own
	// host is refused.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeError(w, http.StatusForbidden, fmt.Errorf("cross-origin request refused"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

type shipmentSummary struct {
	ID       string `json:"id"`
	Invoice  string `json:"invoiceNo"`
	Buyer    string `json:"buyer"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

type stateResponse struct {
	DataFile   string               `json:"dataFile"`
	Exporter   exportdoc.Exporter   `json:"exporter"`
	Shipments  []shipmentSummary    `json:"shipments"`
	Currencies []exportdoc.Currency `json:"currencies"`
	Incoterms  []string             `json:"incoterms"`
}

func (s *Server) state() stateResponse {
	out := stateResponse{
		DataFile:   s.store.Path(),
		Shipments:  []shipmentSummary{},
		Currencies: exportdoc.Currencies(),
		Incoterms:  exportdoc.Incoterms(),
	}
	s.store.Read(func(b *exportdoc.Book) {
		out.Exporter = b.Exporter
		for _, sh := range b.Shipments {
			p := exportdoc.Build(b.Exporter, sh)
			sum := shipmentSummary{ID: sh.ID, Invoice: sh.InvoiceNo, Buyer: sh.Buyer.Name, Errors: p.Errors("")}
			sum.Warnings = len(p.Issues) - sum.Errors
			out.Shipments = append(out.Shipments, sum)
		}
	})
	return out
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.state())
}

func (s *Server) handlePutExporter(w http.ResponseWriter, r *http.Request) {
	var in exportdoc.Exporter
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *exportdoc.Book) error {
		b.Exporter = in
		b.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.state())
}

// pack builds the pack for ?id=, or reports that there is no such shipment.
func (s *Server) pack(r *http.Request) (exportdoc.Pack, bool) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	var p exportdoc.Pack
	found := false
	s.store.Read(func(b *exportdoc.Book) {
		if sh, ok := b.Find(id); ok {
			p, found = exportdoc.Build(b.Exporter, sh), true
		}
	})
	return p, found
}

func (s *Server) handleGetShipment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.pack(r)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no shipment with that id"))
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handlePutShipment(w http.ResponseWriter, r *http.Request) {
	var in exportdoc.Shipment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var p exportdoc.Pack
	if err := s.store.Write(func(b *exportdoc.Book) error {
		saved, err := b.Put(in)
		if err != nil {
			return err
		}
		p = exportdoc.Build(b.Exporter, saved)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteShipment(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(b *exportdoc.Book) error {
		if !b.Remove(id) {
			return fmt.Errorf("no shipment with id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, s.state())
}

// handleSample loads the worked example. It fills the exporter's details only
// if none have been entered, so it never overwrites a real IEC or GSTIN.
func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(b *exportdoc.Book) error {
		if b.Exporter == (exportdoc.Exporter{}) {
			b.Exporter = exportdoc.SampleExporter()
		}
		_, err := b.Put(exportdoc.SampleShipment())
		return err
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.state())
}

func (s *Server) handleDoc(w http.ResponseWriter, r *http.Request) {
	p, ok := s.pack(r)
	if !ok {
		http.Error(w, "No shipment with that id.", http.StatusNotFound)
		return
	}
	var buf bytes.Buffer
	if err := exportdoc.Render(&buf, p, r.PathValue("kind")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func (s *Server) handlePackingCSV(w http.ResponseWriter, r *http.Request) {
	p, ok := s.pack(r)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no shipment with that id"))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="packing-list.csv"`)
	_ = writePackingCSV(w, p)
}

// writePackingCSV writes one row per carton run, for a forwarder or buyer
// who wants the packing list as a spreadsheet.
func writePackingCSV(w io.Writer, p exportdoc.Pack) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"carton_from", "carton_to", "cartons", "style", "colour", "sizes_per_carton", "pcs_per_carton", "total_pcs", "net_kg_per_carton", "gross_kg_per_carton", "total_net_kg", "total_gross_kg", "length_cm", "width_cm", "height_cm"})
	kg := func(g int64) string { return exportdoc.FormatDecimal(g, exportdoc.WeightPlaces, false) }
	for _, c := range p.Cartons {
		var sizes []string
		for _, sz := range c.Sizes {
			sizes = append(sizes, fmt.Sprintf("%s:%d", sz.Size, sz.Qty))
		}
		_ = cw.Write([]string{
			fmt.Sprint(c.From), fmt.Sprint(c.To), fmt.Sprint(c.Count), csvSafe(c.StyleNo), csvSafe(c.Colour),
			csvSafe(strings.Join(sizes, " ")), fmt.Sprint(c.PcsPerCarton), fmt.Sprint(c.TotalPcs),
			kg(c.NetGrams), kg(c.GrossGrams), kg(c.TotalNet), kg(c.TotalGross),
			fmt.Sprint(c.LengthCm), fmt.Sprint(c.WidthCm), fmt.Sprint(c.HeightCm),
		})
	}
	cw.Flush()
	return cw.Error()
}

// csvSafe stops a spreadsheet from executing a cell typed as a formula.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

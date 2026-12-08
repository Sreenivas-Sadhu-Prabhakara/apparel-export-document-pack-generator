package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/apparel-export-document-pack-generator/internal/exportdoc"
)

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(store, ui))
	t.Cleanup(srv.Close)
	return srv, path
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestServerFlow(t *testing.T) {
	srv, path := newTestServer(t)

	code, body := do(t, srv, "GET", "/", "")
	if code != 200 || !strings.Contains(body, "<title>Apparel Export Document Pack Generator") {
		t.Fatalf("index: %d", code)
	}
	code, body = do(t, srv, "GET", "/api/state", "")
	var st stateResponse
	if code != 200 || json.Unmarshal([]byte(body), &st) != nil || len(st.Shipments) != 0 || len(st.Incoterms) != 11 {
		t.Fatalf("empty state: %d %s", code, body)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("reading must not create the data file")
	}

	code, body = do(t, srv, "POST", "/api/sample", "")
	if code != 200 || json.Unmarshal([]byte(body), &st) != nil || len(st.Shipments) != 1 || st.Shipments[0].Errors != 0 {
		t.Fatalf("sample: %d %s", code, body)
	}
	if st.Exporter.GSTIN != "33ABCDE1234F1Z7" {
		t.Error("sample exporter not filled into a blank book")
	}

	code, body = do(t, srv, "GET", "/api/shipment?id=example-1", "")
	var p exportdoc.Pack
	if code != 200 || json.Unmarshal([]byte(body), &p) != nil || p.Totals.InvoiceMinor != 906000 {
		t.Fatalf("get shipment: %d %s", code, body)
	}

	// Short-pack a carton run and save: the pack comes back with the error.
	p.Shipment.Cartons[1].To = 31
	raw, _ := json.Marshal(p.Shipment)
	code, body = do(t, srv, "PUT", "/api/shipment", string(raw))
	if code != 200 || !strings.Contains(body, "invoiced 600 pieces but 550 are packed") {
		t.Fatalf("put shipment: %d %s", code, body)
	}

	code, body = do(t, srv, "GET", "/doc/packing?id=example-1", "")
	if code != 200 || !strings.Contains(body, "DRAFT") || !strings.Contains(body, "Packing List") {
		t.Fatalf("packing doc: %d", code)
	}
	code, body = do(t, srv, "GET", "/doc/invoice?id=example-1", "")
	if code != 200 || !strings.Contains(body, exportdoc.EndorseLUT) {
		t.Fatalf("invoice doc: %d", code)
	}
	if code, _ = do(t, srv, "GET", "/doc/waybill?id=example-1", ""); code != 404 {
		t.Errorf("unknown doc: %d", code)
	}
	if code, _ = do(t, srv, "GET", "/doc/invoice?id=nope", ""); code != 404 {
		t.Errorf("unknown shipment doc: %d", code)
	}

	code, body = do(t, srv, "GET", "/api/packing-list.csv?id=example-1", "")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if code != 200 || len(lines) != 3 || !strings.HasPrefix(lines[1], "1,20,20,TS-101,Navy,S:10 M:20 L:20 XL:10,60,1200,10.800,11.600,216.000,232.000,60,40,30") {
		t.Fatalf("csv: %d\n%s", code, body)
	}

	// The data file is on disk, owner-only, and reopens to the same book.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(b *exportdoc.Book) {
		if sh, ok := b.Find("example-1"); !ok || sh.Cartons[1].To != 31 {
			t.Error("saved edit not reloaded")
		}
	})

	if code, _ = do(t, srv, "DELETE", "/api/shipment?id=example-1", ""); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if code, _ = do(t, srv, "DELETE", "/api/shipment?id=example-1", ""); code != 404 {
		t.Errorf("second delete: %d", code)
	}
}

func TestServerRefusals(t *testing.T) {
	srv, _ := newTestServer(t)
	cases := []struct{ method, path, body string }{
		{"PUT", "/api/shipment", `{"id":"a","currency":"XYZ"}`},
		{"PUT", "/api/shipment", `{"id":""}`},
		{"PUT", "/api/shipment", `{"id":"a","unknownField":1}`},
		{"PUT", "/api/shipment", `not json`},
		{"PUT", "/api/exporter", `{"name":1}`},
	}
	for _, c := range cases {
		if code, body := do(t, srv, c.method, c.path, c.body); code != 400 {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, code, body)
		}
	}
	if code, _ := do(t, srv, "GET", "/api/shipment?id=missing", ""); code != 404 {
		t.Errorf("missing shipment: %d", code)
	}

	req, _ := http.NewRequest("POST", srv.URL+"/api/sample", nil)
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("cross-origin write: %d", resp.StatusCode)
	}
}

func TestSampleKeepsRealExporter(t *testing.T) {
	srv, _ := newTestServer(t)
	if code, _ := do(t, srv, "PUT", "/api/exporter", `{"name":"My Real Firm","gstin":"27AAPFU0939F1ZV"}`); code != 200 {
		t.Fatal("put exporter")
	}
	_, body := do(t, srv, "POST", "/api/sample", "")
	var st stateResponse
	_ = json.Unmarshal([]byte(body), &st)
	if st.Exporter.Name != "My Real Firm" || st.Exporter.GSTIN != "27AAPFU0939F1ZV" {
		t.Errorf("sample overwrote the exporter: %+v", st.Exporter)
	}
}

func TestStoreFailedWriteLeavesMemory(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(b *exportdoc.Book) error { _, err := b.Put(exportdoc.SampleShipment()); return err }); err != nil {
		t.Fatal(err)
	}
	// A refused edit must not leak into memory.
	_ = store.Write(func(b *exportdoc.Book) error {
		b.Shipments[0].InvoiceNo = "CHANGED"
		_, err := b.Put(exportdoc.Shipment{})
		return err
	})
	store.Read(func(b *exportdoc.Book) {
		if b.Shipments[0].InvoiceNo == "CHANGED" {
			t.Error("a refused write changed memory")
		}
	})
}

func TestOpenStoreBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("corrupt file accepted")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Errorf("empty file: %v", err)
	}
}

func TestCSVSafe(t *testing.T) {
	if csvSafe("=HYPERLINK(1)") != "'=HYPERLINK(1)" || csvSafe("TS-101") != "TS-101" || csvSafe("") != "" {
		t.Error("csvSafe")
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/handicraft-gst-invoice-e-way-bill/internal/gst"
)

var fixed = time.Date(2026, 12, 29, 11, 0, 0, 0, gst.IST)

func server(t *testing.T, path string) *Server {
	t.Helper()
	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return NewServer(st, ui, func() time.Time { return fixed })
}

func call(t *testing.T, s *Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// The whole round: settings, confirmations, an invoice, a restart.
func TestInvoiceRoundTripSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	s := server(t, path)
	seller := "29AAAPL1234C1Z"
	for _, c := range "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		if gst.GSTINChecksumOK(seller + string(c)) {
			seller += string(c)
			break
		}
	}
	code, out := call(t, s, "PUT", "/api/profile", map[string]string{"name": "Kala Crafts", "addr": "1 MG Road, Bengaluru", "gstin": seller, "maxAato": "2,00,00,000", "prevAato": "1,50,00,000"})
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	// Trap 25 round trip: the figures the page is given read back unchanged.
	_, st := call(t, s, "GET", "/api/state", nil)
	text := st["paramsText"].(map[string]any)
	back := map[string]string{}
	for k, v := range text {
		back[k] = v.(string)
	}
	if code, out := call(t, s, "PUT", "/api/params", back); code != 200 {
		t.Fatalf("the settings as shown must save back as they are: %v", out)
	}
	if code, _ := call(t, s, "PUT", "/api/params", map[string]string{"ewbAbove": "50,00,0"}); code != 400 {
		t.Fatal("a misplaced comma must be refused")
	}
	line := map[string]string{"desc": "Carved rosewood elephant", "hsn": "4420", "qty": "4", "unit": "pcs", "price": "2,500", "row": "h13-05"}
	inv := map[string]any{"number": "KC/001", "date": "2026-12-28", "kind": "domestic", "sellerGstin": seller,
		"sellerName": "Kala Crafts", "sellerAddr": "1 MG Road", "buyer": map[string]any{"name": "Walk-in", "addr": "Mysuru", "state": 29},
		"lines": []any{line}}
	code, out = call(t, s, "POST", "/api/invoice", inv)
	if code != 400 || !strings.Contains(out["error"].(string), "not been confirmed") {
		t.Fatalf("issue must be blocked until figures are confirmed: %v", out)
	}
	call(t, s, "POST", "/api/params/confirm", map[string]string{"note": "CBIC site 29 Dec 2026"})
	if code, out := call(t, s, "POST", "/api/rows/confirm", map[string]string{"id": "h13-05", "note": "Gazette G.S.R. 654(E)"}); code != 200 {
		t.Fatal(out)
	}
	code, out = call(t, s, "POST", "/api/invoice", inv)
	if code != 200 {
		t.Fatalf("%v", out)
	}
	// Restart from the file.
	s = server(t, path)
	_, st = call(t, s, "GET", "/api/state", nil)
	reg := st["register"].([]any)
	if len(reg) != 1 {
		t.Fatalf("register after restart: %v", reg)
	}
	doc := reg[0].(map[string]any)
	// 4 × 2,500 = 10,000; 2.5% + 2.5% = 500; total 10,500.00 = 1050000 paise.
	if doc["total"].(float64) != 10_500_00 || doc["status"] != "valid" {
		t.Fatalf("%v", doc)
	}
	_, next := call(t, s, "GET", "/api/next?kind=invoice&prefix=KC/", nil)
	if next["number"] != "KC/002" {
		t.Fatalf("next number %v", next)
	}
}

func TestCrossSiteWriteRefused(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "d.json"))
	r := httptest.NewRequest("POST", "/api/cancel", strings.NewReader(`{"id":"E00001","reason":"x"}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

// Trap 23: a damaged file is refused, never opened as an empty register.
func TestDamagedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"empty": "", "null": "null", "cut": `{"entries":[{"id":"E1"`, "orphan": `{"entries":[{"id":"E00002","kind":"cancel","ref":"E00001"}]}`} {
		p := filepath.Join(dir, name+".json")
		os.WriteFile(p, []byte(body), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s: a damaged file opened", name)
		}
	}
	if _, err := OpenStore(filepath.Join(dir, "missing.json")); err != nil {
		t.Fatal("a missing file is a new register")
	}
}

// A refused write leaves the file as it was.
func TestFailedWriteChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	s := server(t, path)
	call(t, s, "PUT", "/api/profile", map[string]string{"name": "A"})
	before, _ := os.ReadFile(path)
	if code, _ := call(t, s, "POST", "/api/cancel", map[string]string{"id": "E00009", "reason": "test"}); code != 400 {
		t.Fatal(code)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("a refused write changed the file")
	}
}

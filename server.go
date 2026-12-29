package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/handicraft-gst-invoice-e-way-bill/internal/gst"
)

const maxBodyBytes = 1 << 20

// Server is the local web interface and its JSON API over one Store. Every
// rule is worked out in package gst; the page only draws the answers.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is the clock, so tests can fix it.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/next", s.handleNext)
	s.mux.HandleFunc("GET /api/lookup", s.handleLookup)
	s.mux.HandleFunc("POST /api/invoice/preview", s.handleInvoicePreview)
	s.mux.HandleFunc("POST /api/invoice", s.handleInvoice)
	s.mux.HandleFunc("POST /api/challan/preview", s.handleChallanPreview)
	s.mux.HandleFunc("POST /api/challan", s.handleChallan)
	s.mux.HandleFunc("POST /api/cancel", s.handleCancel)
	s.mux.HandleFunc("POST /api/irn", s.handleIRN)
	s.mux.HandleFunc("POST /api/ewb/preview", s.handleEWBPreview)
	s.mux.HandleFunc("POST /api/ewb", s.handleEWB)
	s.mux.HandleFunc("POST /api/arrived", s.handleArrived)
	s.mux.HandleFunc("POST /api/return", s.handleReturn)
	s.mux.HandleFunc("PUT /api/profile", s.handleProfile)
	s.mux.HandleFunc("PUT /api/params", s.handleParams)
	s.mux.HandleFunc("POST /api/params/confirm", s.handleConfirmParams)
	s.mux.HandleFunc("POST /api/rows", s.handleAddRow)
	s.mux.HandleFunc("POST /api/rows/confirm", s.handleConfirmRow)
	s.mux.HandleFunc("POST /api/rows/end", s.handleEndRow)
	s.mux.HandleFunc("PUT /api/state-limits", s.handleStateLimits)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Another site open in the same browser must not write to this
		// register: JSON only (which forces a CORS preflight), never cross-site.
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mt != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, http.StatusForbidden, errors.New("writes are accepted only as JSON from this tool's own page"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

type option struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type rowView struct {
	gst.Row
	Confirmed *gst.Confirmation `json:"confirmed"`
	Uses      []string          `json:"uses"`
	RateText  string            `json:"rateText"`
}

type stateResponse struct {
	Now             time.Time         `json:"now"`
	Today           string            `json:"today"`
	FY              string            `json:"fy"`
	DataFile        string            `json:"dataFile"`
	Profile         profileText       `json:"profile"`
	Params          gst.Params        `json:"params"`
	ParamsText      map[string]string `json:"paramsText"`
	Defaults        gst.Params        `json:"defaults"`
	Sources         []gst.Source      `json:"sources"`
	ParamsConfirmed *gst.Confirmation `json:"paramsConfirmed"`
	Rows            []rowView         `json:"rows"`
	StateLimits     []stateLimitText  `json:"stateLimits"`
	States          []option          `json:"states"`
	Kinds           []option          `json:"kinds"`
	Purposes        []option          `json:"purposes"`
	Register        []gst.DocView     `json:"register"`
	Modes           []string          `json:"modes"`
}

func options(m map[string]string, order []string) []option {
	out := []option{}
	for _, k := range order {
		out = append(out, option{k, m[k]})
	}
	return out
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	today := now.In(gst.IST).Format("2006-01-02")
	out := stateResponse{Now: now, Today: today, FY: gst.FY(today), DataFile: s.store.Path(),
		Defaults: gst.DefaultParams(), Sources: gst.Sources, Modes: []string{"road", "rail", "air", "ship"},
		Kinds:    options(gst.KindNames(), []string{gst.KindDomestic, gst.KindExportLUT, gst.KindExportIGST, gst.KindSEZLUT, gst.KindSEZIGST}),
		Purposes: options(gst.PurposeNames(), []string{gst.PurposeExhibition, gst.PurposeJobWork, gst.PurposeOwnUse})}
	codes := make([]int, 0, len(gst.States))
	for c := range gst.States {
		if c != 99 && c != 97 {
			codes = append(codes, c)
		}
	}
	sort.Ints(codes)
	for _, c := range codes {
		out.States = append(out.States, option{fmt.Sprint(c), fmt.Sprintf("%02d %s", c, gst.States[c])})
	}
	s.store.Read(func(b *gst.Book) {
		out.Profile = toProfileText(b.Profile)
		out.Params, out.ParamsConfirmed = b.Params, b.ParamsConfirmed
		out.ParamsText = paramsText(b.Params)
		for _, row := range b.Rows() {
			v := rowView{Row: row, Uses: b.RowUses(row.ID), RateText: row.Rate.String()}
			if c, ok := b.RowConfirmed[row.ID]; ok {
				v.Confirmed = &c
			}
			if v.Uses == nil {
				v.Uses = []string{}
			}
			out.Rows = append(out.Rows, v)
		}
		out.StateLimits = []stateLimitText{}
		for _, l := range b.StateLimits {
			out.StateLimits = append(out.StateLimits, stateLimitText{l.State, l.LimitPaise.String(), l.Source})
		}
		out.Register = b.Register(now)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleNext(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind != gst.EInvoice && kind != gst.EChallan {
		writeError(w, http.StatusBadRequest, errors.New("kind must be invoice or challan"))
		return
	}
	day := q.Get("date")
	if gst.FY(day) == "" {
		day = s.now().In(gst.IST).Format("2006-01-02")
	}
	var next string
	s.store.Read(func(b *gst.Book) {
		g, _, _ := gst.CheckGSTIN(b.Profile.GSTIN)
		next = b.NextNumber(kind, g, gst.FY(day), q.Get("prefix"))
	})
	writeJSON(w, http.StatusOK, map[string]string{"number": next, "fy": gst.FY(day)})
}

// handleLookup lists the rows that fit an HSN on a date, as invoices see them.
func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	day := q.Get("day")
	if gst.FY(day) == "" {
		day = s.now().In(gst.IST).Format("2006-01-02")
	}
	out := struct {
		HSN   string          `json:"hsn"`
		Day   string          `json:"day"`
		Fit   []gst.Candidate `json:"fit"`
		Dated []gst.Row       `json:"dated"`
	}{HSN: gst.MatchKey(q.Get("hsn")), Day: day}
	s.store.Read(func(b *gst.Book) { out.Fit, out.Dated = gst.Lookup(out.HSN, day, b.Rows(), b.RowConfirmed) })
	if out.Fit == nil {
		out.Fit = []gst.Candidate{}
	}
	if out.Dated == nil {
		out.Dated = []gst.Row{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleInvoicePreview(w http.ResponseWriter, r *http.Request) {
	var in gst.InvoiceInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out gst.Invoice
	s.store.Read(func(b *gst.Book) { out = gst.MakeInvoice(in, b.Env(s.now())) })
	writeJSON(w, http.StatusOK, out)
}

type issued struct {
	Entry    gst.Entry `json:"entry"`
	Warnings []string  `json:"warnings"`
}

func (s *Server) handleInvoice(w http.ResponseWriter, r *http.Request) {
	var in gst.InvoiceInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, out.Warnings, err = b.IssueInvoice(in, s.now())
		return err
	})
	reply(w, out, err)
}

func (s *Server) handleChallanPreview(w http.ResponseWriter, r *http.Request) {
	var in gst.ChallanInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out gst.Challan
	s.store.Read(func(b *gst.Book) { out = gst.MakeChallan(in, b.Env(s.now())) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleChallan(w http.ResponseWriter, r *http.Request) {
	var in gst.ChallanInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, out.Warnings, err = b.IssueChallan(in, s.now())
		return err
	})
	reply(w, out, err)
}

type refRequest struct {
	ID      string `json:"id"`
	Reason  string `json:"reason"`
	IRN     string `json:"irn"`
	AckNo   string `json:"ackNo"`
	AckDate string `json:"ackDate"`
	At      string `json:"at"`
	On      string `json:"on"`
	AllBack bool   `json:"allBack"`
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var in refRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, err = b.Cancel(in.ID, in.Reason, s.now())
		return err
	})
	reply(w, out, err)
}

func (s *Server) handleIRN(w http.ResponseWriter, r *http.Request) {
	var in refRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, out.Warnings, err = b.RecordIRN(in.ID, in.IRN, in.AckNo, in.AckDate, s.now())
		return err
	})
	reply(w, out, err)
}

// handleEWBPreview works out the validity a bill would get if generated now
// (or at the time given) for the distance and mode typed.
func (s *Server) handleEWBPreview(w http.ResponseWriter, r *http.Request) {
	var in gst.EWBInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := s.now()
	if strings.TrimSpace(in.GeneratedAt) == "" {
		in.GeneratedAt = now.In(gst.IST).Format("2006-01-02 15:04")
	}
	in.Number = "000000000000" // a preview has no number yet
	var out gst.EWBStatus
	var err error
	s.store.Read(func(b *gst.Book) {
		var date string
		for _, v := range b.Register(now) {
			if v.Entry.ID == in.Doc {
				date = v.Date
			}
		}
		if date == "" {
			err = fmt.Errorf("%q is not a document in the register", in.Doc)
			return
		}
		var e gst.EWB
		if e, err = gst.CheckEWB(in, date, b.Params, now.Add(time.Minute)); err == nil {
			e.Number = ""
			out = gst.StatusOf(e, time.Time{}, now)
		}
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEWB(w http.ResponseWriter, r *http.Request) {
	var in gst.EWBInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, err = b.RecordEWB(in, s.now())
		return err
	})
	reply(w, out, err)
}

func (s *Server) handleArrived(w http.ResponseWriter, r *http.Request) {
	var in refRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, err = b.RecordArrived(in.ID, in.At, s.now())
		return err
	})
	reply(w, out, err)
}

func (s *Server) handleReturn(w http.ResponseWriter, r *http.Request) {
	var in refRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out issued
	err := s.store.Write(func(b *gst.Book) (err error) {
		out.Entry, err = b.RecordReturn(in.ID, in.On, in.Reason, in.AllBack, s.now())
		return err
	})
	reply(w, out, err)
}

// profileText carries the turnovers as typed rupee text both ways, so what
// the page shows reads back through the same parser.
type profileText struct {
	Name     string `json:"name"`
	Addr     string `json:"addr"`
	GSTIN    string `json:"gstin"`
	MaxAATO  string `json:"maxAato"`
	PrevAATO string `json:"prevAato"`
}

func toProfileText(p gst.Profile) profileText {
	t := profileText{Name: p.Name, Addr: p.Addr, GSTIN: p.GSTIN}
	if p.MaxAATO != nil {
		t.MaxAATO = p.MaxAATO.String()
	}
	if p.PrevAATO != nil {
		t.PrevAATO = p.PrevAATO.String()
	}
	return t
}

func optionalRupees(label, raw string) (*gst.Paise, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	p, err := gst.ParseRupees(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", label, err)
	}
	return &p, nil
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	var in profileText
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p := gst.Profile{Name: strings.TrimSpace(in.Name), Addr: strings.TrimSpace(in.Addr)}
	var err error
	if strings.TrimSpace(in.GSTIN) != "" {
		g, _, e := gst.CheckGSTIN(in.GSTIN)
		if e != nil || g == gst.URP {
			writeError(w, http.StatusBadRequest, fmt.Errorf("your GSTIN: %v", e))
			return
		}
		p.GSTIN = g
	}
	if p.MaxAATO, err = optionalRupees("highest turnover", in.MaxAATO); err == nil {
		p.PrevAATO, err = optionalRupees("last year's turnover", in.PrevAATO)
	}
	if err == nil && p.MaxAATO != nil && p.PrevAATO != nil && *p.PrevAATO > *p.MaxAATO {
		err = errors.New("last year's turnover cannot be above the highest turnover in any year from 2017-18")
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = s.store.Write(func(b *gst.Book) error { b.Profile = p; return nil })
	reply(w, toProfileText(p), err)
}

var moneyParams = []string{"eInvoiceAbove", "lateReportFrom", "hsnSplitAbove", "b2cDetailsFrom", "ewbAbove"}

func paramsText(p gst.Params) map[string]string {
	raw, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	out := map[string]string{}
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	for _, k := range moneyParams {
		var n float64
		n, _ = m[k].(float64)
		out[k] = gst.Paise(int64(n)).String()
	}
	return out
}

// handleParams takes every figure as text: money through ParseRupees, the
// rest as whole numbers, so nothing is guessed from a stray comma.
func (s *Server) handleParams(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	known := paramsText(gst.DefaultParams())
	fields := map[string]any{}
	for k, v := range in {
		if _, ok := known[k]; !ok {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a setting", k))
			return
		}
		isMoney := false
		for _, m := range moneyParams {
			isMoney = isMoney || m == k
		}
		if isMoney {
			p, err := gst.ParseRupees(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %v", k, err))
				return
			}
			fields[k] = int64(p)
			continue
		}
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err != nil || fmt.Sprint(n) != strings.TrimSpace(v) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %q is not a whole number", k, v))
			return
		}
		fields[k] = n
	}
	err := s.store.Write(func(b *gst.Book) error {
		p := b.Params
		raw, _ := json.Marshal(fields)
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return b.SetParams(p)
	})
	reply(w, map[string]bool{"ok": true}, err)
}

type noteRequest struct {
	ID   string `json:"id"`
	Note string `json:"note"`
	Last string `json:"last"`
}

func (s *Server) handleConfirmParams(w http.ResponseWriter, r *http.Request) {
	var in noteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len([]rune(strings.TrimSpace(in.Note))) < 4 {
		writeError(w, http.StatusBadRequest, errors.New("say what you checked the figures against, and when"))
		return
	}
	c := gst.Confirmation{On: s.now().In(gst.IST).Format("2006-01-02"), Note: strings.TrimSpace(in.Note)}
	err := s.store.Write(func(b *gst.Book) error { b.ParamsConfirmed = &c; return nil })
	reply(w, c, err)
}

func (s *Server) handleConfirmRow(w http.ResponseWriter, r *http.Request) {
	var in noteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err := s.store.Write(func(b *gst.Book) error { return b.ConfirmRow(in.ID, in.Note, s.now()) })
	reply(w, map[string]bool{"ok": true}, err)
}

func (s *Server) handleEndRow(w http.ResponseWriter, r *http.Request) {
	var in noteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var uses []string
	err := s.store.Write(func(b *gst.Book) (err error) {
		uses, err = b.EndOwnRow(in.ID, in.Last, s.now())
		return err
	})
	if uses == nil {
		uses = []string{}
	}
	reply(w, map[string][]string{"uses": uses}, err)
}

type rowRequest struct {
	HSN          string `json:"hsn"`
	Goods        string `json:"goods"`
	Rate         string `json:"rate"`
	Exempt       bool   `json:"exempt"`
	Condition    string `json:"condition"`
	Notification string `json:"notification"`
	Serial       string `json:"serial"`
	From         string `json:"from"`
	To           string `json:"to"`
	Source       string `json:"source"`
}

func (s *Server) handleAddRow(w http.ResponseWriter, r *http.Request) {
	var in rowRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	row := gst.Row{Goods: strings.TrimSpace(in.Goods), Exempt: in.Exempt, Condition: strings.TrimSpace(in.Condition),
		Notification: strings.TrimSpace(in.Notification), Serial: strings.TrimSpace(in.Serial),
		From: strings.TrimSpace(in.From), To: strings.TrimSpace(in.To), Source: strings.TrimSpace(in.Source)}
	for _, h := range strings.FieldsFunc(in.HSN, func(r rune) bool { return r == ',' || r == ';' }) {
		if h = strings.TrimSpace(h); h != "" {
			row.HSN = append(row.HSN, h)
		}
	}
	if !in.Exempt {
		rate, err := gst.ParseRate(in.Rate)
		if err != nil || strings.TrimSpace(in.Rate) == "" {
			writeError(w, http.StatusBadRequest, errors.New("type the rate, for example 5 or 18, or tick exempt"))
			return
		}
		row.Rate = rate
	}
	var out gst.Row
	err := s.store.Write(func(b *gst.Book) (err error) {
		out, err = b.AddOwnRow(row)
		return err
	})
	reply(w, out, err)
}

type stateLimitText struct {
	State  int    `json:"state"`
	Limit  string `json:"limit"`
	Source string `json:"source"`
}

func (s *Server) handleStateLimits(w http.ResponseWriter, r *http.Request) {
	var in []stateLimitText
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	limits := []gst.StateLimit{}
	seen := map[int]bool{}
	for _, t := range in {
		p, err := gst.ParseRupees(t.Limit)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("limit for State %02d: %v", t.State, err))
			return
		}
		l := gst.StateLimit{State: t.State, LimitPaise: p, Source: strings.TrimSpace(t.Source)}
		if err := gst.CheckStateLimit(l); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if seen[l.State] {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s is listed twice", gst.States[l.State]))
			return
		}
		seen[l.State] = true
		limits = append(limits, l)
	}
	err := s.store.Write(func(b *gst.Book) error { b.StateLimits = limits; return nil })
	reply(w, map[string]bool{"ok": true}, err)
}

func reply(w http.ResponseWriter, out any, err error) {
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeBody(r *http.Request, target any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil { // never an empty 200 the page would read as success
		status, raw = http.StatusInternalServerError, []byte(`{"error":"the tool could not encode its answer"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

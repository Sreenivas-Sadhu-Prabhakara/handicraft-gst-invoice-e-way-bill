package gst

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Book is everything the tool stores. The register (Entries) is append-only:
// there is no edit and no delete. A wrong invoice is cancelled by a new
// entry that names it and says why; the cancelled invoice stays visible and
// its number is never used again. Statuses are worked out by replaying the
// entries, never stored, so an entry typed late lands where it belongs.
type Book struct {
	Profile         Profile                 `json:"profile"`
	Params          Params                  `json:"params"`
	ParamsConfirmed *Confirmation           `json:"paramsConfirmed"`
	RowConfirmed    map[string]Confirmation `json:"rowConfirmed"`
	OwnRows         []Row                   `json:"ownRows"`
	StateLimits     []StateLimit            `json:"stateLimits"`
	Entries         []Entry                 `json:"entries"`
	Seq             int                     `json:"seq"`
}

// Entry kinds.
const (
	EInvoice = "invoice"
	EChallan = "challan"
	ECancel  = "cancel"
	EIRN     = "irn"
	EEWB     = "ewb"
	EArrived = "arrived"
	EReturn  = "return"
)

// Entry is one line of the register. RecordedAt is when it was typed into
// this tool; the dates inside (invoice date, generated at, returned on) are
// what the operator says happened, and are kept apart from it on purpose.
type Entry struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	RecordedAt time.Time `json:"recordedAt"`
	Ref        string    `json:"ref,omitempty"` // the document this entry is about
	Invoice    *Invoice  `json:"invoice,omitempty"`
	Challan    *Challan  `json:"challan,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	IRN        string    `json:"irn,omitempty"`
	AckNo      string    `json:"ackNo,omitempty"`
	AckDate    string    `json:"ackDate,omitempty"`
	EWB        *EWB      `json:"ewb,omitempty"`
	At         time.Time `json:"at,omitzero"`  // arrived at
	On         string    `json:"on,omitempty"` // returned on
	AllBack    bool      `json:"allBack,omitempty"`
}

// New is an empty book with the default settings.
func New() *Book {
	b := &Book{Params: DefaultParams()}
	b.Normalise()
	return b
}

// Normalise fills what an older or hand-made file may lack.
func (b *Book) Normalise() {
	if b.Params == (Params{}) {
		b.Params = DefaultParams()
	}
	if b.RowConfirmed == nil {
		b.RowConfirmed = map[string]Confirmation{}
	}
	if b.OwnRows == nil {
		b.OwnRows = []Row{}
	}
	if b.StateLimits == nil {
		b.StateLimits = []StateLimit{}
	}
	if b.Entries == nil {
		b.Entries = []Entry{}
	}
}

// Check refuses a book whose contents the arithmetic cannot trust, so a
// damaged file is reported at start-up rather than read as something else.
func (b *Book) Check() error {
	if err := b.Params.Validate(); err != nil {
		return fmt.Errorf("settings: %v", err)
	}
	seen := map[string]bool{}
	for i, e := range b.Entries {
		if e.ID == "" || seen[e.ID] {
			return fmt.Errorf("entry %d has a missing or repeated id %q", i+1, e.ID)
		}
		// A counter behind its entries would hand out an id already used on the next write.
		if n, err := strconv.Atoi(strings.TrimPrefix(e.ID, "E")); err != nil || n > b.Seq {
			return fmt.Errorf("entry %s is numbered past the file's entry counter (%d)", e.ID, b.Seq)
		}
		seen[e.ID] = true
		switch e.Kind {
		case EInvoice:
			if e.Invoice == nil {
				return fmt.Errorf("entry %s is an invoice with no invoice in it", e.ID)
			}
		case EChallan:
			if e.Challan == nil {
				return fmt.Errorf("entry %s is a challan with no challan in it", e.ID)
			}
		case EEWB:
			if e.EWB == nil || e.EWB.Rules.KmPerDay < 1 || e.EWB.Rules.ODCKmPerDay < 1 {
				return fmt.Errorf("entry %s is an e-way bill without its clock figures", e.ID)
			}
		case ECancel, EIRN, EArrived, EReturn:
			if !seen[e.Ref] {
				return fmt.Errorf("entry %s refers to %q, which is not an earlier entry", e.ID, e.Ref)
			}
		default:
			return fmt.Errorf("entry %s has an unknown kind %q", e.ID, e.Kind)
		}
	}
	return nil
}

// Rows is the whole table: the seeded rows and the operator's own.
func (b *Book) Rows() []Row { return append(SeedRows(), b.OwnRows...) }

// Env is the context documents are worked out in at now.
func (b *Book) Env(now time.Time) Env {
	return Env{Profile: b.Profile, Params: b.Params, ParamsConfirmed: b.ParamsConfirmed != nil,
		Rows: b.Rows(), Confirmed: b.RowConfirmed, Limits: b.StateLimits, Now: now}
}

func (b *Book) add(e Entry, now time.Time) Entry {
	b.Seq++
	e.ID = fmt.Sprintf("E%05d", b.Seq)
	e.RecordedAt = now
	b.Entries = append(b.Entries, e)
	return e
}

func (b *Book) entry(id string) *Entry {
	for i := range b.Entries {
		if b.Entries[i].ID == id {
			return &b.Entries[i]
		}
	}
	return nil
}

func (b *Book) cancelled(id string) *Entry {
	for i := range b.Entries {
		if b.Entries[i].Kind == ECancel && b.Entries[i].Ref == id {
			return &b.Entries[i]
		}
	}
	return nil
}

// series is the registration and year a number must be unique in.
func docKey(e Entry) (gstin, fy, number, date string, ok bool) {
	switch {
	case e.Invoice != nil:
		return e.Invoice.SellerGSTIN, e.Invoice.FY, e.Invoice.Number, e.Invoice.Date, true
	case e.Challan != nil:
		return e.Challan.FromGSTIN, e.Challan.FY, e.Challan.Number, e.Challan.Date, true
	}
	return "", "", "", "", false
}

// numberCheck refuses a number already used in the same registration, year
// and series (cancelled documents included: their numbers are spent), and
// warns of look-alikes such as INV/7 beside INV-7.
func (b *Book) numberCheck(kind, gstin, fy, number, date string) (warn []string, err error) {
	key := MatchKey(number)
	for _, e := range b.Entries {
		if e.Kind != kind {
			continue
		}
		g, f, n, d, _ := docKey(e)
		if g != gstin || f != fy {
			continue
		}
		switch {
		case strings.EqualFold(n, number):
			return nil, fmt.Errorf("number %s is already used in %s (entry %s, dated %s). Each number may be used once in a financial year, cancelled ones included", n, fy, e.ID, d)
		case MatchKey(n) == key:
			warn = append(warn, fmt.Sprintf("number %s looks like %s, already used (entry %s): be sure they are not the same document", number, n, e.ID))
		}
		if d > date {
			warn = append(warn, fmt.Sprintf("%s is dated %s, after this one's %s: numbers should run in date order", n, d, date))
		}
	}
	return warn, nil
}

var tailNum = regexp.MustCompile(`^(.*?)([0-9]+)$`)

// NextNumber proposes the next number in a series: the highest trailing
// number used with that prefix in the year, plus one, keeping its width.
func (b *Book) NextNumber(kind, gstin, fy, prefix string) string {
	best, width := 0, 1
	for _, e := range b.Entries {
		g, f, n, _, ok := docKey(e)
		if !ok || e.Kind != kind || g != gstin || f != fy {
			continue
		}
		m := tailNum.FindStringSubmatch(n)
		if m == nil || !strings.EqualFold(m[1], prefix) {
			continue
		}
		if v, _ := strconv.Atoi(m[2]); v > best {
			best, width = v, len(m[2])
		}
	}
	return fmt.Sprintf("%s%0*d", prefix, width, best+1)
}

// IssueInvoice works the invoice out again on the server's own data and
// appends it, or refuses with every reason.
func (b *Book) IssueInvoice(in InvoiceInput, now time.Time) (Entry, []string, error) {
	v := MakeInvoice(in, b.Env(now))
	if !v.Ready {
		return Entry{}, nil, errors.New(strings.Join(append(v.Errors, v.Draft...), "; "))
	}
	warn, err := b.numberCheck(EInvoice, v.SellerGSTIN, v.FY, v.Number, v.Date)
	if err != nil {
		return Entry{}, nil, err
	}
	v.Choices = nil
	return b.add(Entry{Kind: EInvoice, Invoice: &v}, now), warn, nil
}

// IssueChallan is IssueInvoice for a delivery challan.
func (b *Book) IssueChallan(in ChallanInput, now time.Time) (Entry, []string, error) {
	c := MakeChallan(in, b.Env(now))
	if !c.Ready {
		return Entry{}, nil, errors.New(strings.Join(append(c.Errors, c.Draft...), "; "))
	}
	warn, err := b.numberCheck(EChallan, c.FromGSTIN, c.FY, c.Number, c.Date)
	if err != nil {
		return Entry{}, nil, err
	}
	c.Choices = nil
	return b.add(Entry{Kind: EChallan, Challan: &c}, now), warn, nil
}

func (b *Book) liveDoc(id string) (*Entry, error) {
	d := b.entry(id)
	if d == nil || (d.Kind != EInvoice && d.Kind != EChallan) {
		return nil, fmt.Errorf("%q is not an invoice or challan in the register", id)
	}
	if c := b.cancelled(id); c != nil {
		return nil, fmt.Errorf("%s was cancelled (entry %s): nothing more can be recorded against it", id, c.ID)
	}
	return d, nil
}

// Cancel appends a cancellation. The document and its number stay.
func (b *Book) Cancel(id, reason string, now time.Time) (Entry, error) {
	if _, err := b.liveDoc(id); err != nil {
		return Entry{}, err
	}
	if len([]rune(strings.TrimSpace(reason))) < 4 {
		return Entry{}, errors.New("say why it is cancelled")
	}
	return b.add(Entry{Kind: ECancel, Ref: id, Reason: strings.TrimSpace(reason)}, now), nil
}

var irnRE = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// RecordIRN appends the IRN the IRP returned for an invoice.
func (b *Book) RecordIRN(id, irn, ack, ackDate string, now time.Time) (Entry, []string, error) {
	d, err := b.liveDoc(id)
	if err != nil {
		return Entry{}, nil, err
	}
	if d.Invoice == nil || d.Invoice.DocType == "Bill of supply" {
		return Entry{}, nil, errors.New("an IRN belongs to a tax invoice")
	}
	if v := b.view(*d, now); v.IRN != "" {
		return Entry{}, nil, fmt.Errorf("%s already has an IRN recorded", id)
	}
	irn = strings.TrimSpace(irn)
	if !irnRE.MatchString(irn) {
		return Entry{}, nil, fmt.Errorf("an IRN is 64 letters and digits (0-9, a-f); %q has %d characters. Copy it from the IRP", irn, len(irn))
	}
	if _, err := ParseDay(ackDate); err != nil || strings.TrimSpace(ack) == "" {
		return Entry{}, nil, errors.New("type the acknowledgement number and its date (YYYY-MM-DD) as the IRP gave them")
	}
	var warn []string
	if late := lateFor(b.Env(now), d.Invoice.Date); late != "" {
		warn = append(warn, late)
	}
	e := b.add(Entry{Kind: EIRN, Ref: id, IRN: strings.ToLower(irn), AckNo: strings.TrimSpace(ack), AckDate: ackDate}, now)
	return e, warn, nil
}

// RecordEWB appends an e-way bill generated on the portal for a document.
func (b *Book) RecordEWB(in EWBInput, now time.Time) (Entry, error) {
	d, err := b.liveDoc(in.Doc)
	if err != nil {
		return Entry{}, err
	}
	_, _, _, date, _ := docKey(*d)
	w, err := CheckEWB(in, date, b.Params, now)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range b.Entries {
		if e.Kind == EEWB && e.EWB.Number == w.Number {
			return Entry{}, fmt.Errorf("e-way bill %s is already recorded (entry %s)", w.Number, e.ID)
		}
	}
	return b.add(Entry{Kind: EEWB, Ref: in.Doc, EWB: &w}, now), nil
}

// RecordArrived marks the goods on an e-way bill as arrived.
func (b *Book) RecordArrived(ewbEntry, at string, now time.Time) (Entry, error) {
	e := b.entry(ewbEntry)
	if e == nil || e.Kind != EEWB {
		return Entry{}, fmt.Errorf("%q is not a recorded e-way bill", ewbEntry)
	}
	t, err := ParseIST(at)
	if err != nil {
		return Entry{}, err
	}
	if t.Before(e.EWB.GeneratedAt) || t.After(now.Add(5*time.Minute)) {
		return Entry{}, errors.New("the goods cannot arrive before the bill was generated, or in the future")
	}
	for _, x := range b.Entries {
		if x.Kind == EArrived && x.Ref == ewbEntry {
			return Entry{}, fmt.Errorf("arrival already recorded (entry %s)", x.ID)
		}
	}
	return b.add(Entry{Kind: EArrived, Ref: ewbEntry, At: t}, now), nil
}

// RecordReturn records goods back from a job worker or an exhibition.
func (b *Book) RecordReturn(id, on, note string, all bool, now time.Time) (Entry, error) {
	d, err := b.liveDoc(id)
	if err != nil {
		return Entry{}, err
	}
	if d.Challan == nil {
		return Entry{}, errors.New("goods come back against a challan")
	}
	if _, err := ParseDay(on); err != nil || on < d.Challan.Date || on > now.In(IST).Format("2006-01-02") {
		return Entry{}, fmt.Errorf("returned on %q must be YYYY-MM-DD, not before the challan date %s and not after today", on, d.Challan.Date)
	}
	if len([]rune(strings.TrimSpace(note))) < 2 {
		return Entry{}, errors.New("say what came back (items and quantities)")
	}
	if v := b.view(*d, now); v.BackOn != "" {
		return Entry{}, fmt.Errorf("every item was already recorded back on %s", v.BackOn)
	}
	return b.add(Entry{Kind: EReturn, Ref: id, On: on, Reason: strings.TrimSpace(note), AllBack: all}, now), nil
}

// DocView is a document with everything recorded against it, replayed.
type DocView struct {
	Entry     Entry       `json:"entry"`
	Number    string      `json:"number"`
	Date      string      `json:"date"`
	Title     string      `json:"title"`
	Total     Paise       `json:"total"`
	Status    string      `json:"status"` // valid, awaiting-irn, cancelled, open
	Cancelled *Entry      `json:"cancelled"`
	IRN       string      `json:"irn"`
	AckNo     string      `json:"ackNo"`
	AckDate   string      `json:"ackDate"`
	EWBs      []EWBStatus `json:"ewbs"`
	EWBIDs    []string    `json:"ewbIds"`
	Returns   []Entry     `json:"returns"`
	BackOn    string      `json:"backOn"`
	Clock     *JobClock   `json:"clock"`
}

func (b *Book) view(d Entry, now time.Time) DocView {
	v := DocView{Entry: d, Cancelled: b.cancelled(d.ID), EWBs: []EWBStatus{}, EWBIDs: []string{}, Returns: []Entry{}}
	_, _, v.Number, v.Date, _ = docKey(d)
	arrived := map[string]time.Time{}
	for _, e := range b.Entries {
		if e.Kind == EArrived {
			arrived[e.Ref] = e.At
		}
	}
	for _, e := range b.Entries {
		if e.Ref != d.ID {
			continue
		}
		switch e.Kind {
		case EIRN:
			v.IRN, v.AckNo, v.AckDate = e.IRN, e.AckNo, e.AckDate
		case EEWB:
			v.EWBs = append(v.EWBs, StatusOf(*e.EWB, arrived[e.ID], now))
			v.EWBIDs = append(v.EWBIDs, e.ID)
		case EReturn:
			v.Returns = append(v.Returns, e)
		}
	}
	// Returns in the order they happened, whatever order they were typed in.
	sort.SliceStable(v.Returns, func(i, j int) bool { return v.Returns[i].On < v.Returns[j].On })
	for _, r := range v.Returns {
		if r.AllBack && v.BackOn == "" {
			v.BackOn = r.On
		}
	}
	switch {
	case d.Invoice != nil:
		v.Title, v.Total = d.Invoice.DocType, d.Invoice.Totals.Total
		v.Status = "valid"
		if d.Invoice.IRN.Code == "needed" && v.IRN == "" {
			v.Status = "awaiting-irn"
		}
	case d.Challan != nil:
		v.Title, v.Total = "Delivery challan", d.Challan.Totals.Total
		v.Status = "open"
		if d.Challan.Purpose != PurposeOwnUse {
			c := ClockAt(*d.Challan, v.BackOn, b.Params.JobWorkWarnDays, now)
			v.Clock = &c
		}
	}
	if v.Cancelled != nil {
		v.Status = "cancelled"
	}
	return v
}

// Register is every issued document, newest first, replayed at now.
func (b *Book) Register(now time.Time) []DocView {
	out := []DocView{}
	for i := len(b.Entries) - 1; i >= 0; i-- {
		if k := b.Entries[i].Kind; k == EInvoice || k == EChallan {
			out = append(out, b.view(b.Entries[i], now))
		}
	}
	return out
}

// RowUses names the issued, uncancelled documents that were worked out
// under a table row, so a change to the row is never silent about them.
func (b *Book) RowUses(rowID string) []string {
	var out []string
	for _, e := range b.Entries {
		var lines []Line
		switch {
		case e.Invoice != nil:
			lines = e.Invoice.Calc
		case e.Challan != nil:
			lines = e.Challan.Calc
		default:
			continue
		}
		if b.cancelled(e.ID) != nil {
			continue
		}
		for _, l := range lines {
			if l.RowCopy != nil && l.RowCopy.ID == rowID {
				_, _, n, _, _ := docKey(e)
				out = append(out, n)
				break
			}
		}
	}
	return out
}

// AddOwnRow adds a row of the operator's own, with a source.
func (b *Book) AddOwnRow(r Row) (Row, error) {
	r.Own = true
	r.EndedAt = ""
	for i := range r.HSN {
		r.HSN[i] = MatchKey(r.HSN[i])
	}
	if err := CheckRow(r); err != nil {
		return Row{}, err
	}
	r.ID = fmt.Sprintf("own-%d", len(b.OwnRows)+1)
	b.OwnRows = append(b.OwnRows, r)
	return r, nil
}

// EndOwnRow stops an own row applying after a date. It is not deleted: the
// documents worked out under it keep their copy, and they are named back.
func (b *Book) EndOwnRow(id, last string, now time.Time) ([]string, error) {
	for i := range b.OwnRows {
		r := &b.OwnRows[i]
		if r.ID != id {
			continue
		}
		if r.To != "" {
			return nil, fmt.Errorf("row %s already ends on %s", id, r.To)
		}
		if _, err := ParseDay(last); err != nil || last < r.From {
			return nil, fmt.Errorf("the last date %q must be YYYY-MM-DD and not before %s", last, r.From)
		}
		r.To, r.EndedAt = last, now.In(IST).Format("2006-01-02")
		return b.RowUses(id), nil
	}
	return nil, fmt.Errorf("%q is not one of your own rows (seeded rows cannot be ended; add your own row beside them)", id)
}

// ConfirmRow records the operator's word that a seeded row matches the
// notification.
func (b *Book) ConfirmRow(id, note string, now time.Time) error {
	for _, r := range SeedRows() {
		if r.ID == id {
			if len([]rune(strings.TrimSpace(note))) < 4 {
				return errors.New("say what you checked it against (Gazette or CBIC text, date)")
			}
			b.RowConfirmed[id] = Confirmation{On: now.In(IST).Format("2006-01-02"), Note: strings.TrimSpace(note)}
			return nil
		}
	}
	return fmt.Errorf("%q is not a seeded row", id)
}

// SetParams changes the statutory figures. Any change clears the
// confirmation: a figure nobody has checked cannot issue a document.
func (b *Book) SetParams(p Params) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if p != b.Params {
		b.ParamsConfirmed = nil
	}
	b.Params = p
	return nil
}

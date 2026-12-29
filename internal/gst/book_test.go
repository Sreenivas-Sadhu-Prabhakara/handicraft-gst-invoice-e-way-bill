package gst

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// book is a ready book: profile, confirmed figures, every row confirmed.
func book(t *testing.T) *Book {
	t.Helper()
	b := New()
	e := env()
	b.Profile = e.Profile
	b.ParamsConfirmed = &Confirmation{On: "2026-12-29", Note: "test"}
	for id, c := range e.Confirmed {
		b.RowConfirmed[id] = c
	}
	return b
}

func challan(purpose, class string, toState int, lines ...LineInput) ChallanInput {
	return ChallanInput{Number: "DC/001", Date: "2026-12-20", Purpose: purpose, GoodsClass: class, Event: "Dilli Haat",
		FromGSTIN: ka, FromName: "Kala Crafts", FromAddr: "1 MG Road, Bengaluru",
		To: Party{Name: "Stall 14", Place: "Somewhere", PIN: "560001", State: toState}, Lines: lines}
}

// Risk 6: numbers are unique per registration and year, cancelled included.
func TestNumbersAreNeverReused(t *testing.T) {
	b := book(t)
	in := inv(ka2, line("4420", "h13-05", "1", "1000"))
	if _, _, err := b.IssueInvoice(in, now); err != nil {
		t.Fatal(err)
	}
	first := b.Entries[0].ID
	in.Number = "kc/26-27/001"
	if _, _, err := b.IssueInvoice(in, now); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("a number differing only in case is the same number: %v", err)
	}
	if _, err := b.Cancel(first, "wrong buyer", now); err != nil {
		t.Fatal(err)
	}
	in.Number = "KC/26-27/001"
	if _, _, err := b.IssueInvoice(in, now); err == nil {
		t.Fatal("a cancelled invoice's number must stay spent")
	}
	in.Number = "KC-26-27-001"
	_, warn, err := b.IssueInvoice(in, now)
	if err != nil || len(warn) == 0 || !strings.Contains(warn[0], "looks like") {
		t.Fatalf("a look-alike number must be warned of: %v %v", warn, err)
	}
	if got := b.NextNumber(EInvoice, ka, "2026-27", "KC/26-27/"); got != "KC/26-27/002" {
		t.Fatalf("next number: %s", got)
	}
	// A new financial year starts the series again.
	in.Number, in.Date = "KC/26-27/001", "2027-04-01"
	if _, _, err := b.IssueInvoice(in, time.Date(2027, 4, 1, 10, 0, 0, 0, IST)); err != nil {
		t.Fatalf("the same number in the next year is allowed: %v", err)
	}
}

func TestCancelledDocumentTakesNothingMore(t *testing.T) {
	b := book(t)
	e, _, err := b.IssueInvoice(inv(tn, line("4420", "h13-05", "100", "1000")), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Cancel(e.ID, "", now); err == nil {
		t.Fatal("a cancellation needs a reason")
	}
	b.Cancel(e.ID, "duplicate", now)
	if _, err := b.Cancel(e.ID, "again", now); err == nil {
		t.Fatal("cancelled twice")
	}
	if _, err := b.RecordEWB(EWBInput{Doc: e.ID, Number: "123456789012", GeneratedAt: "2026-12-28 10:00", DistanceKm: 300, Mode: "road"}, now); err == nil {
		t.Fatal("no e-way bill against a cancelled invoice")
	}
	r := b.Register(now)
	if len(r) != 1 || r[0].Status != "cancelled" || r[0].Cancelled.Reason != "duplicate" {
		t.Fatalf("the cancelled invoice stays visible: %+v", r)
	}
}

func TestIssueRechecksOnTheServer(t *testing.T) {
	b := book(t)
	in := inv(ka2, line("69139000", "", "1", "1000"))
	if _, _, err := b.IssueInvoice(in, now); err == nil {
		t.Fatal("an invoice with errors must not be issued")
	}
	b.SetParams(func() Params { p := b.Params; p.EWBAbove = 1_00_000_00; return p }())
	if b.ParamsConfirmed != nil {
		t.Fatal("changing a figure must clear its confirmation")
	}
	if _, _, err := b.IssueInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), now); err == nil || !strings.Contains(err.Error(), "not been confirmed") {
		t.Fatalf("unconfirmed figures must block issue: %v", err)
	}
	if len(b.Entries) != 0 {
		t.Fatal("nothing should have been appended")
	}
}

func TestIRNStatus(t *testing.T) {
	b := book(t)
	b.Profile.MaxAATO = rupees(8_00_00_000_00)
	e, _, err := b.IssueInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), now)
	if err != nil {
		t.Fatal(err)
	}
	if b.Register(now)[0].Status != "awaiting-irn" {
		t.Fatal("an invoice that needs an IRN is not valid until one is recorded")
	}
	if _, _, err := b.RecordIRN(e.ID, "abc", "112", "2026-12-29", now); err == nil {
		t.Fatal("an IRN is 64 hex characters")
	}
	irn := strings.Repeat("a1", 32)
	if _, _, err := b.RecordIRN(e.ID, irn, "112610000123456", "2026-12-29", now); err != nil {
		t.Fatal(err)
	}
	if v := b.Register(now)[0]; v.Status != "valid" || v.IRN != irn {
		t.Fatalf("%+v", v)
	}
	if _, _, err := b.RecordIRN(e.ID, irn, "1", "2026-12-29", now); err == nil {
		t.Fatal("a second IRN")
	}
	// Turnover changed later does not rewrite the issued invoice's verdict.
	b.Profile.MaxAATO = rupees(1_00_000_00)
	if b.Entries[0].Invoice.IRN.Code != "needed" {
		t.Fatal("the issued invoice keeps the verdict it was issued under")
	}
}

// Trap 15: the row is copied into the document; ending an own row names the
// documents worked out under it.
func TestRowCopyAndRowUses(t *testing.T) {
	b := book(t)
	r, err := b.AddOwnRow(Row{HSN: []string{"8471"}, Goods: "test row", Rate: 18000, From: "2025-09-22", Notification: "9/2025-CT(Rate)", Source: "Gazette"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.IssueInvoice(inv(ka2, line("8471", r.ID, "1", "100")), now); err != nil {
		t.Fatal(err)
	}
	uses, err := b.EndOwnRow(r.ID, "2026-12-31", now)
	if err != nil || len(uses) != 1 || uses[0] != "KC/26-27/001" {
		t.Fatalf("ending a row must name the documents that used it: %v %v", uses, err)
	}
	if c := b.Entries[0].Invoice.Calc[0].RowCopy; c == nil || c.Rate != 18000 || c.To != "" {
		t.Fatalf("the issued invoice keeps its own copy of the row: %+v", c)
	}
	if _, err := b.EndOwnRow("h13-05", "2026-12-31", now); err == nil {
		t.Fatal("a seeded row cannot be ended")
	}
	if _, err := b.AddOwnRow(Row{HSN: []string{"8471"}, Goods: "x", Rate: 18000, From: "2025-09-22"}); err == nil {
		t.Fatal("an own row needs its notification and source")
	}
}

// Risk 4: the e-way bill test.
func TestEWBVerdicts(t *testing.T) {
	p := DefaultParams()
	cases := []struct {
		name string
		f    Facts
		code string
		text string
	}{
		{"exactly the limit", Facts{Value: 50_000_00, Intra: true, FromState: 29}, "not-needed", "exactly the limit"},
		{"a paisa over", Facts{Value: 50_000_01, Intra: true, FromState: 29}, "needed", "above Rs 50,000.00"},
		{"job work across States, small", Facts{Value: 20_000_00, FromState: 29, JobWork: true}, "needed", "at any value"},
		{"job work inside the State, small", Facts{Value: 20_000_00, Intra: true, FromState: 29, JobWork: true}, "not-needed", "not above"},
		{"all exempt", Facts{Value: 0, Excluded: 90_000_00, AllExempt: true}, "exempt", "138(14)(e)"},
	}
	for _, c := range cases {
		v := EWBVerdict(c.f, p, nil)
		if v.Code != c.code || !strings.Contains(v.Text, c.text) {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
	v := EWBVerdict(Facts{Value: 80_000_00, Intra: true, FromState: 29}, p, []StateLimit{{29, 1_00_000_00, "KA notification"}})
	if v.Code != "not-needed" || !strings.Contains(v.Rule, "your entry for Karnataka") {
		t.Fatalf("a State's own limit applies inside it: %+v", v)
	}
}

func TestExemptLinesLeaveTheValue(t *testing.T) {
	lines := []LineInput{line("69120040", "x10-151", "1000", "60"), line("69120010", "h13-20", "10", "400")}
	v := MakeInvoice(inv("", lines...), env())
	// 60,000 exempt pots + 4,000 at 5% (4,200 with tax): value 4,200, not 64,200.
	if v.EWB.Code != "not-needed" || !strings.Contains(v.EWB.Text, "Rs 4,200.00") || !strings.Contains(v.EWB.Text, "Rs 60,000.00 of exempt goods") {
		t.Fatalf("%+v", v.EWB)
	}
}

func TestChallans(t *testing.T) {
	b := book(t)
	ex := challan(PurposeExhibition, "", 7, line("4420", "h13-05", "40", "1500"))
	c := MakeChallan(ex, b.Env(now))
	// 60,000 + 5% IGST = 63,000 to Delhi.
	if !c.Ready || c.EWB.Code != "needed" || c.Totals.Total != 63_000_00 || c.SubType != 12 || !has(c.Warnings, "casual taxable person") {
		t.Fatalf("%v %+v %v", c.Errors, c.EWB, c.Warnings)
	}
	jw := challan(PurposeJobWork, ClassInputs, 33, line("5810", "h13-16", "10", "500"))
	c = MakeChallan(jw, b.Env(now))
	if !c.Ready || c.EWB.Code != "needed" || c.ReturnBy != "2027-12-20" {
		t.Fatalf("job work to Tamil Nadu at Rs 5,250 needs a bill; inputs back in a year: %v %+v %s", c.Errors, c.EWB, c.ReturnBy)
	}
	jw.GoodsClass = ClassCapital
	if c := MakeChallan(jw, b.Env(now)); c.ReturnBy != "2029-12-20" {
		t.Fatal("capital goods: three years")
	}
	jw.GoodsClass = ""
	if c := MakeChallan(jw, b.Env(now)); c.Ready {
		t.Fatal("the goods class decides the clock and must be given")
	}
	own := challan(PurposeOwnUse, "", 33, line("4420", "h13-05", "1", "100"))
	if c := MakeChallan(own, b.Env(now)); c.Ready || !has(c.Errors, "distinct persons") {
		t.Fatal("stock to an own branch in another State is a supply, not a challan")
	}
}

// Trap 16: returns typed out of order give the same answer.
func TestJobWorkClockAndReturnsOutOfOrder(t *testing.T) {
	b := book(t)
	in := challan(PurposeJobWork, ClassInputs, 33, line("5810", "h13-16", "10", "500"))
	in.Date = "2025-12-01"
	later := time.Date(2026, 12, 29, 9, 0, 0, 0, IST)
	e, _, err := b.IssueChallan(in, time.Date(2025, 12, 1, 9, 0, 0, 0, IST))
	if err != nil {
		t.Fatal(err)
	}
	v := b.Register(later)[0]
	if v.Clock.State != "overdue" || !strings.Contains(v.Clock.Text, "treated as supplied on 2025-12-01") {
		t.Fatalf("%+v", v.Clock)
	}
	if v := b.Register(time.Date(2026, 10, 15, 9, 0, 0, 0, IST))[0]; v.Clock.State != "soon" || v.Clock.DaysLeft != 47 {
		t.Fatalf("47 days before 1 Dec 2026 is inside the 60-day warning: %+v", v.Clock)
	}
	// The final return is typed first, a part return dated earlier after it.
	if _, err := b.RecordReturn(e.ID, "2026-11-20", "all ten back", true, later); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RecordReturn(e.ID, "2026-06-01", "four back", false, later); err == nil {
		t.Fatal("after everything is back, nothing more comes back")
	}
	v = b.Register(later)[0]
	if v.BackOn != "2026-11-20" || v.Clock.State != "back" {
		t.Fatalf("%+v", v.Clock)
	}
	if _, err := b.RecordReturn(e.ID, "2025-11-30", "x", false, later); err == nil {
		t.Fatal("a return before the challan date")
	}
}

func TestEWBRecordAndClock(t *testing.T) {
	b := book(t)
	e, _, _ := b.IssueChallan(challan(PurposeExhibition, "", 7, line("4420", "h13-05", "40", "1500")), now)
	bad := EWBInput{Doc: e.ID, Number: "1234 5678 901", GeneratedAt: "2026-12-28 09:00", DistanceKm: 2150, Mode: "road"}
	if _, err := b.RecordEWB(bad, now); err == nil {
		t.Fatal("an 11-digit bill number")
	}
	in := bad
	in.Number = "1812 3456 7890"
	in.GeneratedAt = "2026-12-20 09:00"
	x, err := b.RecordEWB(in, now)
	if err != nil {
		t.Fatal(err)
	}
	// 2,150 km / 200 = 10.75 → 11 days from 20 Dec: valid to the end of 31 Dec.
	s := b.Register(now)[0].EWBs[0]
	if s.Days != 11 || s.ValidUntil.Format("2006-01-02 15:04:05") != "2026-12-31 23:59:59" || s.State != "running" {
		t.Fatalf("%+v", s)
	}
	if s := StatusOf(*x.EWB, time.Time{}, time.Date(2027, 1, 1, 5, 0, 0, 0, IST)); s.State != "grace" {
		t.Fatalf("five hours after expiry it can still be extended: %s", s.State)
	}
	if _, err := b.RecordEWB(in, now); err == nil {
		t.Fatal("the same bill twice")
	}
	if _, err := b.RecordArrived(x.ID, "2026-12-26 18:00", now); err != nil {
		t.Fatal(err)
	}
	if s := b.Register(now)[0].EWBs[0]; s.State != "arrived" {
		t.Fatal(s.State)
	}
	old := EWBInput{Doc: e.ID, Number: "181234567891", GeneratedAt: "2026-12-19 09:00", DistanceKm: 10, Mode: "road"}
	if _, err := b.RecordEWB(old, now); err == nil {
		t.Fatal("a bill generated before its document")
	}
}

// A damaged book is refused by Check, not read as something else.
func TestCheckRefusesDamage(t *testing.T) {
	b := book(t)
	e, _, _ := b.IssueInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), now)
	b.Cancel(e.ID, "test", now)
	raw, _ := json.Marshal(b)
	for name, cut := range map[string]func(string) string{
		"orphan cancel": func(s string) string { return strings.Replace(s, `"ref":"E00001"`, `"ref":"E00099"`, 1) },
		"empty invoice": func(s string) string { return strings.Replace(s, `"invoice":{`, `"invoicex":{`, 1) },
		"bad settings":  func(s string) string { return strings.Replace(s, `"kmPerDay":200`, `"kmPerDay":0`, 1) },
	} {
		var x Book
		if err := json.Unmarshal([]byte(cut(string(raw))), &x); err != nil {
			t.Fatal(err)
		}
		x.Normalise()
		if x.Check() == nil {
			t.Errorf("%s: Check passed a damaged book", name)
		}
	}
	var good Book
	json.Unmarshal(raw, &good)
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
}

// Reviewer, 29 Dec 2026: each test below failed before its fix.

// Rule 46(e) asks for an unregistered buyer's name and address when the
// value of taxable supply is Rs 50,000 or more; exempt lines are not taxable supply.
func TestB2CDetailsCountTaxableSupplyOnly(t *testing.T) {
	in := inv("", line("69139000", "x10-152", "40", "500"), line("69120010", "h13-20", "30", "1000"))
	in.Buyer.Name, in.Buyer.Addr = "", ""
	v := MakeInvoice(in, env())
	if v.DocType != "Invoice-cum-bill of supply" || has(v.Errors, "Rule 46(e)") || !v.Ready {
		t.Fatalf("Rs 30,000 taxable + Rs 20,000 exempt needs no buyer details: %s %v", v.DocType, v.Errors)
	}
	in.Lines[1].Qty = "50" // Rs 50,000 taxable
	if v := MakeInvoice(in, env()); !has(v.Errors, "Rule 46(e)") {
		t.Fatalf("Rs 50,000 of taxable supply needs the buyer's name and address: %v", v.Errors)
	}
}

// One year from 29 February is 28 February, never 1 March.
func TestJobWorkLimitFromLeapDay(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"2024-02-29", "1"}: "2025-02-28", {"2024-02-29", "3"}: "2027-02-28", {"2024-02-29", "4"}: "2028-02-29",
		{"2025-12-31", "1"}: "2026-12-31", {"2026-03-01", "1"}: "2027-03-01",
	} {
		n := map[string]int{"1": 1, "3": 3, "4": 4}[in[1]]
		if got := AddYears(in[0], n); got != want {
			t.Errorf("AddYears(%s, %d) = %s, want %s", in[0], n, got, want)
		}
	}
	in := challan(PurposeJobWork, ClassInputs, 33, line("5810", "h13-16", "10", "500"))
	in.Date = "2024-02-29"
	if c := MakeChallan(in, env()); c.ReturnBy != "2025-02-28" {
		t.Fatalf("inputs sent on 29 Feb 2024 are due back by 28 Feb 2025, got %s", c.ReturnBy)
	}
}

// A file whose entry counter is behind its entries would reuse an id on the
// next write and then refuse to open; it is refused at start-up instead.
func TestCheckRefusesCounterBehindEntries(t *testing.T) {
	b := book(t)
	if _, _, err := b.IssueInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), now); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	var x Book
	if err := json.Unmarshal([]byte(strings.Replace(string(raw), `"seq":1`, `"seq":0`, 1)), &x); err != nil {
		t.Fatal(err)
	}
	x.Normalise()
	if err := x.Check(); err == nil || !strings.Contains(err.Error(), "entry counter") {
		t.Fatalf("a counter behind the entries must be refused, got %v", err)
	}
}

// An exhibition challan has no limit in this tool's data; it must not say the law has none.
func TestExhibitionClockDoesNotClaimNoLegalLimit(t *testing.T) {
	b := book(t)
	if _, _, err := b.IssueChallan(challan(PurposeExhibition, "", 29, line("5810", "h13-16", "10", "500")), now); err != nil {
		t.Fatal(err)
	}
	c := b.Register(now)[0].Clock
	if c.State != "none" || strings.Contains(c.Text, "No legal return limit") || !strings.Contains(c.Text, "This tool holds no return limit") {
		t.Fatalf("%+v", c)
	}
}

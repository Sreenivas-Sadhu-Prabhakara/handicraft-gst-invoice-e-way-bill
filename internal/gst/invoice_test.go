package gst

import (
	"strings"
	"testing"
	"time"
)

// gstin builds a GSTIN with a correct check character for a State and PAN.
func gstin(state, pan string) string {
	g := state + pan + "1Z"
	for _, c := range gstinChars {
		if GSTINChecksumOK(g + string(c)) {
			return g + string(c)
		}
	}
	panic("no check character")
}

var (
	ka  = gstin("29", "AAAPL1234C") // seller, Karnataka
	ka2 = gstin("29", "BBBPL5678D") // buyer, Karnataka
	tn  = gstin("33", "CCCPL9012E") // buyer, Tamil Nadu
	now = time.Date(2026, 12, 29, 11, 0, 0, 0, IST)
)

func rupees(p Paise) *Paise { return &p }

// env is a confirmed set-up: figures confirmed, every seeded row checked, a
// turnover of Rs 2 crore (no IRN, 4-digit HSN).
func env() Env {
	conf := map[string]Confirmation{}
	for _, r := range SeedRows() {
		conf[r.ID] = Confirmation{On: "2026-12-29", Note: "test"}
	}
	return Env{Profile: Profile{Name: "Kala Crafts", Addr: "1 MG Road, Bengaluru", GSTIN: ka,
		MaxAATO: rupees(2_00_00_000_00), PrevAATO: rupees(2_00_00_000_00)},
		Params: DefaultParams(), ParamsConfirmed: true, Rows: SeedRows(), Confirmed: conf, Now: now}
}

func inv(buyer string, lines ...LineInput) InvoiceInput {
	return InvoiceInput{Number: "KC/26-27/001", Date: "2026-12-28", Kind: KindDomestic, SellerGSTIN: ka,
		SellerName: "Kala Crafts", SellerAddr: "1 MG Road, Bengaluru",
		Buyer: Buyer{GSTIN: buyer, Name: "Buyer Stores", Addr: "Main Road", State: 29}, Lines: lines}
}

func line(hsn, row, qty, price string) LineInput {
	return LineInput{Desc: "goods " + hsn, HSN: hsn, Qty: qty, Unit: "pcs", Price: price, Row: row}
}

func has(list []string, part string) bool {
	for _, s := range list {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

// Risk 1: one HSN, two treatments. 6913 90 00 is a 5% ornamental ceramic in
// the handicraft table and also an exempt clay idol under chapter 69. The
// tool must show both and refuse to pick.
func TestAmbiguousHSNIsNeverAutofilled(t *testing.T) {
	fit, _ := Lookup("6913 90 00", "2026-12-28", SeedRows(), nil)
	ids := []string{}
	for _, c := range fit {
		ids = append(ids, c.Row.ID)
	}
	if len(fit) != 2 || fit[0].Row.ID != "h13-21" || fit[1].Row.ID != "x10-152" {
		t.Fatalf("6913 90 00 should fit h13-21 then x10-152, got %v", ids)
	}
	v := MakeInvoice(inv(ka2, line("69139000", "", "1", "1000")), env())
	if v.Ready || !has(v.Errors, "2 row(s) of the table fit HSN 69139000") {
		t.Fatalf("an unchosen ambiguous line must be refused: %v", v.Errors)
	}
	// Earthen pots: 6912 00 40 exempt beside the chapter 69 idol row; and a
	// wooden deity under 4420 is both a 5% statuette and an exempt deity.
	if fit, _ := Lookup("44201000", "2026-12-28", SeedRows(), nil); len(fit) != 2 {
		t.Fatalf("4420 10 00 should fit the 5%% statuette row and the exempt deity row, got %d", len(fit))
	}
}

func TestRowsApplyOnlyFromTheirDate(t *testing.T) {
	in := inv(ka2, line("4420", "h13-05", "1", "1000"))
	in.Date = "2025-09-21"
	v := MakeInvoice(in, env())
	if v.Ready || !has(v.Errors, "does not fit HSN 4420 on 2025-09-21") {
		t.Fatalf("a 22 Sep 2025 row must not price a supply of 21 Sep 2025: %v", v.Errors)
	}
	in.Lines[0].Row = ""
	v = MakeInvoice(in, env())
	if !has(v.Errors, "apply from 2025-09-22") {
		t.Fatalf("the reason must be the date: %v", v.Errors)
	}
	// The date of supply, not the invoice date, chooses the row.
	in.Date, in.SupplyDate, in.Lines[0].Row = "2025-09-25", "2025-09-20", "h13-05"
	if v := MakeInvoice(in, env()); v.Ready {
		t.Fatal("a supply on 20 Sep 2025 invoiced on 25 Sep 2025 must not take the new rate")
	}
}

func TestHSNOutsideTheDataSaysSo(t *testing.T) {
	v := MakeInvoice(inv(ka2, line("8471", "", "1", "1000")), env())
	if !has(v.Errors, "HSN 8471 is not in this tool's data") {
		t.Fatalf("got %v", v.Errors)
	}
	own := line("8471", "own", "1", "1000")
	own.OwnRate, own.OwnSource = "18", "9/2025-CT(Rate) Schedule III"
	if v := MakeInvoice(inv(ka2, own), env()); !v.Ready || v.Totals.CGST != 90_00 {
		t.Fatalf("an own rate with a source should work: %v %v", v.Errors, v.Totals)
	}
	own.OwnSource = ""
	if v := MakeInvoice(inv(ka2, own), env()); v.Ready {
		t.Fatal("an own rate without a source must be refused")
	}
}

func TestOldSlabIsQuestioned(t *testing.T) {
	own := line("4420", "own", "1", "1000")
	own.OwnRate, own.OwnSource = "12", "my accountant"
	v := MakeInvoice(inv(ka2, own), env())
	if !has(v.Warnings, "12% was abolished for most goods on 22 Sep 2025") || !has(v.Warnings, "the table has 2 row(s)") {
		t.Fatalf("12%% after 22 Sep 2025 must be questioned: %v", v.Warnings)
	}
}

// Trap 12: a row id from the form is checked, not trusted.
func TestRowThatDoesNotFitIsRefused(t *testing.T) {
	v := MakeInvoice(inv(ka2, line("4420", "h13-26", "1", "1000")), env())
	if v.Ready || !has(v.Errors, `row "h13-26" does not fit HSN 4420`) {
		t.Fatalf("got %v", v.Errors)
	}
}

func TestUnconfirmedRowOrSettingsMakeADraft(t *testing.T) {
	e := env()
	delete(e.Confirmed, "h13-05")
	v := MakeInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), e)
	if v.Ready || len(v.Errors) != 0 || !has(v.Draft, "h13-05") {
		t.Fatalf("an unconfirmed row must block issue as a draft: %v %v", v.Errors, v.Draft)
	}
	e = env()
	e.ParamsConfirmed = false
	if v := MakeInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), e); v.Ready || !has(v.Draft, "Settings") {
		t.Fatal("unconfirmed settings must block issue")
	}
}

// Risk 2: the document type and the words on it.
func TestAllExemptIsABillOfSupply(t *testing.T) {
	v := MakeInvoice(inv(ka2, line("69120040", "x10-151", "100", "40")), env())
	if !v.Ready || v.DocType != "Bill of supply" || v.Totals.Total != 4000_00 || v.Totals.CGST != 0 {
		t.Fatalf("got %s %v %v", v.DocType, v.Totals, v.Errors)
	}
	if v.Calc[0].Treatment != "exempt" || v.IRN.Code != "not-needed" {
		t.Fatalf("a domestic exempt line is 'exempt', never zero-rated, and needs no IRN: %+v %+v", v.Calc[0], v.IRN)
	}
	if !has(v.Warnings, "S.No. 151") {
		t.Fatalf("the exemption's condition and serial must be shown: %v", v.Warnings)
	}
}

func TestMixedLines(t *testing.T) {
	lines := []LineInput{line("69120040", "x10-151", "10", "40"), line("69120010", "h13-20", "2", "500")}
	v := MakeInvoice(inv("", lines...), env())
	if !v.Ready || v.DocType != "Invoice-cum-bill of supply" {
		t.Fatalf("mixed lines to an unregistered buyer: %s %v", v.DocType, v.Errors)
	}
	if v := MakeInvoice(inv(ka2, lines...), env()); v.Ready || !has(v.Errors, "Rule 46A allows one invoice-cum-bill of supply only for an unregistered buyer") {
		t.Fatalf("mixed lines to a registered buyer must be split: %v", v.Errors)
	}
}

func TestExportUnderLUTIsZeroRated(t *testing.T) {
	in := inv("", line("4420", "h13-05", "10", "1500"))
	in.Kind, in.Buyer = KindExportLUT, Buyer{Name: "Maison Bois", Addr: "Lyon, France"}
	v := MakeInvoice(in, env())
	if v.Ready || !has(v.Errors, "LUT") {
		t.Fatalf("an LUT export without its reference must be refused: %v", v.Errors)
	}
	in.LUTRef = "AD290326012345X 2026-27"
	v = MakeInvoice(in, env())
	if !v.Ready || v.Totals.IGST != 0 || v.Calc[0].Treatment != "zero-rated" || !strings.Contains(v.Endorsement, "WITHOUT PAYMENT") {
		t.Fatalf("got %v %+v %s", v.Errors, v.Totals, v.Endorsement)
	}
	in.Kind = KindExportIGST
	if v := MakeInvoice(in, env()); v.Totals.IGST != 750_00 || v.Intra {
		t.Fatalf("export on payment of IGST: 5%% of 15,000 is 750, got %v", v.Totals)
	}
}

// Risk 3: CGST and SGST or IGST, and the paise.
func TestTaxSplitFollowsThePlaceOfSupply(t *testing.T) {
	l := line("4420", "h13-05", "3", "111.11") // 333.33 taxable
	v := MakeInvoice(inv(ka2, l), env())
	// By hand: 333.33 × 2.5% = 8.33325 → 8.33 each; total 349.99.
	if !v.Intra || v.Totals.CGST != 8_33 || v.Totals.SGST != 8_33 || v.Totals.Total != 349_99 {
		t.Fatalf("intra-State: %+v", v.Totals)
	}
	v = MakeInvoice(inv(tn, l), env())
	// 333.33 × 5% = 16.6665 → 16.67; total 350.00.
	if v.Intra || v.Totals.IGST != 16_67 || v.Totals.Total != 350_00 || v.PlaceState != 33 {
		t.Fatalf("inter-State: %+v", v.Totals)
	}
	b2c := inv("", l)
	b2c.Buyer.State, b2c.POS = 0, 0
	if v := MakeInvoice(b2c, env()); v.Ready || !has(v.Errors, "place of supply") {
		t.Fatal("an unregistered buyer with no State must be asked for the place of supply")
	}
	b2c.POS = 27
	if v := MakeInvoice(b2c, env()); !v.Ready || v.Intra {
		t.Fatalf("delivery in Maharashtra from Karnataka is inter-State: %v", v.Errors)
	}
	sez := inv(ka2, l)
	sez.Kind = KindSEZIGST
	if v := MakeInvoice(sez, env()); v.Intra || v.Totals.IGST != 16_67 {
		t.Fatal("a supply to an SEZ in the same State is still inter-State")
	}
}

func TestSilverFiligreeIsThreePercent(t *testing.T) {
	v := MakeInvoice(inv(tn, line("71131110", "h13-26", "0.250", "80000")), env())
	// 0.25 × 80,000 = 20,000; 3% = 600.
	if !v.Ready || v.Totals.Taxable != 20000_00 || v.Totals.IGST != 600_00 {
		t.Fatalf("%v %+v", v.Errors, v.Totals)
	}
}

// Risk 5: the IRN.
func TestIRN(t *testing.T) {
	e := env()
	l := line("4420", "h13-05", "1", "1000")
	e.Profile.MaxAATO = nil
	v := MakeInvoice(inv(ka2, l), e)
	if v.IRN.Code != "unknown" || v.Ready || !has(v.Draft, "not entered") {
		t.Fatalf("no turnover must mean 'cannot tell' and a draft, never 'not needed': %+v", v.IRN)
	}
	e.Profile.MaxAATO = rupees(5_00_00_000_00)
	if v := MakeInvoice(inv(ka2, l), e); v.IRN.Code != "not-needed" {
		t.Fatal("exactly Rs 5 crore is not above it")
	}
	e.Profile.MaxAATO = rupees(5_00_00_000_01)
	if v := MakeInvoice(inv(ka2, l), e); v.IRN.Code != "needed" || !v.Ready {
		t.Fatalf("above Rs 5 crore a B2B invoice needs an IRN: %+v", v.IRN)
	}
	if v := MakeInvoice(inv("", l), e); v.IRN.Code != "not-needed" {
		t.Fatal("a B2C invoice needs no IRN")
	}
	e.Profile.MaxAATO = rupees(12_00_00_000_00)
	old := inv(ka2, l)
	old.Date = "2026-11-20"
	if v := MakeInvoice(old, e); !has(v.Warnings, "39 days old") {
		t.Fatalf("at Rs 10 crore or more an invoice older than 30 days must be warned: %v", v.Warnings)
	}
}

func TestHSNDigits(t *testing.T) {
	e := env()
	e.Profile.PrevAATO = rupees(6_00_00_000_00)
	if v := MakeInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), e); !has(v.Errors, "needs at least 6") {
		t.Fatalf("above Rs 5 crore last year 4 digits are too few: %v", v.Errors)
	}
	e.Profile.PrevAATO = nil
	if v := MakeInvoice(inv(ka2, line("4420", "h13-05", "1", "1000")), e); !has(v.Warnings, "HSN digits this invoice needs was not checked") {
		t.Fatal("an unknown turnover must say the digits were not checked")
	}
}

func TestBadInputsAreRefusedNotGuessed(t *testing.T) {
	bad := line("4420", "h13-05", "1,5", "1000")
	if v := MakeInvoice(inv(ka2, bad), env()); !has(v.Errors, "no commas in a quantity") {
		t.Fatalf("%v", v.Errors)
	}
	bad = line("4420", "h13-05", "1", "1,00,00")
	if v := MakeInvoice(inv(ka2, bad), env()); !has(v.Errors, "not a thousands separator") {
		t.Fatalf("%v", v.Errors)
	}
	ok := line("4420", "h13-05", "1", "1,00,000")
	if v := MakeInvoice(inv(ka2, ok), env()); v.Totals.Taxable != 1_00_000_00 {
		t.Fatalf("Indian grouping must read: %v", v.Totals)
	}
	future := inv(ka2, ok)
	future.Date = "2026-12-30"
	if v := MakeInvoice(future, env()); !has(v.Errors, "after today") {
		t.Fatal("a future invoice date must be refused")
	}
	long := inv(ka2, ok)
	long.Number = "KALACRAFTS/2026-27/0001"
	if v := MakeInvoice(long, env()); !has(v.Errors, "up to 16") {
		t.Fatal("a number longer than 16 characters must be refused")
	}
	if v := MakeInvoice(inv(ka, ok), env()); !has(v.Errors, "your own") {
		t.Fatal("a buyer GSTIN equal to the seller's must be refused")
	}
}

func TestLineValueRoundsAndDoesNotOverflow(t *testing.T) {
	q, _ := ParseQty("2.345")
	p, _ := ParseRupees("10.01")
	// 2.345 × 10.01 = 23.47345 → 23.47
	if v, err := LineValue(q, p); err != nil || v != 23_47 {
		t.Fatalf("got %v %v", v, err)
	}
	q, _ = ParseQty("0.005")
	p, _ = ParseRupees("1")
	// 0.005 × 1 = 0.005 rupee = half a paisa → 1 paisa
	if v, _ := LineValue(q, p); v != 1 {
		t.Fatalf("half a paisa rounds up, got %v", v)
	}
	q, _ = ParseQty("9999999.999")
	p, _ = ParseRupees("99999999999.99")
	if _, err := LineValue(q, p); err == nil {
		t.Fatal("an impossible line must be refused, not wrapped round")
	}
}

func TestFY(t *testing.T) {
	for day, want := range map[string]string{"2026-03-31": "2025-26", "2026-04-01": "2026-27", "2027-01-15": "2026-27"} {
		if got := FY(day); got != want {
			t.Errorf("FY(%s) = %s, want %s", day, got, want)
		}
	}
}

func TestSeedTable(t *testing.T) {
	rows := SeedRows()
	handi := 0
	ids := map[string]bool{}
	for _, r := range rows {
		if ids[r.ID] {
			t.Errorf("repeated id %s", r.ID)
		}
		ids[r.ID] = true
		if strings.HasPrefix(r.ID, "h13-") {
			handi++
		}
		if err := CheckRow(r); err != nil {
			t.Errorf("%s: %v", r.ID, err)
		}
		if r.Rate == 12000 || r.Rate == 28000 {
			t.Errorf("%s offers an abolished slab by default", r.ID)
		}
	}
	if handi != 39 {
		t.Fatalf("the handicraft notification has 39 rows, the table has %d", handi)
	}
}

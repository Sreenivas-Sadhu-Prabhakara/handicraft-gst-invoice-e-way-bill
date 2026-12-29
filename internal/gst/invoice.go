package gst

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Profile is the business the documents are issued by.
type Profile struct {
	Name  string `json:"name"`
	Addr  string `json:"addr"`
	GSTIN string `json:"gstin"`
	// MaxAATO is the highest aggregate turnover in any financial year from
	// 2017-18, which decides e-invoicing. PrevAATO is last financial year's,
	// which decides HSN digits. nil means not entered: the tool then says it
	// cannot tell, never "not needed".
	MaxAATO  *Paise `json:"maxAato"`
	PrevAATO *Paise `json:"prevAato"`
}

// LineInput is one line as typed. Amounts stay text so the parse rules see
// exactly what was typed.
type LineInput struct {
	Desc  string `json:"desc"`
	HSN   string `json:"hsn"`
	Qty   string `json:"qty"`
	Unit  string `json:"unit"`
	Price string `json:"price"`
	// Row is the rate-table row the operator chose, "own" for a rate they
	// type with its source, or empty when nothing is chosen yet.
	Row       string `json:"row"`
	OwnRate   string `json:"ownRate"`
	OwnSource string `json:"ownSource"`
}

// Buyer is the recipient. An empty GSTIN is an unregistered buyer.
type Buyer struct {
	GSTIN string `json:"gstin"`
	Name  string `json:"name"`
	Addr  string `json:"addr"`
	State int    `json:"state"`
}

// Supply kinds. Only exports and SEZ supplies are zero-rated (IGST Act
// section 16); a domestic nil line is exempt, not zero-rated.
const (
	KindDomestic   = "domestic"
	KindExportLUT  = "export-lut"
	KindExportIGST = "export-igst"
	KindSEZLUT     = "sez-lut"
	KindSEZIGST    = "sez-igst"
)

var kindNames = map[string]string{
	KindDomestic:   "Supply within India",
	KindExportLUT:  "Export under LUT or bond, without IGST (zero-rated)",
	KindExportIGST: "Export on payment of IGST (zero-rated)",
	KindSEZLUT:     "Supply to an SEZ unit or developer under LUT or bond, without IGST (zero-rated)",
	KindSEZIGST:    "Supply to an SEZ unit or developer on payment of IGST (zero-rated)",
}

// KindNames are the supply kinds offered, for the interface.
func KindNames() map[string]string { return kindNames }

// InvoiceInput is an invoice as typed.
type InvoiceInput struct {
	Number      string      `json:"number"`
	Date        string      `json:"date"`
	SupplyDate  string      `json:"supplyDate"` // empty: same as Date
	Kind        string      `json:"kind"`
	SellerGSTIN string      `json:"sellerGstin"`
	SellerName  string      `json:"sellerName"`
	SellerAddr  string      `json:"sellerAddr"`
	Buyer       Buyer       `json:"buyer"`
	POS         int         `json:"pos"` // place of supply State; 0 = the buyer's State
	LUTRef      string      `json:"lutRef"`
	Lines       []LineInput `json:"lines"`
}

// Line is one line worked out. Basis is the row it was taxed under, copied
// in whole (RowCopy) so a later change to the table cannot rewrite it.
type Line struct {
	Desc      string `json:"desc"`
	HSN       string `json:"hsn"`
	Qty       Milli  `json:"qty"`
	Unit      string `json:"unit"`
	Price     Paise  `json:"price"`
	Taxable   Paise  `json:"taxable"`
	Rate      Rate   `json:"rate"`
	Treatment string `json:"treatment"` // taxable, exempt, nil, zero-rated
	Basis     string `json:"basis"`
	RowCopy   *Row   `json:"rowCopy,omitempty"`
	CGST      Paise  `json:"cgst"`
	SGST      Paise  `json:"sgst"`
	IGST      Paise  `json:"igst"`
	Total     Paise  `json:"total"`
}

// Totals are the document totals, summed from the lines.
type Totals struct {
	Taxable  Paise `json:"taxable"` // all lines before tax
	NonTaxed Paise `json:"nonTaxed"`
	CGST     Paise `json:"cgst"`
	SGST     Paise `json:"sgst"`
	IGST     Paise `json:"igst"`
	Total    Paise `json:"total"`
}

// Verdict is a yes, no or cannot-tell, always with the rule it came from.
type Verdict struct {
	Code string `json:"code"` // needed, not-needed, unknown, exempt
	Text string `json:"text"`
	Rule string `json:"rule"`
}

// Invoice is an invoice worked out. Issued, it is stored exactly so.
type Invoice struct {
	InvoiceInput
	FY          string   `json:"fy"`
	DocType     string   `json:"docType"`
	DocRule     string   `json:"docRule"`
	KindName    string   `json:"kindName"`
	SellerState int      `json:"sellerState"`
	PlaceState  int      `json:"placeState"`
	Intra       bool     `json:"intra"`
	Calc        []Line   `json:"calc"`
	Totals      Totals   `json:"totals"`
	Endorsement string   `json:"endorsement"`
	IRN         Verdict  `json:"irn"`
	EWB         Verdict  `json:"ewb"`
	Errors      []string `json:"errors"`
	Warnings    []string `json:"warnings"`
	// Draft lists what stops the invoice being issued even when nothing in
	// it is wrong: a figure the operator has not yet confirmed.
	Draft []string `json:"draft"`
	Ready bool     `json:"ready"`
	// Choices are, per line, the table rows that fit its HSN on its date,
	// for the interface to offer.
	Choices [][]Candidate `json:"choices"`
}

func (v *Invoice) errf(f string, a ...any)  { v.Errors = append(v.Errors, fmt.Sprintf(f, a...)) }
func (v *Invoice) warnf(f string, a ...any) { v.Warnings = append(v.Warnings, fmt.Sprintf(f, a...)) }

// DocNoRE is the shape CGST Rule 46(b) and Rule 55 give a document number:
// up to sixteen characters, letters, digits, hyphen or slash.
var DocNoRE = regexp.MustCompile(`^[A-Za-z0-9/-]{1,16}$`)

// FY is the Indian financial year of a YYYY-MM-DD date: 2026-12-29 is 2026-27.
func FY(day string) string {
	t, err := ParseDay(day)
	if err != nil {
		return ""
	}
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// Env is everything an invoice is worked out against besides itself.
type Env struct {
	Profile         Profile
	Params          Params
	ParamsConfirmed bool
	Rows            []Row
	Confirmed       map[string]Confirmation
	Limits          []StateLimit
	Now             time.Time
}

// priceLine is one line priced and its rate chosen; shared by invoices and
// challans so both read the table one way.
func priceLine(n int, in LineInput, day string, env Env, errf, warnf, draftf func(string, ...any)) (Line, []Candidate, bool) {
	ln := Line{Desc: strings.TrimSpace(in.Desc), HSN: MatchKey(in.HSN), Unit: strings.TrimSpace(in.Unit)}
	ok := true
	if ln.Desc == "" {
		errf("line %d: describe the goods", n)
	}
	if !hsnRE.MatchString(ln.HSN) {
		errf("line %d: HSN %q must be 4, 6 or 8 digits", n, in.HSN)
	}
	if ln.Unit == "" {
		errf("line %d: give the unit (pcs, m, kg, set)", n)
	}
	var err error
	if ln.Qty, err = ParseQty(in.Qty); err != nil {
		errf("line %d: %v", n, err)
		ok = false
	}
	if ln.Price, err = ParseRupees(in.Price); err != nil {
		errf("line %d unit price: %v", n, err)
		ok = false
	}
	if ok {
		if ln.Taxable, err = LineValue(ln.Qty, ln.Price); err != nil {
			errf("line %d: %v", n, err)
			ok = false
		}
	}
	fit, dated := Lookup(ln.HSN, day, env.Rows, env.Confirmed)
	switch row := strings.TrimSpace(in.Row); row {
	case "own":
		r, err := ParseRate(in.OwnRate)
		if err != nil || strings.TrimSpace(in.OwnRate) == "" {
			errf("line %d: type the rate you are applying (for example 5 or 18)", n)
			return ln, fit, false
		}
		if len([]rune(strings.TrimSpace(in.OwnSource))) < 4 {
			errf("line %d: say where your %s%% comes from (notification, serial number)", n, r)
		}
		if r > 40000 {
			errf("line %d: %s%% is above the highest GST slab (40%%)", n, r)
		}
		if OldSlab(r, day) {
			warnf("line %d: %s%% was abolished for most goods on 22 Sep 2025. Only a few listed goods kept it: be sure yours are among them", n, r)
		}
		if len(fit) > 0 {
			warnf("line %d: the table has %d row(s) for HSN %s, and you typed your own rate instead", n, len(fit), ln.HSN)
		}
		ln.Rate, ln.Basis = r, "Your rate: "+strings.TrimSpace(in.OwnSource)
		ln.Treatment = "taxable"
		if r == 0 {
			ln.Treatment = "nil"
		}
	case "":
		switch {
		case len(fit) > 0:
			errf("line %d: %d row(s) of the table fit HSN %s on %s. Choose the one that describes these goods, or type your own rate", n, len(fit), ln.HSN, day)
		case len(dated) > 0:
			errf("line %d: the table's rows for HSN %s apply from %s; for a supply on %s type the rate that applied then, with its source", n, ln.HSN, dated[0].From, day)
		default:
			errf("line %d: HSN %s is not in this tool's data. Type the rate and where you read it", n, ln.HSN)
		}
		return ln, fit, false
	default:
		var pick *Candidate
		for i := range fit {
			if fit[i].Row.ID == row {
				pick = &fit[i]
			}
		}
		if pick == nil {
			errf("line %d: row %q does not fit HSN %s on %s: choose again", n, row, ln.HSN, day)
			return ln, fit, false
		}
		copyRow := pick.Row
		ln.RowCopy = &copyRow
		ln.Rate = copyRow.Rate
		ln.Basis = fmt.Sprintf("Notification %s, S.No. %s", copyRow.Notification, copyRow.Serial)
		if copyRow.Own {
			ln.Basis = fmt.Sprintf("Your row: %s (%s)", copyRow.Notification, copyRow.Source)
		}
		ln.Treatment = "taxable"
		if copyRow.Exempt {
			ln.Treatment = "exempt"
		}
		if pick.Broader {
			warnf("line %d: your HSN %s is shorter than the row's code; be sure the goods are the row's goods (%s)", n, ln.HSN, copyRow.Goods)
		}
		if !pick.Confirmed {
			draftf("line %d uses table row %s (S.No. %s of %s), which you have not yet checked against the notification. Check it under HSN & rates", n, copyRow.ID, copyRow.Serial, copyRow.Notification)
		}
	}
	return ln, fit, ok
}

// MakeInvoice checks an invoice and works it out. It never decides more than
// the rule it names, and it refuses rather than guesses.
func MakeInvoice(in InvoiceInput, env Env) Invoice {
	v := Invoice{InvoiceInput: in, Errors: []string{}, Warnings: []string{}, Draft: []string{}, Calc: []Line{}, Choices: [][]Candidate{}}
	p := env.Params
	draftf := func(f string, a ...any) { v.Draft = append(v.Draft, fmt.Sprintf(f, a...)) }
	if !env.ParamsConfirmed {
		draftf("The statutory figures in Settings have not been confirmed against current rules")
	}

	v.KindName = kindNames[in.Kind]
	if v.KindName == "" {
		v.errf("choose the kind of supply")
	}
	v.Number = strings.TrimSpace(in.Number)
	if !DocNoRE.MatchString(v.Number) {
		v.errf("invoice number %q: up to 16 letters, digits, hyphen or slash (CGST Rule 46(b))", in.Number)
	}
	today := env.Now.In(IST).Format("2006-01-02")
	if _, err := ParseDay(in.Date); err != nil || !dayRE.MatchString(in.Date) {
		v.errf("invoice date: %q is not YYYY-MM-DD", in.Date)
	} else if in.Date > today {
		v.errf("the invoice is dated %s, after today (%s): an invoice cannot be dated ahead", in.Date, today)
	} else {
		v.FY = FY(in.Date)
	}
	day := in.Date
	if s := strings.TrimSpace(in.SupplyDate); s != "" && s != in.Date {
		if _, err := ParseDay(s); err != nil || !dayRE.MatchString(s) {
			v.errf("date of supply: %q is not YYYY-MM-DD", s)
		} else {
			day = s
			v.warnf("rates are chosen by the date of supply, %s, not the invoice date", s)
		}
	}

	g, st, err := CheckGSTIN(in.SellerGSTIN)
	if err != nil || g == URP {
		v.errf("your GSTIN: %v", orURP(err))
	}
	v.SellerGSTIN, v.SellerState = g, st
	if strings.TrimSpace(in.SellerName) == "" || strings.TrimSpace(in.SellerAddr) == "" {
		v.errf("your name and address must be on the invoice (fill them in Settings)")
	}

	b := in.Buyer
	registered := strings.TrimSpace(b.GSTIN) != ""
	buyerState := b.State
	if registered {
		bg, bst, err := CheckGSTIN(b.GSTIN)
		switch {
		case err != nil || bg == URP:
			v.errf("buyer GSTIN: %v (leave it blank for an unregistered buyer)", orURP(err))
		case bg == g:
			v.errf("the buyer's GSTIN is your own")
		}
		v.Buyer.GSTIN, buyerState = bg, bst
	}
	if strings.TrimSpace(b.Name) == "" && (registered || in.Kind != KindDomestic) {
		v.errf("type the buyer's name")
	}
	export := in.Kind == KindExportLUT || in.Kind == KindExportIGST
	sez := in.Kind == KindSEZLUT || in.Kind == KindSEZIGST
	switch {
	case export:
		if registered {
			v.errf("an export buyer outside India has no GSTIN: leave it blank")
		}
		v.PlaceState = 99
	case sez:
		if !registered {
			v.errf("an SEZ unit or developer is registered: type its GSTIN")
		}
		v.PlaceState = buyerState
	default:
		v.PlaceState = in.POS
		if v.PlaceState == 0 {
			v.PlaceState = buyerState
		}
		if _, ok := States[v.PlaceState]; !ok || v.PlaceState == 99 || v.PlaceState == 97 {
			v.errf("choose the place of supply (the State the goods are delivered in)")
			v.PlaceState = 0
		}
	}
	if (export || sez) && in.Kind != KindExportIGST && in.Kind != KindSEZIGST && len([]rune(strings.TrimSpace(in.LUTRef))) < 4 {
		v.errf("a zero-rated supply without IGST needs your LUT or bond reference (ARN and financial year)")
	}
	// Inter-State unless supplier and place of supply share a State; an SEZ
	// supply is always inter-State (IGST Act section 7(5)(b)).
	v.Intra = !export && !sez && v.SellerState != 0 && v.SellerState == v.PlaceState

	if len(in.Lines) == 0 {
		v.errf("add at least one line")
	}
	for i, li := range in.Lines {
		ln, fit, _ := priceLine(i+1, li, day, env, v.errf, v.warnf, draftf)
		v.Choices = append(v.Choices, fit)
		if export || sez {
			if ln.Treatment == "exempt" || ln.Treatment == "nil" {
				ln.Rate = 0
			}
			ln.Treatment = "zero-rated"
			if in.Kind == KindExportLUT || in.Kind == KindSEZLUT {
				ln.Basis += "; zero-rated under LUT or bond, no IGST charged"
				ln.Rate = 0
			}
		}
		switch {
		case v.Intra:
			ln.CGST, ln.SGST = Tax(ln.Taxable, ln.Rate/2), Tax(ln.Taxable, ln.Rate/2)
		default:
			ln.IGST = Tax(ln.Taxable, ln.Rate)
		}
		ln.Total = ln.Taxable + ln.CGST + ln.SGST + ln.IGST
		addTotals(&v.Totals, ln)
		if ln.RowCopy != nil && ln.RowCopy.Exempt {
			v.warnf("line %d is exempt under S.No. %s on this condition: %s", i+1, ln.RowCopy.Serial, ln.RowCopy.Condition)
		}
		v.Calc = append(v.Calc, ln)
	}
	if v.Totals.Total > MaxTaxable {
		v.errf("the invoice total is too large for this tool")
	}

	// Which document this is.
	nonTaxed, taxed := 0, 0
	for _, l := range v.Calc {
		if l.Treatment == "exempt" || l.Treatment == "nil" {
			nonTaxed++
		} else {
			taxed++
		}
	}
	switch {
	case export || sez:
		v.DocType, v.DocRule = "Tax invoice", "CGST Rule 46"
		if in.Kind == KindExportLUT || in.Kind == KindSEZLUT {
			v.Endorsement = "SUPPLY MEANT FOR EXPORT/SUPPLY TO SEZ UNIT OR SEZ DEVELOPER FOR AUTHORISED OPERATIONS UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX"
		} else {
			v.Endorsement = "SUPPLY MEANT FOR EXPORT/SUPPLY TO SEZ UNIT OR SEZ DEVELOPER FOR AUTHORISED OPERATIONS ON PAYMENT OF INTEGRATED TAX"
		}
	case taxed == 0 && nonTaxed > 0:
		v.DocType, v.DocRule = "Bill of supply", "CGST Rule 49: no tax may be charged on exempt goods"
	case taxed > 0 && nonTaxed > 0 && !registered:
		v.DocType, v.DocRule = "Invoice-cum-bill of supply", "CGST Rule 46A: taxable and exempt goods to an unregistered buyer"
	case taxed > 0 && nonTaxed > 0:
		v.DocType = "Tax invoice"
		v.errf("this has taxable and exempt lines for a registered buyer. Rule 46A allows one invoice-cum-bill of supply only for an unregistered buyer: issue a tax invoice for the taxable lines and a bill of supply for the exempt ones")
	default:
		v.DocType, v.DocRule = "Tax invoice", "CGST Rule 46"
	}

	// HSN digits (Notification 78/2020): judged on last year's turnover.
	need := 0
	switch {
	case env.Profile.PrevAATO == nil:
		v.warnf("last year's turnover is not entered in Settings, so the number of HSN digits this invoice needs was not checked")
	case *env.Profile.PrevAATO > p.HSNSplitAbove:
		need = p.HSNDigitsLarge
	case registered || sez:
		need = p.HSNDigitsSmall
	}
	for i, l := range v.Calc {
		if need > 0 && len(l.HSN) < need {
			v.errf("line %d: HSN %s has %d digits; at your turnover this invoice needs at least %d (Notification 78/2020)", i+1, l.HSN, len(l.HSN), need)
		}
	}

	// Unregistered buyer at Rs 50,000 or more of taxable supply: name, address and State.
	// Rule 46(e) counts the taxable supply, so exempt and nil lines are left out.
	if !registered && !export && v.Totals.Taxable-v.Totals.NonTaxed >= p.B2CDetailsFrom && (strings.TrimSpace(b.Name) == "" || strings.TrimSpace(b.Addr) == "") {
		v.errf("an unregistered buyer's name and delivery address must be on an invoice of Rs %s or more (CGST Rule 46(e), as this tool reads it: check current rules)", p.B2CDetailsFrom)
	}

	v.IRN = irnVerdict(v, registered || sez || export, env)
	if v.IRN.Code == "unknown" {
		draftf("%s", v.IRN.Text)
	}
	if v.IRN.Code == "needed" {
		if late := lateFor(env, in.Date); late != "" {
			v.warnf("%s", late)
		}
	}
	v.EWB = Verdict{"unknown", "Put right the errors above first: until the value and the place of supply are known, whether an e-way bill is needed cannot be told.", "CGST Rule 138"}
	if len(v.Errors) == 0 {
		v.EWB = EWBVerdict(facts(v.Calc, v.Intra, v.SellerState, false), p, env.Limits)
	}
	v.Ready = len(v.Errors) == 0 && len(v.Draft) == 0
	return v
}

func orURP(err error) error {
	if err == nil {
		return fmt.Errorf("URP is not a GSTIN here")
	}
	return err
}

func irnVerdict(v Invoice, b2bOrExport bool, env Env) Verdict {
	p := env.Params
	const rule = "Notification 13/2020-Central Tax as amended by 10/2023-Central Tax"
	switch {
	case v.DocType == "Bill of supply":
		return Verdict{"not-needed", "No IRN: e-invoicing is for tax invoices, and this is a bill of supply.", rule}
	case !b2bOrExport:
		return Verdict{"not-needed", "No IRN: e-invoicing covers supplies to registered buyers and exports, not sales to unregistered buyers.", rule}
	case env.Profile.MaxAATO == nil:
		return Verdict{"unknown", "Your highest turnover in any year from 2017-18 is not entered in Settings, so whether this invoice needs an IRN cannot be told.", rule}
	case *env.Profile.MaxAATO > p.EInvoiceAbove:
		return Verdict{"needed", fmt.Sprintf("IRN needed: your turnover of Rs %s in a year from 2017-18 is above Rs %s. Report the invoice on the IRP and record the IRN here; without it the invoice is not valid.", *env.Profile.MaxAATO, p.EInvoiceAbove), rule}
	default:
		return Verdict{"not-needed", fmt.Sprintf("No IRN: your highest turnover, Rs %s, is not above Rs %s.", *env.Profile.MaxAATO, p.EInvoiceAbove), rule}
	}
}

// lateFor warns when an invoice is past the IRP's reporting limit for a
// business at or above the turnover the limit applies to. Both turnovers are
// looked at, and the larger is used, so the warning errs towards showing.
func lateFor(env Env, docDate string) string {
	p := env.Params
	big := Paise(0)
	for _, t := range []*Paise{env.Profile.MaxAATO, env.Profile.PrevAATO} {
		if t != nil && *t > big {
			big = *t
		}
	}
	d, err := ParseDay(docDate)
	if err != nil || big < p.LateReportFrom {
		return ""
	}
	if age := DaysBetween(d, env.Now); age > p.LateReportDays {
		return fmt.Sprintf("the invoice is %d days old; at turnover of Rs %s or more the IRP refuses a document older than %d days (GSTN advisory, from 1 Apr 2025)", age, p.LateReportFrom, p.LateReportDays)
	}
	return ""
}

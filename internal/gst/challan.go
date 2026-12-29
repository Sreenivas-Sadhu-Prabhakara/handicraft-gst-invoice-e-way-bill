package gst

import (
	"fmt"
	"strings"
	"time"
)

// Party is the place goods go to on a challan.
type Party struct {
	GSTIN string `json:"gstin"` // optional: an unregistered job worker, or a venue
	Name  string `json:"name"`
	Addr  string `json:"addr"`
	Place string `json:"place"`
	PIN   string `json:"pin"`
	State int    `json:"state"` // needed when there is no GSTIN
}

// Purposes a delivery challan is raised for, with the NIC sub-supply type an
// e-way bill for it carries (NIC master codes, as tabulated by
// https://gstzen.in/a/supply-type-document-type-mapping-with-master-codes-for-eway-bill.html,
// copied from the reviewed MSME-467 tool).
const (
	PurposeExhibition = "exhibition"
	PurposeJobWork    = "jobwork"
	PurposeOwnUse     = "ownuse"
)

var purposeNames = map[string]string{
	PurposeExhibition: "To an exhibition or fair (sub-supply type 12)",
	PurposeJobWork:    "To a job worker (sub-supply type 4)",
	PurposeOwnUse:     "For own use, inside your own State (sub-supply type 5)",
}

// PurposeNames are the challan purposes offered, for the interface.
func PurposeNames() map[string]string { return purposeNames }

// Goods classes for job work, which decide the legal return clock.
const (
	ClassInputs  = "inputs"
	ClassCapital = "capital"
	ClassTools   = "tools"
)

// ChallanInput is a delivery challan as typed. A challan moves goods without
// a sale (CGST Rule 55): no tax is charged on it.
type ChallanInput struct {
	Number     string      `json:"number"`
	Date       string      `json:"date"` // the day the goods leave
	Purpose    string      `json:"purpose"`
	GoodsClass string      `json:"goodsClass"`
	Event      string      `json:"event"` // exhibition name, or job-work process
	FromGSTIN  string      `json:"fromGstin"`
	FromName   string      `json:"fromName"`
	FromAddr   string      `json:"fromAddr"`
	To         Party       `json:"to"`
	DueBack    string      `json:"dueBack"` // the shop's own date, optional
	Lines      []LineInput `json:"lines"`
}

// Challan is a challan worked out. Issued, it is stored exactly so.
type Challan struct {
	ChallanInput
	FY          string        `json:"fy"`
	PurposeName string        `json:"purposeName"`
	SubType     int           `json:"subType"`
	FromState   int           `json:"fromState"`
	ToState     int           `json:"toState"`
	Intra       bool          `json:"intra"`
	Calc        []Line        `json:"calc"`
	Totals      Totals        `json:"totals"`
	ReturnBy    string        `json:"returnBy"` // the legal limit, empty when none
	ClockRule   string        `json:"clockRule"`
	EWB         Verdict       `json:"ewb"`
	Errors      []string      `json:"errors"`
	Warnings    []string      `json:"warnings"`
	Draft       []string      `json:"draft"`
	Ready       bool          `json:"ready"`
	Choices     [][]Candidate `json:"choices"`
}

func (c *Challan) errf(f string, a ...any)  { c.Errors = append(c.Errors, fmt.Sprintf(f, a...)) }
func (c *Challan) warnf(f string, a ...any) { c.Warnings = append(c.Warnings, fmt.Sprintf(f, a...)) }

// AddYears is the same calendar date years later. 29 February, in a year
// with none, lands on 28 February: the earlier day, so a legal limit is
// never shown a day later than it can be.
func AddYears(day string, years int) string {
	t, err := ParseDay(day)
	if err != nil {
		return ""
	}
	u := t.AddDate(years, 0, 0)
	if u.Day() != t.Day() {
		u = u.AddDate(0, 0, -u.Day())
	}
	return u.Format("2006-01-02")
}

// MakeChallan checks a challan and works it out, with the e-way bill test
// for its value and, for job work, the section 143 return limit.
func MakeChallan(in ChallanInput, env Env) Challan {
	c := Challan{ChallanInput: in, Errors: []string{}, Warnings: []string{}, Draft: []string{}, Calc: []Line{}, Choices: [][]Candidate{}}
	p := env.Params
	draftf := func(f string, a ...any) { c.Draft = append(c.Draft, fmt.Sprintf(f, a...)) }
	if !env.ParamsConfirmed {
		draftf("The statutory figures in Settings have not been confirmed against current rules")
	}
	c.Number = strings.TrimSpace(in.Number)
	if !DocNoRE.MatchString(c.Number) {
		c.errf("challan number %q: up to 16 letters, digits, hyphen or slash (CGST Rule 55)", in.Number)
	}
	today := env.Now.In(IST).Format("2006-01-02")
	if _, err := ParseDay(in.Date); err != nil || !dayRE.MatchString(in.Date) {
		c.errf("date the goods leave: %q is not YYYY-MM-DD", in.Date)
	} else if in.Date > today {
		c.errf("the challan is dated %s, after today (%s)", in.Date, today)
	} else {
		c.FY = FY(in.Date)
	}
	if in.DueBack != "" {
		if _, err := ParseDay(in.DueBack); err != nil || in.DueBack < in.Date {
			c.errf("your due-back date %q must be YYYY-MM-DD and not before the challan date", in.DueBack)
		}
	}

	g, st, err := CheckGSTIN(in.FromGSTIN)
	if err != nil || g == URP {
		c.errf("your GSTIN: %v", orURP(err))
	}
	c.FromGSTIN, c.FromState = g, st
	if strings.TrimSpace(in.FromName) == "" || strings.TrimSpace(in.FromAddr) == "" {
		c.errf("your name and address must be on the challan (fill them in Settings)")
	}
	to := in.To
	c.ToState = to.State
	if strings.TrimSpace(to.GSTIN) != "" {
		tg, tst, err := CheckGSTIN(to.GSTIN)
		if err != nil || tg == URP {
			c.errf("destination GSTIN: %v (leave it blank if there is none)", orURP(err))
		}
		c.To.GSTIN, c.ToState = tg, tst
	}
	if _, ok := States[c.ToState]; !ok || c.ToState == 99 || c.ToState == 97 {
		c.errf("choose the State the goods go to")
		c.ToState = 0
	}
	if strings.TrimSpace(to.Name) == "" || strings.TrimSpace(to.Place) == "" {
		c.errf("type who or where the goods go to, and the town")
	}
	if !ValidPIN(to.PIN) {
		c.errf("destination PIN %q is not a six-digit Indian PIN code", to.PIN)
	}
	c.Intra = c.FromState != 0 && c.FromState == c.ToState

	c.PurposeName = purposeNames[in.Purpose]
	switch in.Purpose {
	case PurposeExhibition:
		c.SubType = 12
		if !c.Intra && c.ToState != 0 {
			c.warnf("the exhibition is in %s, outside your State. To sell there you need GST registration in %s as a casual taxable person (CGST section 27), and the sales are invoiced under that GSTIN, not this one", States[c.ToState], States[c.ToState])
		}
	case PurposeJobWork:
		c.SubType = 4
		switch in.GoodsClass {
		case ClassInputs:
			c.ReturnBy = AddYears(in.Date, p.JobWorkInputsYears)
			c.ClockRule = fmt.Sprintf("CGST Act section 143(1)(a): inputs must be back, or supplied from the job worker's place, within %d year(s) of being sent out. Otherwise they are treated as supplied on %s, the day they left (section 143(3)), with tax and interest. The Commissioner may extend the limit.", p.JobWorkInputsYears, in.Date)
		case ClassCapital:
			c.ReturnBy = AddYears(in.Date, p.JobWorkCapYears)
			c.ClockRule = fmt.Sprintf("CGST Act section 143(1)(b): capital goods must be back within %d years of being sent out. Otherwise they are treated as supplied on %s, the day they left (section 143(4)), with tax and interest. The Commissioner may extend the limit.", p.JobWorkCapYears, in.Date)
		case ClassTools:
			c.ClockRule = "Moulds, dies, jigs, fixtures and tools have no return limit (CGST Act section 143, proviso)."
		default:
			c.errf("say whether the goods are inputs, capital goods, or moulds, dies, jigs and tools: it decides the return limit")
		}
		c.warnf("goods sent to and received from job workers are reported on Form ITC-04 (CGST Rule 45). This tool keeps the challans; it does not prepare that form")
	case PurposeOwnUse:
		c.SubType = 5
		if !c.Intra && c.ToState != 0 {
			c.errf("your own premises in another State are a separate registration (distinct persons): moving stock there is a supply and needs a tax invoice, not a challan")
		}
	default:
		c.errf("choose why the goods are moving")
	}

	if len(in.Lines) == 0 {
		c.errf("add at least one line")
	}
	valueOK := len(in.Lines) > 0
	for i, li := range in.Lines {
		ln, fit, ok := priceLine(i+1, li, in.Date, env, c.errf, c.warnf, draftf)
		valueOK = valueOK && ok
		c.Choices = append(c.Choices, fit)
		if c.Intra {
			ln.CGST, ln.SGST = Tax(ln.Taxable, ln.Rate/2), Tax(ln.Taxable, ln.Rate/2)
		} else {
			ln.IGST = Tax(ln.Taxable, ln.Rate)
		}
		ln.Total = ln.Taxable + ln.CGST + ln.SGST + ln.IGST
		addTotals(&c.Totals, ln)
		c.Calc = append(c.Calc, ln)
	}
	if valueOK && c.FromState != 0 && c.ToState != 0 {
		c.EWB = EWBVerdict(facts(c.Calc, c.Intra, c.FromState, in.Purpose == PurposeJobWork), p, env.Limits)
	} else {
		c.EWB = Verdict{"unknown", "Put right the errors above first: until the value and both States are known, whether an e-way bill is needed cannot be told.", "CGST Rule 138"}
	}
	c.Ready = len(c.Errors) == 0 && len(c.Draft) == 0
	return c
}

func addTotals(t *Totals, ln Line) {
	t.Taxable += ln.Taxable
	if ln.Treatment == "exempt" || ln.Treatment == "nil" {
		t.NonTaxed += ln.Taxable
	}
	t.CGST += ln.CGST
	t.SGST += ln.SGST
	t.IGST += ln.IGST
	t.Total += ln.Total
}

// JobClock is where a job-work challan's legal limit stands on a day.
type JobClock struct {
	ReturnBy string `json:"returnBy"`
	DaysLeft int    `json:"daysLeft"`
	State    string `json:"state"` // back, none, running, soon, overdue
	Text     string `json:"text"`
}

// ClockAt says where a challan's return limit stands at now. backOn is the
// date every item was recorded back, or empty.
func ClockAt(c Challan, backOn string, warnDays int, now time.Time) JobClock {
	j := JobClock{ReturnBy: c.ReturnBy}
	switch {
	case backOn != "":
		j.State, j.Text = "back", "All goods recorded back on "+backOn+"."
	case c.ReturnBy == "":
		j.State, j.Text = "none", "This tool holds no return limit for these goods. Goods left with a buyer on approval, or sold, still need an invoice."
		if c.Purpose == PurposeJobWork {
			j.Text = "No legal return limit: moulds, dies, jigs, fixtures and tools."
		}
	default:
		end, _ := ParseDay(c.ReturnBy)
		j.DaysLeft = DaysBetween(now, end)
		switch {
		case j.DaysLeft < 0:
			j.State = "overdue"
			j.Text = fmt.Sprintf("OVERDUE since %s: the goods not back are treated as supplied on %s, the day they left. Tax and interest are due on them (CGST Act section 143).", c.ReturnBy, c.Date)
		case j.DaysLeft <= warnDays:
			j.State = "soon"
			j.Text = fmt.Sprintf("%d day(s) left: bring the goods back, or supply them from the job worker's place, by %s.", j.DaysLeft, c.ReturnBy)
		default:
			j.State = "running"
			j.Text = fmt.Sprintf("Back by %s, %d days from now.", c.ReturnBy, j.DaysLeft)
		}
	}
	return j
}

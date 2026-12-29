package gst

import (
	"fmt"
	"strings"
	"time"
)

// StateLimit is a State's own value limit for movement inside that State.
// The tool has none built in, because none was checked (law check of
// 22 December 2026); the operator enters their State's, with its source.
type StateLimit struct {
	State      int    `json:"state"`
	LimitPaise Paise  `json:"limitPaise"`
	Source     string `json:"source"`
}

// CheckStateLimit refuses a State limit with no source or an unknown State.
func CheckStateLimit(l StateLimit) error {
	if _, ok := States[l.State]; !ok || l.State == 99 || l.State == 97 {
		return fmt.Errorf("%02d is not a State or Union territory code", l.State)
	}
	if l.LimitPaise < 0 {
		return fmt.Errorf("a limit cannot be negative")
	}
	if len([]rune(strings.TrimSpace(l.Source))) < 4 {
		return fmt.Errorf("say where the limit for %s comes from (notification number and date)", States[l.State])
	}
	return nil
}

// Facts are what the e-way bill test of Rule 138 looks at.
type Facts struct {
	Invoice   Paise `json:"invoice"`  // the document total including tax
	Excluded  Paise `json:"excluded"` // lines of exempt goods, left out of the value
	Value     Paise `json:"value"`
	AllExempt bool  `json:"allExempt"`
	Intra     bool  `json:"intra"`
	FromState int   `json:"fromState"`
	JobWork   bool  `json:"jobWork"`
}

func facts(lines []Line, intra bool, from int, jobWork bool) Facts {
	f := Facts{Intra: intra, FromState: from, JobWork: jobWork, AllExempt: len(lines) > 0}
	for _, l := range lines {
		f.Invoice += l.Total
		if l.RowCopy != nil && l.RowCopy.Exempt {
			f.Excluded += l.Total
		} else {
			f.AllExempt = false
		}
	}
	f.Value = f.Invoice - f.Excluded
	return f
}

// EWBVerdict is whether CGST Rule 138 needs an e-way bill for a consignment,
// always with the rule it came from. It is MSME-467's tested verdict, with
// the exempt-goods list being the exemption rows of this tool's table.
func EWBVerdict(f Facts, p Params, limits []StateLimit) Verdict {
	limit, from := p.EWBAbove, "CGST Rule 138(1)"
	if f.Intra {
		for _, l := range limits {
			if l.State == f.FromState {
				limit, from = l.LimitPaise, "your entry for "+States[l.State]+" ("+l.Source+")"
			}
		}
	}
	var also []string
	if f.Excluded > 0 && !f.AllExempt {
		also = append(also, fmt.Sprintf("Rs %s of exempt goods is left out of the value.", f.Excluded))
	}
	if f.Intra && from == "CGST Rule 138(1)" {
		also = append(also, fmt.Sprintf("Movement inside %s: a State can set its own limit, and none is entered in Settings, so the Rule 138(1) figure was used. Check your State's rule.", States[f.FromState]))
	}
	tail := ""
	if len(also) > 0 {
		tail = " " + strings.Join(also, " ")
	}
	switch {
	case f.AllExempt:
		return Verdict{"exempt", "No e-way bill needed: every line is goods in the exemption notification (10/2025, read as the list Rule 138(14)(e) points to; the rule text still names 2/2017). Carry the bill of supply or challan.", "CGST Rule 138(14)(e)"}
	case !f.Intra && f.JobWork:
		return Verdict{"needed", fmt.Sprintf("E-way bill needed at any value: goods going to a job worker in another State (value Rs %s).%s", f.Value, tail), "CGST Rule 138(1), proviso"}
	case f.Value > limit:
		return Verdict{"needed", fmt.Sprintf("E-way bill needed: the consignment value Rs %s (including tax) is above Rs %s.%s", f.Value, limit, tail), from}
	case f.Value == limit:
		return Verdict{"not-needed", fmt.Sprintf("Not needed by value: Rs %s is exactly the limit, and the rule says 'exceeding'. One paisa more and it would be needed. You may still generate one.%s", f.Value, tail), from}
	default:
		return Verdict{"not-needed", fmt.Sprintf("Not needed by value: Rs %s is not above Rs %s. You may still generate one.%s", f.Value, limit, tail), from}
	}
}

// Modes are the transport modes, with their NIC codes. Metro rail (added on
// 1 November 2026) is not offered: its code was not found.
var Modes = map[string]string{"road": "1", "rail": "2", "air": "3", "ship": "4"}

// EWBInput is an e-way bill the operator generated on the portal, recorded
// against one of their documents.
type EWBInput struct {
	Doc         string `json:"doc"`
	Number      string `json:"number"`
	GeneratedAt string `json:"generatedAt"` // as the portal printed it, IST
	DistanceKm  int    `json:"distanceKm"`
	Mode        string `json:"mode"`
	ODC         bool   `json:"odc"`
	Vehicle     string `json:"vehicle"`
}

// EWB is a recorded e-way bill with the clock figures it was recorded under.
type EWB struct {
	Doc         string    `json:"doc"`
	Number      string    `json:"number"`
	GeneratedAt time.Time `json:"generatedAt"`
	DistanceKm  int       `json:"distanceKm"`
	Mode        string    `json:"mode"`
	ODC         bool      `json:"odc"`
	Vehicle     string    `json:"vehicle"`
	Rules       Snapshot  `json:"rules"`
}

// CheckEWB validates an e-way bill against the document it moves.
func CheckEWB(in EWBInput, docDate string, p Params, now time.Time) (EWB, error) {
	no, err := NormaliseEWBNo(in.Number)
	if err != nil {
		return EWB{}, err
	}
	at, err := ParseIST(in.GeneratedAt)
	if err != nil {
		return EWB{}, fmt.Errorf("generated at: %v", err)
	}
	if at.After(now.Add(5 * time.Minute)) {
		return EWB{}, fmt.Errorf("generated at %s is in the future", FormatIST(at))
	}
	d, err := ParseDay(docDate)
	if err != nil {
		return EWB{}, err
	}
	age := DaysBetween(d, at)
	switch {
	case age < 0:
		return EWB{}, fmt.Errorf("the bill is generated before the document date %s", docDate)
	case p.MaxDocAgeDays > 0 && age > p.MaxDocAgeDays:
		return EWB{}, fmt.Errorf("the document is %d days older than the bill; the portal refuses documents older than %d days", age, p.MaxDocAgeDays)
	}
	if _, ok := Modes[in.Mode]; !ok {
		return EWB{}, fmt.Errorf("choose how the goods travel")
	}
	if in.DistanceKm < 1 || in.DistanceKm > MaxKm {
		return EWB{}, fmt.Errorf("distance %d km: type whole km from 1 to %d (no route inside India is longer)", in.DistanceKm, MaxKm)
	}
	return EWB{Doc: in.Doc, Number: no, GeneratedAt: at, DistanceKm: in.DistanceKm, Mode: in.Mode, ODC: in.ODC,
		Vehicle: NormaliseID(in.Vehicle), Rules: p.Snapshot()}, nil
}

// EWBStatus is where a recorded bill stands at one moment. Extensions are not
// tracked here: once one is made on the portal, the tool's expiry is out of
// date, and it says so.
type EWBStatus struct {
	EWB
	Days       int       `json:"days"`
	ValidUntil time.Time `json:"validUntil"`
	Opens      time.Time `json:"opens"`
	Closes     time.Time `json:"closes"`
	Cap        time.Time `json:"cap"`
	State      string    `json:"state"` // running, window, grace, expired, arrived
	Text       string    `json:"text"`
}

// StatusOf works a bill's clock out at now. arrived is when the goods were
// recorded as arrived, or zero.
func StatusOf(b EWB, arrived, now time.Time) EWBStatus {
	s := EWBStatus{EWB: b, Days: ValidityDays(b.DistanceKm, b.ODC, b.Rules)}
	s.ValidUntil = ValidUntil(b.GeneratedAt, s.Days)
	s.Opens = s.ValidUntil.Add(-time.Duration(b.Rules.ExtendBeforeHours) * time.Hour)
	s.Closes = s.ValidUntil.Add(time.Duration(b.Rules.ExtendAfterHours) * time.Hour)
	if b.Rules.MaxLifeDays > 0 {
		s.Cap = ValidUntil(b.GeneratedAt, b.Rules.MaxLifeDays)
	}
	switch {
	case !arrived.IsZero():
		s.State, s.Text = "arrived", "Goods recorded as arrived at "+FormatIST(arrived)+"."
	case now.After(s.Closes):
		s.State, s.Text = "expired", fmt.Sprintf("EXPIRED at %s and past the extension window (closed %s). If the goods are still moving, generate a new bill; if you extended it on the portal, the portal's date now governs.", FormatIST(s.ValidUntil), FormatIST(s.Closes))
	case now.After(s.ValidUntil):
		s.State, s.Text = "grace", fmt.Sprintf("EXPIRED at %s. Goods must not move on it. It can still be extended on the portal until %s.", FormatIST(s.ValidUntil), FormatIST(s.Closes))
	case !now.Before(s.Opens):
		s.State, s.Text = "window", fmt.Sprintf("Valid until %s. The extension window is open now, until %s.", FormatIST(s.ValidUntil), FormatIST(s.Closes))
	default:
		s.State, s.Text = "running", fmt.Sprintf("Valid until %s (%d day(s) for %d km). Extension window opens %s.", FormatIST(s.ValidUntil), s.Days, b.DistanceKm, FormatIST(s.Opens))
	}
	return s
}

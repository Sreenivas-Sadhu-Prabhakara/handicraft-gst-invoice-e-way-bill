package gst

import (
	"errors"
	"time"
)

// IST is India Standard Time. Dates of supply, financial years and e-way bill
// days are all worked in IST, whatever the computer's own zone is.
var IST = time.FixedZone("IST", 5*3600+1800)

// Params are every statutory figure the tool depends on. All of them live in
// this one file, all are shown in Settings with their source, all can be
// changed there, and none is used to issue a document until the operator has
// confirmed the set (Book.ParamsConfirmed), because the notified rule wins
// over this file.
type Params struct {
	EInvoiceAbove      Paise `json:"eInvoiceAbove"`      // IRN needed when AATO exceeds this
	LateReportFrom     Paise `json:"lateReportFrom"`     // 30-day limit applies at AATO of this or more
	LateReportDays     int   `json:"lateReportDays"`     // days from document date
	HSNSplitAbove      Paise `json:"hsnSplitAbove"`      // AATO above which more HSN digits are needed
	HSNDigitsSmall     int   `json:"hsnDigitsSmall"`     // B2B, AATO up to the split
	HSNDigitsLarge     int   `json:"hsnDigitsLarge"`     // every invoice, AATO above the split
	B2CDetailsFrom     Paise `json:"b2cDetailsFrom"`     // unregistered buyer's name and address needed from
	EWBAbove           Paise `json:"ewbAbove"`           // e-way bill needed above this consignment value
	KmPerDay           int   `json:"kmPerDay"`           // normal cargo
	ODCKmPerDay        int   `json:"odcKmPerDay"`        // over-dimensional or with a ship leg
	ExtendBeforeHours  int   `json:"extendBeforeHours"`  // extension window opens
	ExtendAfterHours   int   `json:"extendAfterHours"`   // extension window closes
	MaxDocAgeDays      int   `json:"maxDocAgeDays"`      // oldest base document the portal takes
	MaxLifeDays        int   `json:"maxLifeDays"`        // longest life with extensions
	JobWorkInputsYears int   `json:"jobWorkInputsYears"` // section 143(1)(a)
	JobWorkCapYears    int   `json:"jobWorkCapYears"`    // section 143(1)(b)
	JobWorkWarnDays    int   `json:"jobWorkWarnDays"`    // the tool's own warning lead
}

// DefaultParams are the figures the tool starts with, each one listed in
// Sources with where it was read and when.
func DefaultParams() Params {
	return Params{
		EInvoiceAbove:      5_00_00_000_00,
		LateReportFrom:     10_00_00_000_00,
		LateReportDays:     30,
		HSNSplitAbove:      5_00_00_000_00,
		HSNDigitsSmall:     4,
		HSNDigitsLarge:     6,
		B2CDetailsFrom:     50_000_00,
		EWBAbove:           50_000_00,
		KmPerDay:           200,
		ODCKmPerDay:        20,
		ExtendBeforeHours:  8,
		ExtendAfterHours:   8,
		MaxDocAgeDays:      180,
		MaxLifeDays:        360,
		JobWorkInputsYears: 1,
		JobWorkCapYears:    3,
		JobWorkWarnDays:    60,
	}
}

// Source says where a default came from. Unverified marks a figure no source
// opened for this tool confirmed.
type Source struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Rule       string `json:"rule"`
	From       string `json:"from"`
	URL        string `json:"url"`
	Own        bool   `json:"own"`
	Unverified bool   `json:"unverified"`
}

const (
	cbicRule138 = "https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter16/rule138_v1.00.html"
	cbicSec143  = "https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/acts/2017_CGST_act/active/chapter21/section143_v1.00.html"
	srcEInv     = "https://www.dhruvaadvisors.com/wp-content/uploads/2026/11/57th-GST-Council-Meeting.pdf"
	srcLate     = "https://www.mahagst.gov.in/public/uploads/gstnadvisory/1760531580_293%20Advisory%20Time%20Limit%20for%20Reporting%20e%20Invoice%20on%20the%20IRP%20Portal%20%20Lowering%20of%20Threshold%20to%20AATO%2010%20Crores%20and%20Above.pdf"
	srcHSN      = "https://www.gstcouncil.gov.in/sites/default/files/2024-05/notfctn-78-central-tax-english-2020.pdf"
	srcPortal   = "https://busy.in/business-updates/e-way-bill-changes-2026-gstn-puts-august-updates-on-hold/"
)

// Sources lists each parameter's source. All but the HSN-digit figures come
// from the law check of 22 December 2026, confirmed by a second agent; the
// HSN-digit figures from a search on 29 December 2026 (PIB release and
// summaries of Notification 78/2020; its Gazette text was not opened).
var Sources = []Source{
	{"eInvoiceAbove", "E-invoice (IRN) needed when turnover in any year from 2017-18 exceeded (Rs)", "Notification 13/2020-Central Tax as amended by 10/2023-Central Tax", "2023-08-01", srcEInv, false, false},
	{"lateReportFrom", "30-day reporting limit applies at turnover of (Rs)", "GSTN advisory on the time limit for reporting e-invoices on the IRP", "2025-04-01", srcLate, false, false},
	{"lateReportDays", "Days from document date to report it on the IRP", "GSTN advisory on the time limit for reporting e-invoices on the IRP", "2025-04-01", srcLate, false, false},
	{"hsnSplitAbove", "Turnover above which 6 HSN digits are needed (Rs)", "Notification 78/2020-Central Tax of 15 Oct 2020; the test is the preceding financial year's turnover. B2C wording read only in summaries", "2021-04-01", srcHSN, false, false},
	{"hsnDigitsSmall", "HSN digits on B2B invoices, turnover up to that figure", "Notification 78/2020-Central Tax of 15 Oct 2020; the test is the preceding financial year's turnover. B2C wording read only in summaries", "2021-04-01", srcHSN, false, false},
	{"hsnDigitsLarge", "HSN digits on every invoice, turnover above that figure", "Notification 78/2020-Central Tax of 15 Oct 2020; the test is the preceding financial year's turnover. B2C wording read only in summaries", "2021-04-01", srcHSN, false, false},
	{"b2cDetailsFrom", "Unregistered buyer's name and delivery address needed when the taxable supply on an invoice is (Rs)", "CGST Rule 46(e), from this tool's reading of the rule, not a source opened for it: check current rules", "", "", false, true},
	{"ewbAbove", "E-way bill needed when consignment value including tax exceeds (Rs)", "CGST Rule 138(1)", "2018-04-01", cbicRule138, false, false},
	{"kmPerDay", "Km per day of e-way bill validity, normal cargo", "CGST Rule 138(10)", "2021-01-01", cbicRule138, false, false},
	{"odcKmPerDay", "Km per day, over-dimensional cargo or a ship leg", "CGST Rule 138(10)", "2021-01-01", cbicRule138, false, false},
	{"extendBeforeHours", "Extension window opens, hours before expiry", "E-way bill portal practice (the rule says within eight hours from expiry)", "2019-06-28", "https://calcguru.in/eway-bill-validity-extension-detention-section-129/", false, false},
	{"extendAfterHours", "Extension window closes, hours after expiry", "CGST Rule 138(10), proviso", "2019-06-28", cbicRule138, false, false},
	{"maxDocAgeDays", "Oldest invoice or challan the portal accepts, days", "E-way bill portal limit (not in the rule text)", "2025-01-01", srcPortal, false, false},
	{"maxLifeDays", "Longest life of an e-way bill with extensions, days", "E-way bill portal limit (not in the rule text)", "2025-01-01", srcPortal, false, false},
	{"jobWorkInputsYears", "Inputs sent for job work must be back within, years", "CGST Act section 143(1)(a)", "2017-07-01", cbicSec143, false, false},
	{"jobWorkCapYears", "Capital goods sent for job work must be back within, years", "CGST Act section 143(1)(b)", "2017-07-01", cbicSec143, false, false},
	{"jobWorkWarnDays", "Warn this many days before the job-work limit ends", "This tool's own default, not a rule", "", "", true, false},
}

// Validate refuses a parameter set the arithmetic cannot use.
func (p Params) Validate() error {
	switch {
	case p.EInvoiceAbove < 0 || p.LateReportFrom < 0 || p.HSNSplitAbove < 0 || p.EWBAbove < 0 || p.B2CDetailsFrom < 0:
		return errors.New("a money limit cannot be negative")
	case p.LateReportDays < 1 || p.LateReportDays > 3650:
		return errors.New("the reporting limit must be 1 to 3650 days")
	case p.HSNDigitsSmall != 4 && p.HSNDigitsSmall != 6 && p.HSNDigitsSmall != 8,
		p.HSNDigitsLarge != 4 && p.HSNDigitsLarge != 6 && p.HSNDigitsLarge != 8:
		return errors.New("HSN digits must be 4, 6 or 8")
	case p.KmPerDay < 1 || p.KmPerDay > 5000 || p.ODCKmPerDay < 1 || p.ODCKmPerDay > 5000:
		return errors.New("km per day must be 1 to 5000")
	case p.ExtendBeforeHours < 0 || p.ExtendBeforeHours > 72 || p.ExtendAfterHours < 0 || p.ExtendAfterHours > 72:
		return errors.New("the extension window must be 0 to 72 hours either side of expiry")
	case p.MaxDocAgeDays < 0 || p.MaxLifeDays < 0:
		return errors.New("a day limit cannot be negative; use 0 for no limit")
	case p.JobWorkInputsYears < 1 || p.JobWorkInputsYears > 10 || p.JobWorkCapYears < 1 || p.JobWorkCapYears > 10:
		return errors.New("the job-work limits must be 1 to 10 years")
	case p.JobWorkWarnDays < 0 || p.JobWorkWarnDays > 365:
		return errors.New("the job-work warning must be 0 to 365 days")
	}
	return nil
}

// Snapshot is the part of Params that decides a recorded e-way bill's clock,
// copied into it when recorded so a later change in Settings cannot move the
// expiry of a bill already on the road.
type Snapshot struct {
	KmPerDay          int `json:"kmPerDay"`
	ODCKmPerDay       int `json:"odcKmPerDay"`
	ExtendBeforeHours int `json:"extendBeforeHours"`
	ExtendAfterHours  int `json:"extendAfterHours"`
	MaxLifeDays       int `json:"maxLifeDays"`
}

// Snapshot copies the clock figures.
func (p Params) Snapshot() Snapshot {
	return Snapshot{p.KmPerDay, p.ODCKmPerDay, p.ExtendBeforeHours, p.ExtendAfterHours, p.MaxLifeDays}
}

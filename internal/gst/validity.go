package gst

import (
	"fmt"
	"strings"
	"time"
)

// MaxKm is a sanity bound, not a rule: Rule 138(10) counts distance within
// India, and no route inside India is this long. A larger figure is a typo.
const MaxKm = 5000

// ValidityDays is the number of days Rule 138(10) gives for a distance: one
// day for the first perDay km and one more for every further perDay km or
// part of it, which is the distance divided by perDay rounded up, at least one.
func ValidityDays(km int, odc bool, s Snapshot) int {
	per := s.KmPerDay
	if odc {
		per = s.ODCKmPerDay
	}
	if per < 1 {
		per = 1
	}
	if km < 1 {
		return 1
	}
	return (km + per - 1) / per
}

// ValidUntil is the last instant of validity for a bill whose clock started
// at start and runs days days. Explanation 1 to Rule 138(10) counts each day
// as "the period expiring at midnight of the day immediately following the
// date of generation", so a one-day bill made at 10:00 on the 5th runs to the
// end of the 6th, not to 10:00 on the 6th.
func ValidUntil(start time.Time, days int) time.Time {
	y, m, d := start.In(IST).Date()
	return time.Date(y, m, d+days, 23, 59, 59, 0, IST)
}

// LifeCap is the last instant a bill generated at gen may be kept alive by
// extensions, or the zero time when there is no cap.
func LifeCap(gen time.Time, s Snapshot) time.Time {
	if s.MaxLifeDays == 0 {
		return time.Time{}
	}
	return ValidUntil(gen, s.MaxLifeDays)
}

// layouts are the date-time shapes accepted from the interface: the browser's
// datetime-local value, and the same with seconds.
var layouts = []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05"}

// ParseIST reads a date and time typed in India, whatever the computer's own
// time zone is.
func ParseIST(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, IST); err == nil {
			if t.Year() < 2018 || t.Year() > 2099 { // e-way bills began in 2018
				return time.Time{}, fmt.Errorf("%q: the year %d cannot be on an e-way bill", raw, t.Year())
			}
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a date and time (expected YYYY-MM-DD HH:MM, India time)", raw)
}

// ParseDay reads a YYYY-MM-DD date as midnight IST.
func ParseDay(raw string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), IST)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (expected YYYY-MM-DD)", raw)
	}
	return t, nil
}

// FormatIST is how times are shown: 29 Dec 2026, 14:05 IST.
func FormatIST(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(IST).Format("02 Jan 2006, 15:04") + " IST"
}

// DaysBetween counts calendar days in IST from a's date to b's date.
func DaysBetween(a, b time.Time) int {
	ay, am, ad := a.In(IST).Date()
	by, bm, bd := b.In(IST).Date()
	da := time.Date(ay, am, ad, 12, 0, 0, 0, time.UTC)
	db := time.Date(by, bm, bd, 12, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

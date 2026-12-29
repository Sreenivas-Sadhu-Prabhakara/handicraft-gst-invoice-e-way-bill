// Package ewb holds every rule the tool applies: the consignment-value test of
// CGST Rule 138(1), the validity clock of Rule 138(10), the extension window,
// the request body for the NIC e-way bill system, and the append-only bill
// book the validity board is replayed from. It is pure: no files, no network,
// and "now" is always passed in.
package gst

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Paise is an amount of money in paise. Rupee amounts are never held as
// binary floats anywhere in this tool.
type Paise int64

// String formats paise as rupees with Indian digit grouping: 1,23,456.78.
func (p Paise) String() string {
	neg := p < 0
	if neg {
		p = -p
	}
	r, ps := int64(p)/100, int64(p)%100
	digits := strconv.FormatInt(r, 10)
	var out string
	if len(digits) <= 3 {
		out = digits
	} else {
		out = digits[len(digits)-3:]
		rest := digits[:len(digits)-3]
		for len(rest) > 2 {
			out = rest[len(rest)-2:] + "," + out
			rest = rest[:len(rest)-2]
		}
		out = rest + "," + out
	}
	if neg {
		out = "-" + out
	}
	return fmt.Sprintf("%s.%02d", out, ps)
}

// Plain is the amount as a plain decimal with two places and no grouping,
// the way the NIC request body carries it.
func (p Paise) Plain() string {
	sign := ""
	if p < 0 {
		sign, p = "-", -p
	}
	return fmt.Sprintf("%s%d.%02d", sign, int64(p)/100, int64(p)%100)
}

var (
	indianGrouping = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	intlGrouping   = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
	plainDigits    = regexp.MustCompile(`^[0-9]+$`)
)

// ParseRupees reads a rupee amount as typed: "50000", "50,000.50",
// "1,00,000" or "100,000". A comma is accepted only as a well-formed
// thousands separator, Indian or international. "1,5" or "1,00,00" is
// refused rather than read as 15 or 10,000, because a misread amount on an
// e-way bill decides whether one is needed at all.
func ParseRupees(raw string) (Paise, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "Rs."), "Rs")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no amount typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative; an amount here cannot be", raw)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if hasPoint && (frac == "" || !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%q: after the decimal point there must be digits only", raw)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has %d digits after the point; paise have two", raw, len(frac))
	}
	if strings.Contains(whole, ",") {
		if !indianGrouping.MatchString(whole) && !intlGrouping.MatchString(whole) {
			return 0, fmt.Errorf("%q: a comma here is not a thousands separator (write 1,00,000 or 100,000, and a point for paise)", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if whole == "" {
		whole = "0"
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	// 11 digits of rupees keeps paise × rate (Tax) inside int64.
	if len(whole) > 11 {
		return 0, fmt.Errorf("%q is too large to be a consignment amount", raw)
	}
	r, _ := strconv.ParseInt(whole, 10, 64)
	for len(frac) < 2 {
		frac += "0"
	}
	ps, _ := strconv.ParseInt(frac, 10, 64)
	return Paise(r*100 + ps), nil
}

// Rate is a tax rate in thousandths of a per cent: 18% is 18000, 0.25% is
// 250. Half of any rate with up to two decimals is still exact, which is how
// an intra-State rate splits into CGST and SGST.
type Rate int64

var rateRE = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)

// ParseRate reads a percentage with up to two decimals: "18", "0.25". A comma is
// refused: "0,25" is not guessed at.
func ParseRate(raw string) (Rate, error) {
	s := strings.TrimSuffix(strings.TrimSpace(raw), "%")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if !rateRE.MatchString(s) {
		return 0, fmt.Errorf("rate %q: type a per cent such as 18 or 0.25 (a point, not a comma)", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 3 {
		frac += "0"
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	r := Rate(w*1000 + f)
	if r > 100000 {
		return 0, fmt.Errorf("rate %q is above 100%%", raw)
	}
	return r, nil
}

// String is the rate as a short per cent figure: 18, 2.5, 0.125.
func (r Rate) String() string {
	w, f := int64(r)/1000, int64(r)%1000
	if f == 0 {
		return strconv.FormatInt(w, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", w, f), "0")
}

// Tax is amount × rate, rounded to the nearest paisa with half a paisa
// rounded up. That rounding is stated in the interface: an invoice that
// rounds differently will differ by a paisa, and the invoice wins.
func Tax(amount Paise, r Rate) Paise {
	n := int64(amount) * int64(r) // paise × thousandths of a per cent
	const div = 100000
	return Paise((n + div/2) / div)
}

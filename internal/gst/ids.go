package gst

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// URP is how the e-way bill system writes an unregistered person in place of
// a GSTIN.
const URP = "URP"

const gstinChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// States maps GST State codes to names. 99 stands for a party outside India
// (export or import), 97 for Other Territory.
var States = map[int]string{
	1: "Jammu and Kashmir", 2: "Himachal Pradesh", 3: "Punjab", 4: "Chandigarh",
	5: "Uttarakhand", 6: "Haryana", 7: "Delhi", 8: "Rajasthan", 9: "Uttar Pradesh",
	10: "Bihar", 11: "Sikkim", 12: "Arunachal Pradesh", 13: "Nagaland", 14: "Manipur",
	15: "Mizoram", 16: "Tripura", 17: "Meghalaya", 18: "Assam", 19: "West Bengal",
	20: "Jharkhand", 21: "Odisha", 22: "Chhattisgarh", 23: "Madhya Pradesh",
	24: "Gujarat", 26: "Dadra and Nagar Haveli and Daman and Diu", 27: "Maharashtra",
	29: "Karnataka", 30: "Goa", 31: "Lakshadweep", 32: "Kerala", 33: "Tamil Nadu",
	34: "Puducherry", 35: "Andaman and Nicobar Islands", 36: "Telangana",
	37: "Andhra Pradesh", 38: "Ladakh", 97: "Other Territory", 99: "Outside India",
}

// NormaliseID upper-cases a GSTIN or vehicle number and drops spaces, dashes
// and dots, so "ka 01 ab-1234" and "KA01AB1234" are one vehicle.
func NormaliseID(raw string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(raw)))
}

// GSTINChecksumOK reports whether the fifteenth character of a GSTIN is the
// mod-36 check character of the first fourteen.
func GSTINChecksumOK(g string) bool {
	if len(g) != 15 {
		return false
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(gstinChars, g[i])
		if v < 0 {
			return false
		}
		p := v * (1 + i%2)
		sum += p/36 + p%36
	}
	return g[14] == gstinChars[(36-sum%36)%36]
}

// CheckGSTIN validates a GSTIN and returns its State code. URP returns 0.
func CheckGSTIN(raw string) (string, int, error) {
	g := NormaliseID(raw)
	if g == "" {
		return "", 0, fmt.Errorf("no GSTIN typed: type the GSTIN, or URP for an unregistered person")
	}
	if g == URP {
		return g, 0, nil
	}
	if len(g) != 15 {
		return g, 0, fmt.Errorf("GSTIN %q has %d characters, not 15", raw, len(g))
	}
	if g[0] < '0' || g[0] > '9' || g[1] < '0' || g[1] > '9' {
		return g, 0, fmt.Errorf("GSTIN %q does not start with a two-digit State code", raw)
	}
	st := int(g[0]-'0')*10 + int(g[1]-'0')
	if _, ok := States[st]; !ok || st == 99 {
		return g, 0, fmt.Errorf("GSTIN %q starts with %02d, which is not a State code", raw, st)
	}
	if !GSTINChecksumOK(g) {
		return g, 0, fmt.Errorf("GSTIN %q fails its check character: one character is mistyped", raw)
	}
	return g, st, nil
}

var (
	pinRE    = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	hsnRE    = regexp.MustCompile(`^[0-9]{4}([0-9]{2}){0,2}$`)
	docNoRE  = regexp.MustCompile(`^[A-Za-z0-9/-]{1,16}$`)
	digitsRE = regexp.MustCompile(`^[0-9]+$`)
	qtyRE    = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,3})?$`)
)

// ValidPIN reports whether a PIN code has the six-digit Indian shape.
func ValidPIN(pin string) bool { return pinRE.MatchString(strings.TrimSpace(pin)) }

// EWBNoLengths are the digit counts an e-way bill number may have: 12 up to
// 31 December 2026 and 14 from 1 January 2027 (GSTN advisory reported by
// https://taxgst.in/e-way-bill-number-change-january-2027/ , one agent only).
// Both are accepted on any date, because a 12-digit bill can still be on the
// road, and be extended, after the change.
var EWBNoLengths = []int{12, 14}

// NormaliseEWBNo strips the spaces the portal prints in a bill number and
// checks what is left. The number stays text: it is never turned into an
// integer, so a leading zero or a longer future format is not damaged.
func NormaliseEWBNo(raw string) (string, error) {
	s := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(raw))
	if s == "" {
		return "", fmt.Errorf("no e-way bill number typed: copy it from the portal after generating the bill")
	}
	if !digitsRE.MatchString(s) {
		return "", fmt.Errorf("e-way bill number %q has characters other than digits", raw)
	}
	if !slices.Contains(EWBNoLengths, len(s)) {
		return "", fmt.Errorf("e-way bill number %q has %d digits; the portal issues 12 (to 31 Dec 2026) or 14 (from 1 Jan 2027). Check it against the portal", raw, len(s))
	}
	return s, nil
}

// MatchKey is how two typings of one code are compared: digits and letters
// only, upper case. "3004 90" and "300490" are one HSN.
func MatchKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Package gst holds every rule the tool applies: the handicraft rate and
// exemption table chosen by HSN and date of supply, the invoice arithmetic and
// document type, the e-invoice (IRN) test, the e-way bill test and validity
// clock of CGST Rule 138, the job-work return clock of CGST section 143, and
// the append-only document register. It is pure: no files, no network, and
// "now" is always passed in.
package gst

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Milli is a quantity in thousandths of a unit: 2.5 metres is 2500.
type Milli int64

var qtyTyped = regexp.MustCompile(`^[0-9]{1,7}(\.[0-9]{1,3})?$`)

// ParseQty reads a quantity with up to three decimals and no commas. A comma
// is refused rather than guessed: "1,5" could be one and a half or fifteen.
func ParseQty(raw string) (Milli, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no quantity typed")
	}
	if strings.Contains(s, ",") {
		return 0, fmt.Errorf("quantity %q: no commas in a quantity (write 1.5, or 1500)", raw)
	}
	if !qtyTyped.MatchString(s) {
		return 0, fmt.Errorf("quantity %q must be a number with at most 7 digits and 3 decimals", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 3 {
		frac += "0"
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	q := Milli(w*1000 + f)
	if q == 0 {
		return 0, fmt.Errorf("quantity %q is zero", raw)
	}
	return q, nil
}

// String is the quantity as typed back: 2.5, 12, 0.125.
func (q Milli) String() string {
	w, f := int64(q)/1000, int64(q)%1000
	if f == 0 {
		return strconv.FormatInt(w, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", w, f), "0")
}

// MaxTaxable is the largest taxable value one line or one document may carry:
// 11 digits of rupees, so that paise × rate in Tax stays inside int64.
const MaxTaxable = Paise(99_999_999_999_99)

// LineValue is quantity × unit price, rounded to the nearest paisa with half
// a paisa rounded up. The product is worked in big integers, so no input
// size can overflow it; a result above MaxTaxable is refused.
func LineValue(q Milli, price Paise) (Paise, error) {
	n := new(big.Int).Mul(big.NewInt(int64(q)), big.NewInt(int64(price)))
	n.Add(n, big.NewInt(500))
	n.Quo(n, big.NewInt(1000))
	if !n.IsInt64() || Paise(n.Int64()) > MaxTaxable {
		return 0, fmt.Errorf("quantity × price is more than Rs %s, too large for one line", MaxTaxable)
	}
	return Paise(n.Int64()), nil
}

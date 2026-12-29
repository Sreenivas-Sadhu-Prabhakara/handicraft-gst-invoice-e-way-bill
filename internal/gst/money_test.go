package gst

import "testing"

func TestParseRupeesGroupings(t *testing.T) {
	good := map[string]Paise{
		"50000": 5000000, "50,000": 5000000, "1,00,000": 10000000, "100,000": 10000000,
		"12,34,567.5": 123456750, "1,234,567.05": 123456705, "₹ 999.99": 99999, "Rs.10": 1000, ".5": 50, "0": 0,
	}
	for in, want := range good {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	// Trap 25: a comma that is not a thousands separator is refused, never stripped.
	for _, in := range []string{"1,5", "1,00,00", "80,50", "50,000,00", "5,0000", "1000,000", "12.345", "-5", "", "abc", "1.", "1,000.5.0"} {
		if got, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) = %v; want an error", in, got)
		}
	}
}

func TestPaiseString(t *testing.T) {
	for p, want := range map[Paise]string{0: "0.00", 5: "0.05", 99999: "999.99", 5000000: "50,000.00", 10000001: "1,00,000.01", 1234567890: "1,23,45,678.90"} {
		if got := p.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", p, got, want)
		}
	}
	if got := Paise(5000001).Plain(); got != "50000.01" {
		t.Errorf("Plain = %q", got)
	}
}

func TestRateAndTaxRounding(t *testing.T) {
	r, err := ParseRate("18")
	if err != nil || r != 18000 {
		t.Fatalf("ParseRate(18) = %v %v", r, err)
	}
	if r, _ := ParseRate("0.25"); r != 250 || r.String() != "0.25" || (r/2).String() != "0.125" {
		t.Errorf("0.25%% = %d (%s), half %s", r, r, r/2)
	}
	for _, bad := range []string{"0,25", "18.125", "101", "x"} {
		if _, err := ParseRate(bad); err == nil {
			t.Errorf("ParseRate(%q) should fail", bad)
		}
	}
	// 5% of Rs 47,619.05 = 2,380.9525 -> 2,380.95; of 0.10 = 0.005 -> 0.01 (half up).
	if got := Tax(4761905, 5000); got != 238095 {
		t.Errorf("tax = %d", got)
	}
	if got := Tax(10, 5000); got != 1 {
		t.Errorf("half a paisa rounds up, got %d", got)
	}
	if got := Tax(9, 5000); got != 0 {
		t.Errorf("0.45 paisa rounds down, got %d", got)
	}
}

// Review MSME-467: a pasted 13-digit amount overflowed paise × rate and
// showed a negative tax. Amounts are capped where the product still fits.
func TestLargestAmountDoesNotOverflowTax(t *testing.T) {
	p, err := ParseRupees("99,99,99,99,999.99")
	if err != nil {
		t.Fatal(err)
	}
	if got := Tax(p, 100000); got != p {
		t.Fatalf("100%% of %s = %s", p, got)
	}
	for _, in := range []string{"999999999999", "9999999999999"} {
		if _, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) accepted an amount whose tax overflows", in)
		}
	}
}

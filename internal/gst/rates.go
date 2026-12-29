package gst

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Row is one line of the rate table: a GST rate, or an exemption, for goods
// under some HSN codes, from a date, under a notification. The table is
// reference data the operator owns: every seeded row names where it was read
// and stays "unconfirmed" until the operator has checked it against the
// notification, and an invoice that uses an unconfirmed row cannot be issued.
type Row struct {
	ID           string   `json:"id"`
	HSN          []string `json:"hsn"` // digit prefixes, 2 to 8 digits
	Goods        string   `json:"goods"`
	Rate         Rate     `json:"rate"`
	Exempt       bool     `json:"exempt"`
	Condition    string   `json:"condition"`
	Notification string   `json:"notification"`
	Serial       string   `json:"serial"`
	From         string   `json:"from"`              // YYYY-MM-DD, first date of supply it applies to
	To           string   `json:"to,omitempty"`      // last date, empty while in force
	Source       string   `json:"source"`            // where the row was read
	SourceNote   string   `json:"sourceNote"`        // what is uncertain about it
	Own          bool     `json:"own"`               // typed by the operator
	EndedAt      string   `json:"endedAt,omitempty"` // when an own row was ended
}

// RateFrom is the date the rate rationalisation and both seeded notifications
// took effect (law check of 22 December 2026).
const RateFrom = "2025-09-22"

const (
	srcHandicraft = "https://taxguru.in/goods-and-service-tax/govt-notifies-igst-rates-handicrafts-artware-jewellery-wef-22nd-sep-2025.html"
	srcExempt     = "https://taxguru.in/goods-and-service-tax/gst-exemption-list-updated-key-goods-tax-free-wef-22nd-sep-2.html"
	noteHandi     = "Read on 29 Dec 2026 from a TaxGuru reproduction of Notification 13/2025-Integrated Tax (Rate) of 17 Sep 2025 (CGST counterpart 13/2025-Central Tax (Rate)), which replaced the handicraft table of 21/2018 and 22/2018. Not checked against the Gazette text."
	noteExempt    = "Read on 29 Dec 2026 from a TaxGuru list of Notification 10/2025-Central Tax (Rate) of 17 Sep 2025, which superseded 2/2017. Not checked against the Gazette text."
)

func handi(n int, rate Rate, goods string, hsn ...string) Row {
	return Row{ID: fmt.Sprintf("h13-%02d", n), HSN: hsn, Goods: goods, Rate: rate,
		Condition:    "Listed handicraft goods only. A machine-made article under the same HSN is not covered by this row: its rate is in the general schedule (Notification 9/2025), which this tool does not carry.",
		Notification: "13/2025-Central Tax (Rate) and 13/2025-Integrated Tax (Rate)", Serial: fmt.Sprint(n),
		From: RateFrom, Source: srcHandicraft, SourceNote: noteHandi}
}

func exempt(serial, goods, condition string, hsn ...string) Row {
	if condition == "" {
		condition = "As described, nothing more stated in the source."
	}
	return Row{ID: "x10-" + serial, HSN: hsn, Goods: goods, Exempt: true, Condition: condition,
		Notification: "10/2025-Central Tax (Rate) and its Integrated Tax counterpart", Serial: serial,
		From: RateFrom, Source: srcExempt, SourceNote: noteExempt}
}

// SeedRows is the table the tool ships with: the 39 rows of the handicraft
// notification and the handicraft-related entries of the exemption
// notification, in the words of the source as read (paraphrased there, not the Gazette wording). Nothing here is from memory; a row that could not be read
// cleanly says so in SourceNote.
func SeedRows() []Row {
	const five, three = Rate(5000), Rate(3000)
	rows := []Row{
		handi(1, five, "Handcrafted candles", "3406"),
		handi(2, five, "Handbags including pouches and purses; jewellery boxes", "420222", "420229", "42023110", "42023190", "420232", "420239"),
		handi(3, five, "Carved wooden products and decorative wooden articles", "4416", "44219990"),
		handi(4, five, "Wooden frames", "4414"),
		handi(5, five, "Wooden statuettes and ornaments, marquetry, inlay, lacquerware", "4420"),
		handi(6, five, "Cork art ware", "45039090", "450490"),
		handi(7, five, "Mats, screens, basketry and wickerwork of plant and other plaiting materials", "4601", "4602"),
		handi(8, five, "Handmade paper and paperboard", "4802"),
		handi(9, five, "Papier-mâché articles", "4823"),
		handi(10, five, "Coir articles", "5607", "5609"),
		handi(11, five, "Toran and other doorway decorations of cotton or woollen yarn", "56090020", "56090090"),
		handi(12, five, "Handmade carpets and other handmade textile floor coverings", "57"),
		handi(13, five, "Handmade lace", "58043000"),
		handi(14, five, "Hand-woven tapestries", "5805"),
		handi(15, five, "Handmade braids and ornamental trimmings", "580810"),
		handi(16, five, "Hand-embroidered articles", "5810"),
		handi(17, five, "Handmade or hand-embroidered shawls", "6117", "6214"),
		handi(18, five, "Carved stone products", "6802"),
		handi(19, five, "Stone art ware and stone inlay work", "68159990"),
		handi(20, five, "Clay and terracotta tableware, kitchenware and other clay articles", "69120010", "69120020"),
		handi(21, five, "Ornamental ceramic statuettes and articles", "69139000"),
		handi(22, five, "Ornamental framed mirrors", "70099200"),
		handi(23, five, "Bangles, beads and small wares of glass", "701810"),
		handi(24, five, "Glass statues (other than those of crystal)", "70189010"),
		handi(25, five, "Glass art ware", "70200090"),
		handi(26, three, "Silver filigree work", "71131110"),
		handi(27, three, "Handmade imitation jewellery (including seed, bead and cardamom-garland jewellery)", "7117"),
		handi(28, five, "Iron art ware", "73269099"),
		handi(29, five, "Brass, copper or copper-alloy art ware, nickel or silver electroplated", "741980"),
		handi(30, five, "Aluminium art ware", "76169990"),
		handi(31, five, "Base-metal bells, statuettes, frames, mirrors (including Bidriware, dhokra and similar work)", "8306"),
		handi(32, five, "Handcrafted lamps", "940510"),
		handi(33, five, "Furniture of bamboo, rattan and cane", "940150", "940380"),
		handi(34, five, "Dolls and toys of wood, metal or textile", "9503"),
		handi(35, five, "Ganjifa playing cards", "9504"),
		handi(36, five, "Worked ivory, bone, tortoise shell, horn, coral, mother-of-pearl, seashell and similar animal carving material", "9601"),
		handi(37, five, "Worked vegetable or mineral carving material; wax, lac and similar articles", "9602"),
		handi(38, five, "Hand paintings, drawings and pastels", "9701"),
		handi(39, five, "Original sculptures and statuary", "9703"),
		exempt("144", "Gandhi topi; khadi yarn", "", "52"),
		exempt("145", "Khadi fabric", "Only when sold through KVIC or KVIC-certified institutions or outlets.", "50", "51", "52", "53", "54", "55"),
		exempt("151", "Earthen pots and clay lamps", "", "69120040"),
		exempt("152", "Idols made of clay", "", "69"),
		exempt("124", "Deities made of stone, marble or wood", "", "44", "68"),
		exempt("125", "Goods made of sal leaves, siali leaves, sisal leaves, sabai grass, including sabai grass rope", "", "46"),
		exempt("126", "Plates and cups made of all kinds of leaves, flowers or bark", "", "46"),
	}
	rows[11].SourceNote = noteHandi + " The HSN of this row was not legible in the source; chapter 57 is taken from the law check of 22 Dec 2026. Check it."
	return rows
}

var (
	prefixRE = regexp.MustCompile(`^[0-9]{2}([0-9]{2}){0,3}$`)
	dayRE    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// CheckRow refuses an own row the lookup could not use or nobody could trace.
func CheckRow(r Row) error {
	if len(r.HSN) == 0 {
		return fmt.Errorf("give at least one HSN code (2, 4, 6 or 8 digits)")
	}
	for _, h := range r.HSN {
		if !prefixRE.MatchString(h) {
			return fmt.Errorf("HSN %q: type 2, 4, 6 or 8 digits", h)
		}
	}
	if strings.TrimSpace(r.Goods) == "" {
		return fmt.Errorf("describe the goods the row covers")
	}
	if _, err := ParseDay(r.From); err != nil || !dayRE.MatchString(r.From) {
		return fmt.Errorf("the date the rate applies from: %q is not YYYY-MM-DD", r.From)
	}
	if r.To != "" {
		if _, err := ParseDay(r.To); err != nil || r.To < r.From {
			return fmt.Errorf("the last date %q must be YYYY-MM-DD and not before %s", r.To, r.From)
		}
	}
	if r.Exempt && r.Rate != 0 {
		return fmt.Errorf("an exempt row carries no rate")
	}
	if r.Rate > 40000 && !r.Exempt {
		return fmt.Errorf("rate %s%% is above the highest GST slab (40%%) since 22 Sep 2025: check it", r.Rate)
	}
	if len([]rune(strings.TrimSpace(r.Notification))) < 4 || len([]rune(strings.TrimSpace(r.Source))) < 4 {
		return fmt.Errorf("say which notification the row comes from and where you read it")
	}
	return nil
}

// OldSlab reports whether a rate is one of the slabs abolished for most goods
// on 22 September 2025, on or after that date. Such a rate is not refused (a
// few listed goods kept it, law check of 22 Dec 2026) but always questioned.
func OldSlab(rate Rate, day string) bool {
	return day >= RateFrom && (rate == 12000 || rate == 28000)
}

// Candidate is a row whose HSN fits a line's HSN on the line's date.
type Candidate struct {
	Row Row `json:"row"`
	// Broader is true when the line's HSN is shorter than the row's code, so
	// the line may or may not be goods the row covers.
	Broader   bool `json:"broader"`
	Confirmed bool `json:"confirmed"`
	matchLen  int
}

// Lookup returns every row that fits hsn on the date of supply, the most
// specific first. It never picks one: one HSN can be a 5% handicraft in one
// row and exempt in another (6912 earthen pots, chapter 69 clay idols, 44
// wooden deities), and only the operator can say which the goods are.
// dated lists rows that fit the HSN but not the date.
func Lookup(hsn, day string, rows []Row, confirmed map[string]Confirmation) (fit []Candidate, dated []Row) {
	h := MatchKey(hsn)
	if h == "" {
		return nil, nil
	}
	for _, r := range rows {
		best, broader := 0, false
		for _, p := range r.HSN {
			switch {
			case strings.HasPrefix(h, p) && len(p) > best:
				best, broader = len(p), false
			case strings.HasPrefix(p, h) && len(h) >= 4 && best == 0:
				best, broader = len(h), true
			}
		}
		if best == 0 {
			continue
		}
		if day < r.From || (r.To != "" && day > r.To) {
			dated = append(dated, r)
			continue
		}
		_, ok := confirmed[r.ID]
		fit = append(fit, Candidate{Row: r, Broader: broader, Confirmed: ok || r.Own, matchLen: best})
	}
	sort.SliceStable(fit, func(i, j int) bool { return fit[i].matchLen > fit[j].matchLen })
	return fit, dated
}

// Confirmation records that the operator checked a seeded row (or the
// parameter set) against the notification. It is the operator's word, kept
// with the date they gave it.
type Confirmation struct {
	On   string `json:"on"`
	Note string `json:"note"`
}

# Handicraft GST Invoice & E-Way Bill

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free and open-source tools for micro and small businesses in India and the Philippines.

## What it does

It issues GST tax invoices, bills of supply, invoices-cum-bills of supply and delivery challans for craft goods. It also tells you whether each one needs an e-invoice (IRN) and whether the consignment needs an e-way bill.

- **Rate by HSN and date of supply, never picked for you.** For an HSN it lists every row of its rate table that fits on the date of supply, with the row's condition and source. One HSN can be 5% in one row and exempt in another: 6913 statuettes and chapter 69 clay idols, 4420 wooden ornaments and chapter 44 wooden deities, 6912 tableware and 6912 00 40 earthen pots. You choose the row. An HSN outside the table, or a supply before the table's start date, is reported as such, never as exempt.
- **The document type follows from the lines** (Rules 46, 46A, 49). On a domestic supply a nil line is called *exempt*, never *zero-rated*. Zero-rating is only for exports and SEZ supplies; the LUT kind needs the LUT reference and prints the endorsement.
- **CGST + SGST or IGST** by place of supply. An SEZ supply is always IGST. Tax is worked per line in integer paise.
- **IRN test** from your highest turnover in any year from 2017-18. An invoice that needs an IRN shows as *not valid* until you record it. Without a turnover, the tool says it cannot tell and will not issue.
- **E-way bill test** (Rule 138) on every document, and the **validity clock** (Rule 138(10)) for a bill you record from the portal.
- **Delivery challans** for exhibitions, job work and own use, with the **section 143 job-work return limit** next to your own due-back date.
- An **append-only register**: no edit, no delete. Cancellation is a new entry. Numbers are unique per GSTIN and financial year, cancelled ones included. Each line keeps a copy of the rate row it was issued under.
- Prints the invoice or challan, and an e-way bill working sheet to copy into the portal.

## Who it's for

GST-registered craft wholesalers, exporters and exhibition sellers in India. A maker below the registration threshold should see the [India Artisan Formalization Navigator](https://sreenivas-sadhu-prabhakara.github.io/india-artisan-formalization-navigator/).

## The named rules it implements

Every statutory figure is a parameter in `internal/gst/params.go`. Each is shown in the Settings tab with its source and editable there. Every seeded rate row is in `internal/gst/rates.go`. Nothing issues until the operator has confirmed the figures, and every seeded row a document uses.

| Rule | What the tool does with it | Source | Read on |
|---|---|---|---|
| Notification 13/2025-CT(Rate) and 13/2025-IT(Rate), from 22 Sep 2025 | 39-row handicraft table: 5%, and 3% for silver filigree (7113 11 10) and handmade imitation jewellery (7117) | https://taxguru.in/goods-and-service-tax/govt-notifies-igst-rates-handicrafts-artware-jewellery-wef-22nd-sep-2025.html | 29 Dec 2026 |
| Notification 10/2025-CT(Rate), from 22 Sep 2025 (replaced 2/2017) | Exempt rows S.No. 124, 125, 126, 144, 145 (khadi via KVIC outlets only), 151, 152 | https://taxguru.in/goods-and-service-tax/gst-exemption-list-updated-key-goods-tax-free-wef-22nd-sep-2.html | 29 Dec 2026 |
| Rate rationalisation, 22 Sep 2025 | 12% and 28% never offered; typed, they are questioned | law check of 22 Dec 2026 (https://www.simpletaxindia.net/2026/12/next-gen-gst-20-december-2026-process.html) | 22 Dec 2026 |
| CGST Rules 46, 46A, 49, 55 | Document type; numbers of up to 16 characters, unique per financial year | rule text, as this tool reads it | — |
| CGST Rule 46(e), unregistered buyer from Rs 50,000 of taxable supply | Name and address required; exempt and nil lines are not counted. **Unverified: check current rules** (not from a source opened for this tool) | — | — |
| IGST Act section 16 / 7(5)(b) | Zero-rated only for export and SEZ; SEZ always inter-State | Act text, as this tool reads it | — |
| Notification 78/2020-CT, from 1 Apr 2021 | 4 HSN digits on B2B invoices up to Rs 5 crore last year, 6 above | https://www.gstcouncil.gov.in/sites/default/files/2024-05/notfctn-78-central-tax-english-2020.pdf (PIB release and summaries; the Gazette text was not opened) | 29 Dec 2026 |
| Notification 13/2020-CT as amended by 10/2023-CT | IRN needed when turnover in any year from 2017-18 exceeded Rs 5 crore | https://www.dhruvaadvisors.com/wp-content/uploads/2026/11/57th-GST-Council-Meeting.pdf | 22 Dec 2026 |
| GSTN advisory, from 1 Apr 2025 | Warns when an invoice is older than 30 days at turnover of Rs 10 crore or more | https://www.mahagst.gov.in/public/uploads/gstnadvisory/1760531580_293%20Advisory%20Time%20Limit%20for%20Reporting%20e%20Invoice%20on%20the%20IRP%20Portal%20%20Lowering%20of%20Threshold%20to%20AATO%2010%20Crores%20and%20Above.pdf | 22 Dec 2026 |
| CGST Rule 138(1) and proviso | Above Rs 50,000 including tax; inter-State job work at any value; exempt goods left out of the value | https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter16/rule138_v1.00.html | 22 Dec 2026 |
| CGST Rule 138(10) | 1 day per 200 km or part (20 km for over-dimensional or ship), each day ending at midnight; window 8 h before to 8 h after expiry | same; window: https://calcguru.in/eway-bill-validity-extension-detention-section-129/ | 22 Dec 2026 |
| CGST Rule 138(14)(e) | All lines exempt under 10/2025 means no bill. This reads 10/2025 as the list the rule points to; the rule text still names 2/2017 | same | 22 Dec 2026 |
| E-way bill portal limits | Base document at most 180 days old; 360-day life | https://busy.in/business-updates/e-way-bill-changes-2026-gstn-puts-august-updates-on-hold/ | 22 Dec 2026 |
| E-way bill numbers | 12 digits, or 14 from 1 Jan 2027; kept as text | https://taxgst.in/e-way-bill-number-change-january-2027/ (one agent only) | 22 Dec 2026 |
| CGST Act section 143 | Inputs back within 1 year, capital goods 3 years, tools no limit; otherwise treated as supplied on the day sent | https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/acts/2017_CGST_act/active/chapter21/section143_v1.00.html | 22 Dec 2026 |
| CGST Act section 27 | Reminder that selling at an exhibition in another State needs casual registration there | Act text, as this tool reads it | — |
| Ship-to GSTIN, voluntary closure (GSTN, 2026) | Not built: reported on hold | https://busy.in/business-updates/e-way-bill-changes-2026-gstn-puts-august-updates-on-hold/ | 22 Dec 2026 |

## Install and run

Needs Go 1.25 or later. Standard library only.

```sh
go build -o handicraft-gst-invoice-e-way-bill .
./handicraft-gst-invoice-e-way-bill              # http://127.0.0.1:8080
./handicraft-gst-invoice-e-way-bill -addr 127.0.0.1:8378 -data ~/craft-register.json
go test ./...
```

First, under **Settings**, enter your name, address, GSTIN and both turnovers. Check the statutory figures and confirm them. Then, under **HSN & rates**, check each row you will use against the notification and mark it checked.

The data file holds your GSTIN, your buyers' names, addresses and GSTINs, and every document. It is written with permissions 0600, so it can be read by whoever can log in as you on that computer, or by anyone holding a copy. Nothing is logged except the address and the file path at start-up. A damaged, empty or cut-off data file is refused at start-up, never opened as an empty register.

## Scope and accuracy (what it does NOT do)

- It does **not** generate an IRN or an e-way bill, and it makes no network connection. You generate both on the portals and record them here.
- The printed invoice and challan, and the e-way bill working sheet, are **this tool's own layout** (in `web/assets/app.js`, `printDoc` and `printSheet`), not a prescribed format or the portal's upload layout. Check them against the current rules.
- It carries **no general rate schedule** (Notification 9/2025). Goods outside the handicraft and exemption rows need a rate you type, with its source. The handicraft rows cover listed handicraft goods only; a machine-made article under the same HSN is not covered.
- The seeded rows were read from TaxGuru reproductions, which paraphrase the descriptions, not from the Gazette. That is why every row starts "not yet checked". Handicraft row 12 (handmade carpets) had no legible HSN in the source; chapter 57 is taken from the law check. Whether any handloom fabric other than khadi is exempt was not checked.
- No State's own e-way bill limit is built in; enter yours, with its source.
- It does not track e-way bill extensions, Part B updates or reminders; see the [e-way bill validity & extension tracker](https://sreenivas-sadhu-prabhakara.github.io/e-way-bill-generator-validity-extension/). It does not prepare Form ITC-04, credit or debit notes, composition bills of supply, reverse-charge invoices, freight or discount lines, or a rounded-off total.
- The register is append-only, but it is not tamper-evident. Anyone who can edit the JSON file can change it.
- Using it does not make anyone compliant. It checks what is typed against the rules named above.

## Licence

MIT. See `LICENSE`.

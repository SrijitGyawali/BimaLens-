# Nepal Insurance Authority source audit

The source feasibility gate passed on 27 November 2026 for monthly company-level conventional life insurance. BimaLens imports nine consecutive fiscal months from Magh 2082 through Ashwin 2083. This includes six months in FY 2082/83 and the first three months of FY 2083/84. Ashwin 2083 was the newest conventional life entry visible in the regulator’s listing during retrieval. The listing dates that report 5 November 2026 and describes its reporting cutoff as mid-October 2026. The workbook confirms FY 2083/84 and the Ashwin/Ashoj monthly period. BimaLens keeps fiscal months in BS order and leaves precise Gregorian boundaries unspecified. [NIA industry data](https://www.nia.gov.np/insurance-industry-data)

## Retrieval

The NIA robots file returned HTTP 200 with an empty Disallow directive for all user agents. A regular HTTPS GET of the listing returned HTTP 200 and 428,206 bytes. All nine Excel links came from that listing. Each workbook returned HTTP 200 with the XLSX MIME type and ZIP signature 504b0304. The acquisition recorded the original filename, URL, SHA-256, byte size and actual UTC retrieval time. The clean-cache CLI run independently downloaded all nine with the same hashes and normalized 630 facts. An early run needed a Windows certificate-store download fallback because Python’s TLS validation failed. A clean re-run on 27 November 2026 succeeded with Python’s standard TLS and reproduced all nine hashes, so the fallback was removed. [NIA robots.txt](https://www.nia.gov.np/robots.txt)

The [source manifest](source-manifest.json) contains the pinned workbook versions, sheet names, worksheet bounds and exact source headings. NIA’s copyright page reserves intellectual property rights and discusses written permission for commercial reuse. The repository keeps the manifest and ingest code while the original workbooks, normalized records and database remain local and ignored. [NIA terms and conditions](https://www.nia.gov.np/footer/terms-conditions), [NIA copyright policy](https://www.nia.gov.np/footer/copyright-policy)

## Workbook inventory

| Period ID | Report period | Worksheet | Published on listing | Visible first-table layout |
| --- | --- | --- | --- | --- |
| 2082-07 | Magh 2082 | Life Magh | 2026-02-24 | Monthly C:G, active stock H, FYTD I:K |
| 2082-08 | Falgun 2082 | life  Falgun | 2026-03-25 | Monthly C:G, active stock H, FYTD I:K |
| 2082-09 | Chaitra 2082 | life  Chaitra | 2026-04-23 | Monthly C:G, active stock H, FYTD I:K |
| 2082-10 | Baishak 2083 | Life Baishakh | 2026-05-26 | Monthly C:G, active stock H, FYTD I:K |
| 2082-11 | Jestha 2083 | Life Jestha | 2026-06-24 | Monthly C:G, active stock H, FYTD I:K |
| 2082-12 | Ashar 2083 | Life Ashar | 2026-08-03 | Monthly C:G, active stock H, FYTD I:K |
| 2083-01 | Shrawan 2083 | Shrawan month | 2026-09-09 | Monthly C:G |
| 2083-02 | Bhadra 2083 | Life Bhadra | 2026-10-09 | Monthly C:G, FYTD H:J |
| 2083-03 | Ashwin 2083 | Life Ashoj | 2026-11-05 | Monthly C:G, FYTD H:J |

Each workbook contains one worksheet and four relevant tables. The adapter reads cells from the first table. In all nine reports columns A and B identify the row and insurer. Rows 6–19 contain the same 14 conventional life insurers and row 20 is the official subtotal marked जम्मा (क). The separate micro-life insurer rows 22–24, their subtotal row 25, foreign employment term life pool row 26, and broader combined subtotal row 27 are outside the comparison scope. The micro-policy table around rows 33–52 includes overlapping business written by conventional insurers and dedicated micro-life insurers. The two province tables around rows 69–90 show policy counts by product and premium by product. The province policy-count heading describes active policies in FY 2082/83 and policies issued through month end in the FY 2083/84 workbooks. The model keeps that table outside the company comparison.

The scope describes the type of license of each insurer. The regulator’s conventional insurer subtotal includes micro policies they sold. The market share denominator is that subtotal. It excludes the dedicated micro-life insurers and the separately reported pool.

## Imported measures

| Column and source heading | Canonical measure | Basis |
| --- | --- | --- |
| C5 प्रथम बीमाशुल्क | First premium | Reported monthly flow, lakh NPR |
| D5 नवीकरण बीमाशुल्क | Renewal premium | Reported monthly flow, lakh NPR |
| E5 कुल बीमाशुल्क | Total premium | Reported monthly flow, lakh NPR |
| F5 जारी बीमालेखको संख्या | Policies issued | Reported monthly flow, count |
| H5 कुल सक्रिय रहेको बीमालेखको संख्या | Active policies | Month-end stock, count where the heading is present |

The source writes the money unit as रकम रु. लाखमा. Decimal conversion multiplies each monetary cell by 100,000, then rounds independently to the nearest integer NPR with ties away from zero. The staging file retains the cached Excel value and coordinate. Policy count columns are integral. G5 reports sum assured, a separate metric outside the MVP. The product-specific single-premium heading appears in the regional table and does not give a separate insurer-level single-premium figure. The workbooks do not give a coverage percentage or unique insured-person count for the comparison scope.

The adapter uses the monthly group heading in C4 and measures C:E directly. Most adjacent same-FY headline totals reconcile against the differences between FYTD values to within NPR 0.000020. The Ashar FYTD change against Jestha is about NPR 1.58 billion below Ashar’s separately reported monthly premium. Both headline columns are independently reported. The workbooks provide no explanation for the difference. The monthly series uses the published E cells throughout and leaves FYTD figures outside staging. Direct monthly observations remain comparable across the FY reset without subtraction. The reviewed warning is linked to the Ashar workbook hash in the manifest and carried into staging provenance.

## Reconciliation

- Nine workbooks yielded 540 monthly-flow facts and 90 month-end active-policy facts, including official subtotals. All 630 imported cells were populated and nonnegative. Active-policy figures are unavailable in the three FY 2083/84 workbooks.
- The 14 insurer cells reconcile to row 20 in all imported columns. The maximum pre-round premium residual was NPR 0.00000305, consistent with Excel numeric representation. The parser allows up to one paisa of source representation tolerance for monetary columns and requires exact count subtotals. The maximum difference after rounding each cell independently was NPR 2.
- As a reproducible spot check, the [Ashwin workbook](https://www.nia.gov.np/Admin/images/InsurerStatistics/Files/6aec02632eab1_1793852003.xlsx) locates Nepal Life at Life Ashoj E8, the segment premium subtotal at E20 and its policies issued at F20. E20 converts to NPR 16,980,601,515. The Bhadra and Ashwin workbooks use the same month and scope headings and the same insurer rows for share change comparisons.

## Reproduce this audit locally

From the repository root:

```powershell
python -m pip install -r ingestion/requirements.txt
python ingestion/fetch.py
python ingestion/normalize.py
python -m unittest discover -s ingestion/tests
```

For offline import, open the official links in the source manifest, save the unchanged files with their listed filenames under data/raw, and run:

```powershell
python ingestion/normalize.py --manifest docs/source-manifest.json --raw-dir data/raw --output data/staging/facts.json
```

For a different offline selection, copy the manifest and use a reports array with one entry per reviewed source. Supply source_url, report_title, filename, retrieved_at in UTC with a Z suffix, lowercase sha256, positive version and the optional reviewed period_id. The report title follows the regulator’s listing. For a new official revision assign a higher version for its period and retain the earlier source. The normalizer checks its bytes, worksheet headers and subtotal before writing a replacement staging file. Unknown layouts and unexplained subtotals require review.

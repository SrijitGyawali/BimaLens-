# BimaLens

Evidence-backed research for Nepal's life-insurance market. BimaLens turns official Nepal Insurance Authority spreadsheets into comparable monthly premiums, insurer market shares, change flags, and inspectable source evidence.

Built for analysts, insurance professionals, and researchers.

[Run locally](#run-locally) · [Architecture](#architecture) · [Data sources](#verified-data) · [Verification](#verification)

## The problem

Nepal’s insurance figures are published across monthly spreadsheets. Comparing insurers means collecting reports, reconciling units and reporting periods, and checking whether a number describes a monthly flow or a year-to-date total. A chart alone does not tell a researcher where its numbers came from.

## What BimaLens solves

BimaLens brings these reports into one research desk. Users can compare premiums and market share, investigate monthly movements, and open the original report evidence beside each figure. The goal is a repeatable path from an official workbook to a defensible comparison, with gaps and discrepancies visible.

## Architecture

```mermaid
flowchart LR
    A[Official NIA workbooks] --> B[Python acquisition and normalization]
    B --> C[Canonical JSON with provenance]
    C --> D[Go transactional importer]
    D --> E[(SQLite)]
    E --> F[Go analytics and HTTP API]
    F --> G[React research desk]
    F --> H[Optional bounded analyst]
```

Python handles workbook parsing; Go owns exact calculations and validated responses; SQLite preserves facts and source versions. React presents the comparisons and evidence. The optional analyst uses approved calculations from the API. The application works without an AI key.

## Implemented

- Public landing page with a product introduction, live report snapshot, methodology, and dataset coverage. Warm editorial styling inspired by YarshaByte, with self-hosted Montserrat/Poppins and no decorative animation.
- Overview with monthly premium, comparable MoM growth, reported policy counts, and a historical chart with an accessible data table.
- Insurer search and ranking by premium, market share, growth, and percentage-point share movement.
- Largest share gains/losses and configurable rule-based premium-change flags.
- Source explorer with the original workbook link, SHA-256, retrieval date, raw values, units, and cell coordinates.
- Reproducible Python ingestion and atomic, idempotent Go/SQLite import.
- Optional bounded, tool-calling analyst. Without credentials, the dashboard and deterministic brief work normally. The model can select only evidence-backed claims calculated by Go.

## Verified data

The source feasibility gate passed on **27 November 2026**. Nine official workbooks cover **Magh 2082 through Ashwin 2083**: six months of FY 2082/83 and three of FY 2083/84. They contain **14 conventional life insurers, 9 official subtotals, and 630 normalized facts**. Ashwin was the newest conventional-life report visible in the listing at retrieval; this is a pinned dataset, not a continuously updated feed.

Monthly first premium, renewal premium, total premium and policies issued are available in all nine reports. Active-policy stock is available in six. The scope includes micro policies sold by conventional life insurers; it excludes dedicated micro-life insurers and the separately reported foreign-employment pool. Shares use the official conventional-life subtotal.

The Ashar monthly total differs materially from the change in its reported FY-to-date totals. BimaLens uses the explicitly reported monthly figures throughout and exposes the discrepancy as a quality warning. No missing values are replaced with zero. Exact AD month boundaries, unique-person coverage, single-premium insurer figures and YoY growth are not inferred.

Acquisition starts at the [official NIA industry-data listing](https://www.nia.gov.np/insurance-industry-data). See the [actual data audit](docs/data-audit.md), [pinned source manifest](docs/source-manifest.json), and [metric definitions](docs/metric-definitions.md). Workbooks, derived records and the SQLite database are ignored by Git because redistribution permission has not been established. A clean clone obtains the same sources using their verified URLs and hashes; no Kaggle or synthetic financial dataset is substituted.

## Run locally

Tested on Windows with **Go 1.26.5, Node 24.12, Python 3.12**, and PowerShell 7. Go 1.26+ is required by the pinned SQLite dependency; Node 24+ supports the frontend's native TypeScript test imports. No database server or LLM key is needed.

From the repository root, install dependencies:

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r ingestion/requirements.txt
npm --prefix frontend ci
Push-Location backend
go mod download
Pop-Location
```

Acquire, normalize, and import official reports:

```powershell
.\.venv\Scripts\python.exe ingestion/fetch.py
.\.venv\Scripts\python.exe ingestion/normalize.py
Push-Location backend
go run ./cmd/import --file ../data/staging/facts.json
Pop-Location
```

Once your Python environment is active, the same import sequence is available as `./scripts/import.ps1`. On macOS/Linux, activate `.venv/bin/activate` and use `python`; `make setup fetch import` is also available.

Start the API in one terminal:

```powershell
cd backend
go run ./cmd/server
```

Start the dashboard in a second terminal from the repository root:

```powershell
npm --prefix frontend run dev
```

Open **[http://127.0.0.1:5173](http://127.0.0.1:5173)**. The API uses **[http://127.0.0.1:8080/api/v1/health](http://127.0.0.1:8080/api/v1/health)**. Use `127.0.0.1` consistently: CORS permits the configured frontend origin. Stop foreground servers with Ctrl+C. **Restart the API after importing data**, because it loads one consistent snapshot at startup.

If the NIA website is unavailable, manually download the exact files linked in `docs/source-manifest.json` and place them unchanged under `data/raw/`. Then run:

```powershell
python ingestion/normalize.py --manifest docs/source-manifest.json --raw-dir data/raw --output data/staging/facts.json
cd backend
go run ./cmd/import --file ../data/staging/facts.json
```

The offline normalizer never requires internet access. An empty database displays honest unavailable states. Unknown layouts, hash changes, units, aliases, and unexplained subtotal mismatches fail with diagnostics. For a new source revision, review the new bytes and increment its manifest version; retain prior sources.

## Configuration

`.env.example` documents all supported variables. The server reads **exported environment variables**, not `.env` files automatically. Defaults are loopback-only API `127.0.0.1:8080`, database `../data/bimalens.db` relative to `backend/`, frontend origin `http://127.0.0.1:5173`, and a 25% absolute growth flag threshold.

For the optional analyst, export `LLM_API_KEY`, `LLM_BASE_URL`, and `LLM_MODEL` in the API terminal. It supports an OpenAI-compatible `/chat/completions` endpoint with function calling. The default base URL is `https://api.openai.com/v1`; the default model is `gpt-4o-mini`. Keep keys out of frontend variables and Git. Provider access is optional and may incur provider charges when used.

The analyst allows five rounds and six tool calls within a bounded deadline. Read-only tools expose overview, trends, insurer comparison, changes, and source provenance. The model returns approved claim IDs; Go validates the IDs and renders the source-backed text. There is no model-issued SQL or arbitrary web access. Causes, forecasts and investment recommendations are unsupported. Real-provider operation has **not** been tested with a paid API key; orchestration is covered with a fake HTTP transport.

## Verification

```powershell
python -m unittest discover -s ingestion/tests -v
Push-Location backend
go test -p 1 ./...
go build ./cmd/server ./cmd/import
Pop-Location
npm --prefix frontend test
npm --prefix frontend run build
# With the no-key API running and original workbooks present:
python scripts/evaluate.py
```

Observed results on 27 November 2026:

| Check | Result |
| --- | --- |
| Python ingestion tests | 12 passed |
| Go tests | All analytics, store, API and analyst packages passed |
| Frontend exact-format tests | 5 passed |
| Go executable builds | Passed |
| TypeScript and Vite production build | Passed |
| Repeat import | 9 sources / 630 facts after each import; no duplicate facts |
| Independent workbook-to-live-API evaluation | 20 / 20 passed |
| Browser checks | Overview, insurer search, evidence dialog, flags, periods, sources, deterministic analyst, empty micro-life scope and mobile layout checked |

The evaluation reads original workbook cells independently and compares their values/formulas to the live API. Its 20 questions are in `evaluation/questions.json`. This is a deterministic data/API evaluation, **not a measured live-model accuracy score**. Synthetic records exist only inside tests.

## Structure and tradeoffs

```text
ingestion/             Pinned source acquisition, explicit workbook adapter, tests
backend/cmd/           Server and transactional import CLI
backend/internal/      Domain, SQLite store/migration, analytics, API, analyst
frontend/src/          Public landing page, React research workspace and source dialogs
data/raw/              Local immutable originals (ignored)
data/staging/          Local canonical JSON (ignored)
docs/                  Source audit, manifest, architecture, metric definitions
evaluation/            Original source-grounded evaluation questions
scripts/               Import helper and independent live evaluation
```

[Architecture details](docs/architecture.md) explain source-version selection, integer money, nullable-total uniqueness, snapshot loading, and the agent boundary. The frontend uses small custom CSS components and a labeled chart with a data table instead of adding a component framework and chart library. This keeps the project easy to explain and run. SQLite, a Python CLI and one Go service provide the required workflow without infrastructure services.

## Demo and roadmap

Use the [demo walkthrough](docs/demo.md). Local review screenshots are saved under `docs/screenshots/` and intentionally ignored with other derived artifacts. No hosted deployment is configured.

Next work includes dedicated micro-life ingestion, additional reporting frequencies, and a hosted deployment with authentication and rate limits. These are planned extensions, not current features. Reports and derived artifacts remain excluded from Git pending redistribution review.

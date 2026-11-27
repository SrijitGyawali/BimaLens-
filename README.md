# BimaLens

**Evidence-backed research for Nepal's life-insurance market.** BimaLens turns the Nepal Insurance Authority's (NIA) official monthly Excel reports into comparable premiums, market shares, concentration measures and insurer histories. Every figure links back to the workbook cell it came from.

Built for analysts, insurance professionals and researchers. No Kaggle or synthetic data: the dataset is built from nine official NIA workbooks (Magh 2082 to Ashwin 2083, 14 insurers, 630 facts).

![BimaLens market overview](docs/images/overview.png)

[What the data shows](#what-the-data-shows) · [Features](#features) · [How the data is built](#verified-data) · [Run locally](#run-locally) · [How I used AI](#how-i-used-ai-tools)

## What the data shows

Calculated by BimaLens from the nine imported reports (conventional life insurers):

- **Nepal Life Insurance had the largest gross premium in all nine months**, with a market share between 24.43% (Ashwin 2083) and 28.83% (Jestha 2083).
- **The market is concentrated but not dominated by one insurer.** HHI stayed between 1,175 and 1,453, and the top three insurers held 46.4% to 56.7% of premium.
- **Renewals provide most premium.** Renewal premium was 63.8% to 82.8% of total premium. The lowest month was Ashar, the final month of FY 2082/83, and the highest was Shrawan, the first month of FY 2083/84.
- **Ashwin 2083 premium was NPR 16,98,06,01,515**, 18.61% above Bhadra.

These are descriptive comparisons of reported figures. BimaLens does not claim causes or make forecasts.

## The problem

Nepal's insurance figures are published as separate monthly spreadsheets, in Nepali, with amounts in lakh rupees. Comparing insurers means collecting reports, converting units, lining up fiscal months and checking whether a number is a monthly figure or a year-to-date total. A chart alone does not tell a researcher where its numbers came from.

## What BimaLens solves

BimaLens brings these reports into one research desk. Users can compare premiums and market share, follow one insurer over time, see how concentrated the market is, investigate monthly movements, and open the original report evidence beside each figure. The goal is a repeatable path from an official workbook to a defensible comparison, with gaps and discrepancies visible.

## Features

| | |
|---|---|
| ![Insurer profile](docs/images/insurer-profile.png) | ![Market structure](docs/images/market-structure.png) |
| **Insurer profiles**: rank, share, growth and premium mix for each insurer across every report | **Market structure**: concentration (HHI, top-three share) and renewal share over time |

- **Overview**: monthly premium, month-over-month growth, policies issued and a premium history chart with an accessible data table.
- **Insurers**: search and rank insurers by premium, market share, growth and share change. Each name opens its profile.
- **Market changes**: largest share gains and losses, plus configurable rule-based flags for large premium changes.
- **Market structure**: HHI, top-three share and renewal share for every period, with a plain-language guide to reading them.
- **Sources**: the original workbook link, SHA-256, retrieval date, raw values, units and cell coordinates behind every figure.
- **AI analyst (optional)**: a tool-calling agent answers questions using seven read-only data tools. It can only pick from claims that Go calculated from the data, so it cannot invent numbers, and the answer shows which tools it used. Without an API key, the app shows a deterministic brief instead.
- **Reproducible pipeline**: Python downloads and checks the workbooks; Go imports them atomically into SQLite, and running the import twice adds no duplicates.
- **Report watcher**: a scheduled GitHub Action checks the NIA listing every morning, validates any new monthly report with the same parser as the import, and opens a pull request that adds it to the source manifest. See [Keeping the data current](#keeping-the-data-current).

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

## Verified data

The source feasibility gate passed on **27 November 2026**. Nine official workbooks cover **Magh 2082 through Ashwin 2083**: six months of FY 2082/83 and three of FY 2083/84. They contain **14 conventional life insurers, 9 official subtotals, and 630 normalized facts**. Ashwin was the newest conventional-life report visible in the listing at retrieval. The dataset is pinned: new reports enter only through a reviewed change to the manifest, which the [report watcher](#keeping-the-data-current) proposes automatically.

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

## Keeping the data current

NIA publishes one monthly life report roughly every month. [`ingestion/watch.py`](ingestion/watch.py) automates finding and checking it:

1. It reads the official listing (respecting robots.txt) and works out each report's fiscal month from its title, accepting spelling variants such as *Baishak* and *Baishakh*.
2. It takes only reports **newer than the latest pinned month**, or a new file for a month that is already pinned (an official revision, which gets the next version number). The listing also holds older reports back to 2081; those are outside the dataset and are ignored.
3. It downloads each candidate, checks it is a real XLSX file, and parses it with the same adapter as the import: headings, all 14 insurer rows, reconciliation to the official subtotal, and agreement between the listing title and the worksheet's month. A changed layout fails loudly instead of entering the data.
4. It adds the report to `docs/source-manifest.json` and writes a summary with the total premium, policies issued and SHA-256.

[`.github/workflows/watch-nia.yml`](.github/workflows/watch-nia.yml) runs this every day at 09:00 Nepal time (or on demand from the Actions tab). When a new report passes, it pushes a branch and opens a pull request that changes only the manifest, so a person reviews every new source before it is used. Run it locally with:

```powershell
python ingestion/watch.py
```

For the workflow to open pull requests, enable **Settings → Actions → General → Allow GitHub Actions to create and approve pull requests** in the repository. GitHub pauses scheduled workflows after 60 days without repository activity.

## Configuration

`.env.example` documents all supported variables. The server reads **exported environment variables**, not `.env` files automatically. Defaults are loopback-only API `127.0.0.1:8080`, database `../data/bimalens.db` relative to `backend/`, frontend origin `http://127.0.0.1:5173`, and a 25% absolute growth flag threshold.

For the optional analyst, export `LLM_API_KEY`, `LLM_BASE_URL`, and `LLM_MODEL` in the API terminal. It supports any OpenAI-compatible `/chat/completions` endpoint with function calling. The default is OpenAI (`https://api.openai.com/v1`, `gpt-4o-mini`); `.env.example` also lists Google Gemini and Groq, which offer free API keys. Keep keys out of frontend variables and Git.

The analyst allows five rounds and six tool calls within a bounded deadline. Seven read-only tools expose the market overview, trends, insurer comparison, changes, market structure, a single insurer's profile, and source provenance. Each tool returns numbered claims that Go wrote from the data. The model replies only with the IDs of the claims that answer the question; Go checks every ID and renders the text with its sources, so the model never writes a number itself. There is no model-issued SQL or arbitrary web access. Causes, forecasts and investment recommendations are unsupported. Real-provider operation has **not** been tested with a paid API key; orchestration is covered with a fake HTTP transport.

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
| Python ingestion and watcher tests | 21 passed |
| Go tests | All analytics, store, API and analyst packages passed |
| Frontend formatting tests | 7 passed |
| Go executable builds | Passed |
| TypeScript and Vite production build | Passed |
| Repeat import | 9 sources / 630 facts after each import; no duplicate facts |
| Independent workbook-to-live-API evaluation | 20 / 20 passed |
| Live watcher run against the NIA listing | No new report found; with Ashwin removed from a copy of the manifest, it rediscovered Ashwin and rebuilt an entry with the same hash, period, worksheet and size |
| Browser checks | Overview, insurer search, insurer profile, market structure, evidence dialog, flags, periods, sources, deterministic analyst, empty micro-life scope and mobile layout checked |

The evaluation reads original workbook cells independently and compares their values/formulas to the live API. Its 20 questions are in `evaluation/questions.json`. This is a deterministic data/API evaluation, **not a measured live-model accuracy score**. Synthetic records exist only inside tests.

## How I used AI tools

The brief allows AI coding tools, so here is how they were used. The first version was built with OpenAI Codex, working from the specification in [docs/BUILD_SPEC.md](docs/BUILD_SPEC.md). Claude Code was then used to simplify the code, harden the analyst, and add the insurer profile, market structure and report watcher features. Every figure the app shows is checked against the original workbooks by `scripts/evaluate.py`, and the commit history records each step.

## Structure and tradeoffs

```text
ingestion/             Pinned source acquisition, explicit workbook adapter, report watcher, tests
backend/cmd/           Server and transactional import CLI
backend/internal/      Domain, SQLite store/migration, analytics, API, analyst
frontend/src/          Public landing page, React research workspace and source dialogs
docs/images/           README screenshots of the running app
data/raw/              Local immutable originals (ignored)
data/staging/          Local canonical JSON (ignored)
docs/                  Source audit, manifest, architecture, metric definitions
evaluation/            Original source-grounded evaluation questions
scripts/               Import helper and independent live evaluation
```

[Architecture details](docs/architecture.md) explain source-version selection, integer money, nullable-total uniqueness, snapshot loading, and the agent boundary. The frontend uses small custom CSS components and a labeled chart with a data table instead of adding a component framework and chart library. This keeps the project easy to explain and run. SQLite, a Python CLI and one Go service provide the required workflow without infrastructure services.

## Demo and roadmap

Use the [demo walkthrough](docs/demo.md). Screenshots of the running app are in `docs/images/`. No hosted deployment is configured yet.

Next work includes dedicated micro-life ingestion, additional reporting frequencies, and a hosted deployment with authentication and rate limits. These are planned extensions, not current features. Reports and derived artifacts remain excluded from Git pending redistribution review.

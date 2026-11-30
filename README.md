# BimaLens

**Evidence-backed research for Nepal's life-insurance market.**

BimaLens turns the Nepal Insurance Authority's (NIA) official monthly Excel reports into one research desk. It shows premiums, market shares, concentration and insurer histories, and links every number back to the exact workbook cell it came from. An AI analyst answers questions in plain English without being able to invent a figure.

**Live demo: [bimalens.onrender.com](https://bimalens.onrender.com)**

> It runs on Render's free plan, so the first visit after a quiet period can take about a minute while the server wakes up.

![BimaLens market overview](docs/images/overview.png)

**Contents:** [At a glance](#at-a-glance) · [Key findings](#key-findings) · [Features](#features) · [AI analyst](#ai-analyst) · [Architecture](#architecture) · [How the data is built](#how-the-data-is-built) · [Report watcher](#report-watcher) · [Getting started](#getting-started) · [Deployment](#deployment) · [Testing](#testing) · [Project structure](#project-structure)

---

## At a glance

| | |
| --- | --- |
| **Problem** | NIA publishes insurance figures as separate monthly spreadsheets, in Nepali, with amounts in lakh rupees. Comparing insurers means collecting reports, converting units and lining up fiscal months by hand, and charts rarely show where their numbers came from. |
| **Solution** | BimaLens downloads the official reports, validates them, and turns them into comparable figures that can be traced to their source cell, with an AI analyst on top that only quotes verified facts. |
| **Users** | Insurance analysts, industry professionals, investors, journalists and researchers. |
| **Data** | 9 official NIA workbooks (Magh 2082 to Ashwin 2083), 14 conventional life insurers, 630 facts. No Kaggle or synthetic data. |
| **Stack** | Python (ingestion) · Go + SQLite (backend) · React + TypeScript (frontend) · Groq LLM (analyst) · GitHub Actions · Render |

## Key findings

Calculated by BimaLens from the nine imported reports:

- **Nepal Life Insurance led every month,** with the largest gross premium in all nine reports and a market share of 24.43% to 28.83%.
- **The market is concentrated but not dominated.** HHI stayed between 1,175 and 1,453, and the top three insurers held 46.4% to 56.7% of premium.
- **Renewals provide most premium:** 63.8% to 82.8% of the total. The share was lowest in Ashar, the last month of the fiscal year, and highest in Shrawan, the first.
- **Ashwin 2083 premium was NPR 16,98,06,01,515**, up 18.61% from Bhadra.

> These are descriptive comparisons of reported figures. BimaLens does not claim causes or make forecasts.

## Features

| Page | What it shows |
| --- | --- |
| **Overview** | Monthly premium, month-over-month growth, policies issued and premium history |
| **Insurers** | Search and rank insurers by premium, market share, growth and share change |
| **Insurer profile** | One insurer's rank, share, growth and premium mix across every report |
| **Market changes** | Largest share gains and losses, plus flags for premium changes of 25% or more |
| **Market structure** | Concentration (HHI, top-three share) and renewal share over time |
| **Analyst** | A chat that answers questions using only verified figures, with sources for each answer |
| **Sources** | Original workbook link, SHA-256 fingerprint, retrieval date and cell for every figure |

| Insurer profile | Market structure |
| --- | --- |
| ![Insurer profile](docs/images/insurer-profile.png) | ![Market structure](docs/images/market-structure.png) |

## AI analyst

Ask a question in plain English and get an answer whose every number comes from the NIA reports.

![AI analyst answering a question with verified facts, sources and answer details](docs/images/analyst-answer.jpg)

**How it works, and why it can't invent numbers:**

1. The question goes to the LLM together with **7 read-only data tools**: market overview, trends, insurer comparison, market changes, market structure, insurer profile and source lookup.
2. Each tool runs the same Go analytics as the dashboard and returns **numbered claims**, for example *"Ashwin 2083 National Life Insurance gross premium share was 14.75%"*, each linked to its source report.
3. The model finishes by calling `submit_answer` with only the **IDs** of the claims that answer the question.
4. Go checks every ID against the claims the tools returned, then builds the answer from its own claim text. **The model never writes a number.**

The chat shows each answer as numbered facts with the figures in bold, report-named source buttons, and an **Answer details** panel listing the data tools used, the source files and any data notes. It refuses questions about causes, forecasts or investments, and it has no SQL or web access.

<details>
<summary>Start screen and configuration</summary>

![Analyst start screen with suggested questions](docs/images/analyst-start.jpg)

| Variable | Purpose |
| --- | --- |
| `LLM_API_KEY` | Provider key. Leave it empty to disable the chat; the page then shows a calculated market brief. |
| `LLM_BASE_URL` | Any OpenAI-compatible endpoint, e.g. `https://api.groq.com/openai/v1` |
| `LLM_MODEL` | Model name. The live site uses `openai/gpt-oss-120b` on Groq's free tier. |

**Reliability:**

- Failed answers are retried once, and the server logs the provider's real error message.
- Optional `null` tool arguments are accepted.
- The model sees only claim IDs and text, which keeps each request inside Groq's free-tier limit of 8,000 tokens a minute.
- When that limit is reached, the chat shows a clear "busy, try again" message.

</details>

## Architecture

<p align="center"><img src="docs/images/architecture.svg" alt="BimaLens architecture: NIA reports flow through Python ingestion, a Go and SQLite backend, and into the research desk and AI analyst; a daily GitHub Action watches for new reports" width="100%"></p>

| Layer | Technology | Responsibility |
| --- | --- | --- |
| Ingestion | Python, openpyxl | Download official workbooks, verify hashes, parse the Nepali layout, reconcile totals |
| Backend | Go, Gin, SQLite | Import atomically, calculate shares, growth and HHI exactly, and serve a validated REST API |
| Frontend | React, TypeScript, Vite, GSAP | Research desk with charts, accessible tables, source evidence and the analyst chat |
| Analyst | OpenAI-compatible LLM (Groq) | Chooses which verified claims answer a question (optional) |
| Automation | GitHub Actions | Tests on every push, plus a daily check for new NIA reports |

**Design choices:**

- **Whole rupees, exact maths.** Money is stored as integer rupees, never floats, and ratios use exact fractions until they are displayed, so totals always reconcile.
- **Provenance is kept.** Every fact keeps its source file, sheet and cell.
- **AI is optional.** The app runs fully without an AI key, because the AI is a layer on top of the data, not the source of it.

More detail: [docs/architecture.md](docs/architecture.md).

## How the data is built

```text
NIA listing  →  download  →  verify hash  →  parse + convert  →  reconcile totals  →  import
```

1. **Source:** monthly life-insurance workbooks from the [NIA industry-data page](https://www.nia.gov.np/insurance-industry-data), each pinned in [docs/source-manifest.json](docs/source-manifest.json) with its URL and SHA-256 hash.
2. **Download and verify:** `fetch.py` respects robots.txt and rejects any file whose hash differs from the manifest.
3. **Parse and convert:** `normalize.py` checks the Nepali headings and all 14 insurer rows, converts lakh to whole NPR, and records the sheet and cell of every value.
4. **Reconcile:** insurer rows must add up to the official subtotal, or the import stops.
5. **Import:** Go loads the facts into SQLite in one transaction, so running it twice adds nothing.

**Data rules:**

- Monthly figures come straight from the reported monthly columns, never from subtracting year-to-date totals.
- Market share uses the official conventional-life subtotal.
- Missing values stay "unavailable", never zero.
- Known source inconsistencies are shown as warnings. For example, the Ashar report's monthly total differs from its year-to-date totals by about NPR 1.58 billion.

The raw workbooks and the database are not committed, because permission to redistribute them has not been established. A clean clone downloads the same files and verifies them by hash. Details: [data audit](docs/data-audit.md) · [metric definitions](docs/metric-definitions.md).

## Report watcher

NIA publishes a new report roughly every month. [ingestion/watch.py](ingestion/watch.py) finds it automatically:

1. Reads the NIA listing and works out each report's fiscal month from its title.
2. Keeps only reports **newer than the latest imported month**, or revised files for months already imported.
3. Validates each one with the same parser as the import.
4. Adds it to the source manifest and opens a **pull request** for review.

The [watch-nia workflow](.github/workflows/watch-nia.yml) runs daily at 09:00 Nepal time. To let it open pull requests, enable *Settings → Actions → General → Allow GitHub Actions to create and approve pull requests*.

## Getting started

**Prerequisites:** Python 3.12, Go 1.26+ and Node 24+. You don't need a database server or an API key.

```powershell
# 1. Install dependencies
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r ingestion/requirements.txt
npm --prefix frontend ci
go -C backend mod download

# 2. Download and import the official reports
.\.venv\Scripts\python.exe ingestion/fetch.py
.\.venv\Scripts\python.exe ingestion/normalize.py
go -C backend run ./cmd/import --file ../data/staging/facts.json
```

**3. Start the app** in two terminals:

```powershell
go -C backend run ./cmd/server
```

```powershell
npm --prefix frontend run dev
```

Open **http://127.0.0.1:5173**. To enable the AI analyst, copy [.env.example](.env.example) to `.env` and set the three `LLM_` variables. Restart the API after each import.

> On macOS or Linux, use `source .venv/bin/activate` and `python`, or run `make setup fetch import`.

## Deployment

The live site runs as **one Render web service** built from the [Dockerfile](Dockerfile):

1. Build the React site.
2. Download the pinned NIA workbooks and verify their hashes. NIA's server omits an intermediate TLS certificate, so the public one is bundled in [ingestion/certs](ingestion/certs) to complete the chain; certificate verification stays on.
3. Import the facts into SQLite.
4. Ship a small non-root image in which the Go server serves both the API and the website.

Each deploy rebuilds the data from the official source. The Groq key is set as a Render environment variable, never in the repo. The public site limits the analyst to 30 questions a minute. [render.yaml](render.yaml) records the service settings.

## Testing

```powershell
python -m unittest discover -s ingestion/tests
go -C backend test ./...
npm --prefix frontend test
python scripts/evaluate.py   # needs the API running and the workbooks downloaded
```

| Check | Result |
| --- | --- |
| Python ingestion and watcher tests | 21 passed |
| Go analytics, store, API and analyst tests (including tool-call, rate-limit and invented-claim cases) | All passed |
| Frontend formatting tests | 7 passed |
| Workbook-to-API evaluation ([20 questions](evaluation/questions.json)), locally and against the live site | 20 / 20 passed |
| Repeat import | Still 9 sources and 630 facts |
| Live AI analyst with Groq | Answers with verified, sourced facts |

The evaluation reads the original workbook cells independently and compares them with the API. CI runs the tests on every push.

## Project structure

```text
ingestion/        Python: fetch, normalize, report watcher, tests
backend/
  cmd/            Go entry points: API server and importer
  internal/       analytics, api, agent (AI analyst), store (SQLite), domain
frontend/src/     React research desk, analyst chat (analyst.tsx), landing page
docs/             Data audit, source manifest, metric definitions, architecture, images
evaluation/       20 source-grounded evaluation questions
scripts/          Evaluation and import helpers
.github/          CI and the daily report watcher
```

## How I used AI tools

The brief allows AI coding tools. The first version was built with OpenAI Codex from the specification in [docs/BUILD_SPEC.md](docs/BUILD_SPEC.md). Claude Code was then used to simplify the code, harden the analyst for a real LLM provider, build the chat interface, and add the insurer profile, market structure and report watcher features. Every figure the app shows is checked against the original workbooks by `scripts/evaluate.py`, and the commit history records each step.

## Limitations and next steps

- Covers conventional life insurers only. Dedicated micro-life and non-life insurers are not yet imported.
- Growth is month over month; year-over-year comparisons need more history.
- Groq's free tier allows a few analyst questions a minute, and the free hosting plan sleeps when idle.
- Next steps: micro-life ingestion, a monthly "what changed" briefing, and insurer side-by-side comparison.

Demo: [3-minute video script](docs/demo-video-script.md) · [full walkthrough](docs/demo.md)

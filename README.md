# BimaLens

**Evidence-backed research for Nepal's life-insurance market.**

BimaLens turns the Nepal Insurance Authority's (NIA) official monthly Excel reports into one research desk: premiums, market shares, concentration and insurer histories, where every number links back to the exact workbook cell it came from.

### Live demo: **[bimalens.onrender.com](https://bimalens.onrender.com)**

> Hosted on Render's free plan: the first visit after a quiet period can take about a minute while the server wakes up.

![BimaLens market overview](docs/images/overview.png)

**Contents:** [Overview](#overview) · [Key findings](#key-findings) · [Features](#features) · [Architecture](#architecture) · [How the data is built](#how-the-data-is-built) · [AI analyst](#ai-analyst) · [Report watcher](#report-watcher) · [Getting started](#getting-started) · [Deployment](#deployment) · [Testing](#testing) · [Project structure](#project-structure)

---

## Overview

| | |
| --- | --- |
| **Problem** | NIA publishes insurance figures as separate monthly spreadsheets, in Nepali, with amounts in lakh rupees. Comparing insurers means collecting reports, converting units and lining up fiscal months by hand, and a chart rarely shows where its numbers came from. |
| **Solution** | BimaLens downloads the official reports, validates them, and turns them into comparable figures that can be traced to their source cell. |
| **Users** | Insurance analysts, industry professionals and researchers. |
| **Data** | 9 official NIA workbooks (Magh 2082 to Ashwin 2083), 14 conventional life insurers, 630 facts. No Kaggle or synthetic data. |

## Key findings

Calculated by BimaLens from the nine imported reports:

- **Nepal Life Insurance led every month.** It had the largest gross premium in all nine reports, with a market share of 24.43% to 28.83%.
- **The market is concentrated but not dominated.** HHI stayed between 1,175 and 1,453, and the top three insurers held 46.4% to 56.7% of premium.
- **Renewals provide most premium.** Renewal premium was 63.8% to 82.8% of the total, lowest in Ashar (the last month of the fiscal year) and highest in Shrawan (the first).
- **Ashwin 2083 premium was NPR 16,98,06,01,515**, up 18.61% from Bhadra.

> These are descriptive comparisons of reported figures. BimaLens does not claim causes or make forecasts.

## Features

| Insurer profile | Market structure |
| --- | --- |
| ![Insurer profile](docs/images/insurer-profile.png) | ![Market structure](docs/images/market-structure.png) |

| Page | What it shows |
| --- | --- |
| **Overview** | Monthly premium, month-over-month growth, policies issued, premium history |
| **Insurers** | Search and rank insurers by premium, market share, growth and share change |
| **Insurer profile** | One insurer's rank, share, growth and premium mix across every report |
| **Market changes** | Largest share gains and losses, plus flags for premium changes of 25% or more |
| **Market structure** | Concentration (HHI, top-three share) and renewal share over time |
| **Analyst** | Questions answered by an AI agent using only verified figures |
| **Sources** | Original workbook link, SHA-256 fingerprint, retrieval date and cell for every figure |

## Architecture

```mermaid
flowchart TB
    NIA[("NIA official listing<br/>monthly Excel reports")]
    W["Report watcher<br/>daily GitHub Action"]

    subgraph ING["1 · Ingestion — Python"]
        direction LR
        M["source-manifest.json<br/>pinned URLs + hashes"] --> F["fetch.py<br/>download + verify hash"] --> N["normalize.py<br/>parse · lakh → NPR · reconcile"]
    end

    subgraph BE["2 · Backend — Go + SQLite"]
        direction LR
        I["Importer<br/>atomic, no duplicates"] --> DB[("SQLite<br/>facts + provenance")] --> API["Analytics + REST API<br/>share · growth · HHI"]
    end

    subgraph APP["3 · Interfaces"]
        direction LR
        UI["React research desk<br/>charts · tables · sources"] ~~~ AG["AI analyst<br/>7 read-only tools"]
    end

    NIA --> ING
    ING -- "facts.json" --> BE
    BE -- "REST API" --> APP
    NIA -. "daily check" .-> W
    W -. "pull request" .-> ING

    classDef source fill:#241e1a,stroke:#c8a381,stroke-width:2px,color:#f5efe7
    classDef step fill:#ffffff,stroke:#a64f20,color:#241e1a
    classDef store fill:#e9dbc9,stroke:#a64f20,color:#241e1a
    classDef auto fill:#a64f20,stroke:#a64f20,color:#ffffff
    class NIA source
    class M,F,N,I,API,UI,AG step
    class DB store
    class W auto
    style ING fill:#faf6f0,stroke:#c8a381,color:#241e1a
    style BE fill:#faf6f0,stroke:#c8a381,color:#241e1a
    style APP fill:#faf6f0,stroke:#c8a381,color:#241e1a
```

| Layer | Technology | Responsibility |
| --- | --- | --- |
| Ingestion | Python, openpyxl | Download official workbooks, verify hashes, parse the Nepali layout, reconcile totals |
| Backend | Go, Gin, SQLite | Import atomically, calculate shares, growth and HHI exactly, serve a validated REST API |
| Frontend | React, TypeScript, Vite | Research desk with charts, accessible tables and source evidence |
| Analyst | OpenAI-compatible LLM | Answers questions by selecting claims that Go calculated (optional) |
| Automation | GitHub Actions | Daily check for new NIA reports, proposed as pull requests |

**Design choices:** money is stored as whole rupees (integers, never floats); ratios use exact fractions until display; the app runs fully without an AI key. More detail in [docs/architecture.md](docs/architecture.md).

## How the data is built

```text
NIA listing  →  download  →  verify  →  parse + convert  →  reconcile  →  import
```

1. **Source:** monthly life-insurance workbooks linked from the [NIA industry-data page](https://www.nia.gov.np/insurance-industry-data). Each is pinned in [docs/source-manifest.json](docs/source-manifest.json) with its URL and SHA-256 hash.
2. **Download and verify:** `fetch.py` respects robots.txt and rejects any file whose hash differs from the manifest.
3. **Parse and convert:** `normalize.py` checks the Nepali headings and all 14 insurer rows, converts lakh to whole NPR, and records the sheet and cell of every value.
4. **Reconcile:** insurer rows must add up to the official subtotal (row 20), or the import stops.
5. **Import:** Go loads the facts into SQLite in one transaction. Running it twice adds nothing.

| Measure | Coverage |
| --- | --- |
| First-year, renewal and total premium | All 9 months |
| Policies issued | All 9 months |
| Active policies | 6 months (FY 2082/83 reports only) |

**Data rules**

- Monthly figures come straight from the reported monthly columns, never by subtracting year-to-date totals.
- Market share uses the official conventional-life subtotal (it excludes dedicated micro-life insurers and the foreign-employment pool).
- Missing values stay "unavailable", never zero.
- The Ashar report's monthly total disagrees with its year-to-date totals by about NPR 1.58 billion; the app shows this as a warning.

The raw workbooks and database are not committed, because permission to redistribute them has not been established. A clean clone downloads the same files and verifies them by hash. Details: [data audit](docs/data-audit.md) · [metric definitions](docs/metric-definitions.md).

## AI analyst

The analyst answers questions such as *"Which insurer gained the most market share?"* without being able to invent numbers:

1. The question goes to an LLM together with **7 read-only tools**: market overview, trends, insurer comparison, market changes, market structure, insurer profile and source lookup.
2. Each tool runs the same Go analytics as the dashboard and returns **numbered claims**, such as *"Ashwin 2083 Nepal Life Insurance gross premium share was 24.43%"*, each linked to its source report.
3. The model replies only with the **IDs of the claims** that answer the question.
4. Go checks every ID and builds the answer from its own claim text, then shows the sources and the tools used.

Questions about causes, forecasts or investments are refused. There is no SQL access or web browsing. Without an API key, the page shows a calculated market brief instead.

| Variable | Purpose |
| --- | --- |
| `LLM_API_KEY` | Provider key; leave empty to disable the analyst |
| `LLM_BASE_URL` | Any OpenAI-compatible endpoint (OpenAI, Google Gemini and Groq are listed in [.env.example](.env.example)) |
| `LLM_MODEL` | Model name, e.g. `gpt-4o-mini` |

## Report watcher

NIA publishes a new monthly report roughly every month. [ingestion/watch.py](ingestion/watch.py) finds and checks it automatically:

1. Reads the NIA listing and works out each report's fiscal month from its title.
2. Picks only reports **newer than the latest imported month**, or a revised file for an existing month.
3. Validates each one with the same parser as the import (headings, insurer rows, totals, month).
4. Adds it to the source manifest.

The [watch-nia workflow](.github/workflows/watch-nia.yml) runs this daily at 09:00 Nepal time and opens a **pull request**, so every new source is reviewed before it is used. To let it open pull requests, enable *Settings → Actions → General → Allow GitHub Actions to create and approve pull requests*.

## Getting started

**Prerequisites:** Python 3.12, Go 1.26+, Node 24+. No database server or API key is needed.

**1. Install dependencies**

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r ingestion/requirements.txt
npm --prefix frontend ci
go -C backend mod download
```

**2. Download and import the official reports**

```powershell
.\.venv\Scripts\python.exe ingestion/fetch.py
.\.venv\Scripts\python.exe ingestion/normalize.py
go -C backend run ./cmd/import --file ../data/staging/facts.json
```

**3. Start the app** (two terminals)

```powershell
go -C backend run ./cmd/server
```

```powershell
npm --prefix frontend run dev
```

Open **http://127.0.0.1:5173**. Use `127.0.0.1` rather than `localhost`, and restart the API after each import.

> On macOS or Linux, activate the virtual environment with `source .venv/bin/activate` and use `python`, or run `make setup fetch import`. If the NIA site is unreachable, see the offline steps in the [data audit](docs/data-audit.md#reproduce-this-audit-locally).

Other settings (port, database path, flag threshold) are listed in [.env.example](.env.example).

## Deployment

The live site runs as **one Render web service** built from the [Dockerfile](Dockerfile):

1. Build the React site.
2. Download the pinned NIA workbooks and verify their hashes. NIA's server omits an intermediate TLS certificate, so the public one is bundled in [ingestion/certs](ingestion/certs) to complete the chain; certificate verification stays on.
3. Import the facts into SQLite.
4. Ship a small non-root image in which the Go server serves both the API and the website.

The data is rebuilt from the official source on every deploy, so the workbooks and database are never committed. The public site limits the AI analyst to 30 questions a minute. [render.yaml](render.yaml) records the service settings.

## Testing

```powershell
python -m unittest discover -s ingestion/tests
go -C backend test ./...
npm --prefix frontend test
python scripts/evaluate.py   # needs the API running and the workbooks downloaded
```

| Check | Result (27 Nov 2026) |
| --- | --- |
| Python ingestion and watcher tests | 21 passed |
| Go analytics, store, API and analyst tests | All passed |
| Frontend formatting tests | 7 passed |
| Workbook-to-API evaluation ([20 questions](evaluation/questions.json)) | 20 / 20 passed |
| Repeat import | Still 9 sources and 630 facts |
| Same evaluation against the live site | 20 / 20 passed |

The evaluation reads the original workbook cells independently and compares them with the live API. It tests data accuracy, not the accuracy of a live AI model. CI runs the tests on every push.

## Project structure

```text
ingestion/        Python: fetch, normalize, report watcher, tests
backend/
  cmd/            Go entry points: API server and importer
  internal/       analytics, api, agent (AI analyst), store (SQLite), domain
frontend/src/     React research desk and landing page
docs/             Data audit, source manifest, metric definitions, architecture, images
evaluation/       20 source-grounded evaluation questions
scripts/          Evaluation and import helpers
.github/          CI and the daily report watcher
```

## How I used AI tools

The brief allows AI coding tools. The first version was built with OpenAI Codex from the specification in [docs/BUILD_SPEC.md](docs/BUILD_SPEC.md). Claude Code was then used to simplify the code, harden the analyst, and add the insurer profile, market structure and report watcher features. Every figure the app shows is checked against the original workbooks by `scripts/evaluate.py`, and the commit history records each step.

## Limitations and next steps

- Covers conventional life insurers only; dedicated micro-life and non-life insurers are not yet imported.
- Growth is month over month; year-over-year needs more history.
- The AI analyst has been tested with a simulated provider, not yet with a live API key.
- The free hosting plan sleeps when idle. Next: micro-life ingestion and a [demo walkthrough](docs/demo.md) video.

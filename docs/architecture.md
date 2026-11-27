# Architecture

BimaLens is a local modular monolith. The Python CLI acquires pinned official workbooks, verifies SHA-256, inspects explicit headers, and writes one canonical staging file atomically. The Go import command validates the complete artifact before opening a SQLite transaction. Sources and facts are immutable; repeated imports add no facts. A revised workbook uses its new content hash and an explicitly reviewed higher source version.

The canonical database stores long-form facts with nullable insurer IDs for official totals, integer NPR or counts, flow/stock semantics, and exact workbook locators. An expression unique index handles the nullable industry-total key. Schema version 1 is embedded in `backend/internal/store/schema.sql`. Imports preserve previous reports. Analytics chooses one whole source for each period and scope, ordered by explicit version, retrieval instant, then hash; it does not fill missing revised rows from older versions.

The server loads a consistent SQLite snapshot at startup. Restart the API after an import. This deliberately simple lifecycle keeps dashboard requests read-only and avoids fetching official websites during requests. Go computes all financial comparisons with rational ratios before converting presentation percentages to floating point. Exact amounts are JSON decimal strings at the metric boundary. Source facts remain bounded JSON integers.

React fetches the same typed results used by the analyst. Its Vite development proxy forwards `/api` to the local Go server. The app exposes source evidence, unavailable values, and quality warnings. There is no synthetic dashboard mode.

The optional provider receives only bounded typed tool schemas. Tools call the same analytics service. Go creates evidence-linked claims and the model selects approved claim IDs; the final text is assembled from those claims. Provider-generated free-form numeric claims are never shown. No-key operation uses a clearly labeled deterministic market brief. Mock-provider tests verify orchestration without credentials.

The default server binds loopback. CORS, input limits, request deadlines and safe errors are implemented. This is a local research demo; network deployment would require authentication, rate limits, operational monitoring, and a reviewed data-redistribution policy. The project is not published by this build.

A scheduled GitHub Action runs `ingestion/watch.py` daily. It reuses the acquisition and workbook adapter code to validate any report newer than the latest pinned month (or a revision of a pinned month) and proposes it as a pull request that changes only the manifest. Sources therefore never enter the dataset without review.

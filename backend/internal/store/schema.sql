PRAGMA foreign_keys = ON;
CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY);
INSERT OR IGNORE INTO schema_migrations VALUES(1);
CREATE TABLE IF NOT EXISTS periods (
 id TEXT PRIMARY KEY, fiscal_year_bs TEXT NOT NULL, month_bs INTEGER NOT NULL CHECK(month_bs BETWEEN 1 AND 12), original_label TEXT NOT NULL, granularity TEXT NOT NULL CHECK(granularity='month')
);
CREATE TABLE IF NOT EXISTS insurers (
 id TEXT PRIMARY KEY, canonical_name TEXT NOT NULL, segment TEXT NOT NULL CHECK(segment IN ('life','micro_life'))
);
CREATE TABLE IF NOT EXISTS sources (
 id TEXT PRIMARY KEY, sha256 TEXT NOT NULL UNIQUE, source_url TEXT NOT NULL, report_title TEXT NOT NULL, retrieved_at TEXT NOT NULL, filename TEXT NOT NULL, scope TEXT NOT NULL, version INTEGER NOT NULL CHECK(version>0), parser_version TEXT NOT NULL, warnings TEXT NOT NULL, facts_digest TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS facts (
 id INTEGER PRIMARY KEY, insurer_id TEXT REFERENCES insurers(id), period_id TEXT NOT NULL REFERENCES periods(id), metric_key TEXT NOT NULL, value_integer INTEGER, unit TEXT NOT NULL, measurement_kind TEXT NOT NULL CHECK(measurement_kind IN ('flow','cumulative_flow','stock')), source_id TEXT NOT NULL REFERENCES sources(id), sheet_or_page TEXT NOT NULL, cell_or_row TEXT NOT NULL, raw_value TEXT NOT NULL, raw_unit TEXT NOT NULL, quality_status TEXT NOT NULL CHECK(quality_status IN ('verified','missing','warning')), scope TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS facts_identity ON facts(scope,period_id,COALESCE(insurer_id,''),metric_key,source_id);
CREATE TABLE IF NOT EXISTS ingestion_runs (
 id INTEGER PRIMARY KEY, started_at TEXT NOT NULL, completed_at TEXT NOT NULL, status TEXT NOT NULL, counts INTEGER NOT NULL, warnings TEXT NOT NULL
);

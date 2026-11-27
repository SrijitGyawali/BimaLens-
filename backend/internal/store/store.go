package store

import (
	"bimalens/internal/domain"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	_ "modernc.org/sqlite"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

//go:embed schema.sql
var schema string

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec(schema); e != nil {
		db.Close()
		return nil, e
	}
	return &Store{db}, nil
}
func (s *Store) Close() error { return s.db.Close() }

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)
var fyPattern = regexp.MustCompile(`^[0-9]{4}/[0-9]{2}$`)

func validScope(s string) bool { return s == "life" || s == "micro_life" }
func validate(d domain.Dataset) error {
	if d.SchemaVersion != 1 || len(d.Facts) == 0 || len(d.Facts) > 100000 {
		return fmt.Errorf("schema_version must be 1 and facts must contain 1–100000 records")
	}
	sources := map[string]domain.Source{}
	periods := map[string]bool{}
	insurers := map[string]string{}
	keys := map[string]bool{}
	for _, s := range d.Sources {
		h, e := hex.DecodeString(s.SHA256)
		u, ue := url.Parse(s.URL)
		_, te := time.Parse(time.RFC3339, s.RetrievedAt)
		if e != nil || len(h) != 32 || s.ID != s.SHA256 || s.ID != strings.ToLower(s.ID) || ue != nil || u.Scheme != "https" || u.Host == "" || te != nil || s.Title == "" || s.Filename == "" || s.ParserVersion == "" || s.Version < 1 || !validScope(s.Scope) {
			return fmt.Errorf("invalid source metadata: %s", s.ID)
		}
		if _, ok := sources[s.ID]; ok {
			return fmt.Errorf("duplicate source")
		}
		sources[s.ID] = s
	}
	for _, p := range d.Periods {
		var year int
		fmt.Sscanf(p.FiscalYear, "%d/", &year)
		if !fyPattern.MatchString(p.FiscalYear) || p.FiscalYear != fmt.Sprintf("%d/%02d", year, (year+1)%100) || p.ID != fmt.Sprintf("%d-%02d", year, p.Month) || p.Month < 1 || p.Month > 12 || p.Granularity != "month" || p.Label == "" || periods[p.ID] {
			return fmt.Errorf("invalid or duplicate period %s", p.ID)
		}
		periods[p.ID] = true
	}
	for _, i := range d.Insurers {
		if !idPattern.MatchString(i.ID) || i.Name == "" || !validScope(i.Segment) || insurers[i.ID] != "" {
			return fmt.Errorf("invalid insurer %s", i.ID)
		}
		insurers[i.ID] = i.Segment
	}
	for _, f := range d.Facts {
		s, ok := sources[f.SourceID]
		if !ok || !periods[f.PeriodID] || s.Scope != f.Scope {
			return fmt.Errorf("fact references missing/mismatched source, period or scope")
		}
		insurer := ""
		if f.InsurerID != nil {
			insurer = *f.InsurerID
			if insurers[insurer] != f.Scope {
				return fmt.Errorf("fact references missing or mismatched insurer")
			}
		}
		unit := "NPR"
		kind := "flow"
		switch f.MetricKey {
		case "gross_premium", "first_year_premium", "renewal_premium", "single_premium", "claims_paid":
		case "policies_issued":
			unit = "count"
		case "active_policies":
			unit = "count"
			kind = "stock"
		default:
			return fmt.Errorf("unsupported metric: %s", f.MetricKey)
		}
		if f.Unit != unit || (kind == "stock" && f.Kind != "stock") || (kind == "flow" && f.Kind != "flow" && f.Kind != "cumulative_flow") || f.Sheet == "" || f.Cell == "" || f.RawUnit == "" {
			return fmt.Errorf("invalid unit, measurement kind or locator for %s", f.MetricKey)
		}
		if f.Quality != "verified" && f.Quality != "missing" && f.Quality != "warning" {
			return fmt.Errorf("invalid quality status")
		}
		if (f.Value == nil) != (f.Quality == "missing") {
			return fmt.Errorf("null values require missing quality status")
		}
		if f.Value != nil && (*f.Value > 1_000_000_000_000_000 || *f.Value < -1_000_000_000_000_000) {
			return fmt.Errorf("amount out of supported range")
		}
		if f.Value != nil && *f.Value < 0 && f.Quality != "warning" {
			return fmt.Errorf("negative revisions must carry warning")
		}
		key := strings.Join([]string{f.Scope, f.PeriodID, insurer, f.MetricKey, f.SourceID}, "|")
		if keys[key] {
			return fmt.Errorf("duplicate fact including industry total")
		}
		keys[key] = true
	}
	return nil
}
func digest(facts []domain.Fact) string {
	parts := []string{}
	for _, f := range facts {
		b, _ := json.Marshal(f)
		parts = append(parts, string(b))
	}
	sort.Strings(parts)
	h := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(h[:])
}
func (s *Store) Import(d domain.Dataset) error {
	started := time.Now().UTC().Format(time.RFC3339Nano)
	if e := validate(d); e != nil {
		return e
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, p := range d.Periods {
		_, e = tx.Exec(`INSERT OR IGNORE INTO periods VALUES(?,?,?,?,?)`, p.ID, p.FiscalYear, p.Month, p.Label, p.Granularity)
		if e != nil {
			return e
		}
		var fy, label, g string
		var month int
		if e = tx.QueryRow(`SELECT fiscal_year_bs,month_bs,original_label,granularity FROM periods WHERE id=?`, p.ID).Scan(&fy, &month, &label, &g); e != nil {
			return e
		}
		if fy != p.FiscalYear || month != p.Month || g != p.Granularity {
			return fmt.Errorf("period metadata conflict")
		}
	}
	for _, i := range d.Insurers {
		_, e = tx.Exec(`INSERT OR IGNORE INTO insurers VALUES(?,?,?)`, i.ID, i.Name, i.Segment)
		if e != nil {
			return e
		}
		var name, seg string
		if e = tx.QueryRow(`SELECT canonical_name,segment FROM insurers WHERE id=?`, i.ID).Scan(&name, &seg); e != nil {
			return e
		}
		if name != i.Name || seg != i.Segment {
			return fmt.Errorf("insurer alias conflict: %s", i.ID)
		}
	}
	count := 0
	for _, src := range d.Sources {
		fs := []domain.Fact{}
		for _, f := range d.Facts {
			if f.SourceID == src.ID {
				fs = append(fs, f)
			}
		}
		if len(fs) == 0 {
			return fmt.Errorf("source has no facts")
		}
		hash := digest(fs)
		var existing, originalScope, originalParser, originalWarnings string
		var originalVersion int
		e = tx.QueryRow(`SELECT facts_digest,scope,version,parser_version,warnings FROM sources WHERE id=?`, src.ID).
			Scan(&existing, &originalScope, &originalVersion, &originalParser, &originalWarnings)
		if e == nil {
			if existing != hash {
				return fmt.Errorf("immutable source hash has different facts; review parser/version")
			}
			if originalScope != src.Scope || originalVersion != src.Version || originalParser != src.ParserVersion {
				return fmt.Errorf("immutable source hash has different scope, version or parser version")
			}
			var warnings []string
			if e = json.Unmarshal([]byte(originalWarnings), &warnings); e != nil {
				return e
			}
			originalCount := len(warnings)
			for _, warning := range src.Warnings {
				if !slices.Contains(warnings, warning) {
					warnings = append(warnings, warning)
				}
			}
			if len(warnings) != originalCount {
				w, _ := json.Marshal(warnings)
				if _, e = tx.Exec(`UPDATE sources SET warnings=? WHERE id=?`, string(w), src.ID); e != nil {
					return e
				}
			}
			continue
		}
		if e != sql.ErrNoRows {
			return e
		}
		warnings := src.Warnings
		if warnings == nil {
			warnings = []string{}
		}
		w, _ := json.Marshal(warnings)
		_, e = tx.Exec(`INSERT INTO sources VALUES(?,?,?,?,?,?,?,?,?,?,?)`, src.ID, src.SHA256, src.URL, src.Title, src.RetrievedAt, src.Filename, src.Scope, src.Version, src.ParserVersion, string(w), hash)
		if e != nil {
			return e
		}
		for _, f := range fs {
			_, e = tx.Exec(`INSERT INTO facts(insurer_id,period_id,metric_key,value_integer,unit,measurement_kind,source_id,sheet_or_page,cell_or_row,raw_value,raw_unit,quality_status,scope) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, f.InsurerID, f.PeriodID, f.MetricKey, f.Value, f.Unit, f.Kind, f.SourceID, f.Sheet, f.Cell, f.RawValue, f.RawUnit, f.Quality, f.Scope)
			if e != nil {
				return e
			}
			count++
		}
	}
	_, e = tx.Exec(`INSERT INTO ingestion_runs(started_at,completed_at,status,counts,warnings) VALUES(?,?,'success',?,'[]')`, started, time.Now().UTC().Format(time.RFC3339Nano), count)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Load() (domain.Dataset, error) {
	d := domain.Dataset{SchemaVersion: 1, Sources: []domain.Source{}, Periods: []domain.Period{}, Insurers: []domain.Insurer{}, Facts: []domain.Fact{}}
	// All tables must reflect the same committed import when another process writes.
	tx, e := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return d, e
	}
	defer tx.Rollback()
	rows, e := tx.Query(`SELECT id,fiscal_year_bs,month_bs,original_label,granularity FROM periods ORDER BY id`)
	if e != nil {
		return d, e
	}
	for rows.Next() {
		var p domain.Period
		if e = rows.Scan(&p.ID, &p.FiscalYear, &p.Month, &p.Label, &p.Granularity); e != nil {
			rows.Close()
			return d, e
		}
		d.Periods = append(d.Periods, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return d, e
	}
	rows, e = tx.Query(`SELECT id,canonical_name,segment FROM insurers ORDER BY id`)
	if e != nil {
		return d, e
	}
	for rows.Next() {
		var i domain.Insurer
		if e = rows.Scan(&i.ID, &i.Name, &i.Segment); e != nil {
			rows.Close()
			return d, e
		}
		d.Insurers = append(d.Insurers, i)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return d, e
	}
	rows, e = tx.Query(`SELECT id,sha256,source_url,report_title,retrieved_at,filename,scope,version,parser_version,warnings FROM sources ORDER BY retrieved_at,id`)
	if e != nil {
		return d, e
	}
	for rows.Next() {
		var x domain.Source
		var w string
		if e = rows.Scan(&x.ID, &x.SHA256, &x.URL, &x.Title, &x.RetrievedAt, &x.Filename, &x.Scope, &x.Version, &x.ParserVersion, &w); e != nil {
			rows.Close()
			return d, e
		}
		if e = json.Unmarshal([]byte(w), &x.Warnings); e != nil {
			rows.Close()
			return d, e
		}
		d.Sources = append(d.Sources, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return d, e
	}
	rows, e = tx.Query(`SELECT insurer_id,period_id,metric_key,value_integer,unit,measurement_kind,source_id,sheet_or_page,cell_or_row,raw_value,raw_unit,quality_status,scope FROM facts ORDER BY period_id,source_id,insurer_id,metric_key`)
	if e != nil {
		return d, e
	}
	for rows.Next() {
		var f domain.Fact
		if e = rows.Scan(&f.InsurerID, &f.PeriodID, &f.MetricKey, &f.Value, &f.Unit, &f.Kind, &f.SourceID, &f.Sheet, &f.Cell, &f.RawValue, &f.RawUnit, &f.Quality, &f.Scope); e != nil {
			rows.Close()
			return d, e
		}
		d.Facts = append(d.Facts, f)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return d, e
	}
	return d, tx.Commit()
}

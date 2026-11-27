package store

import (
	"bimalens/internal/domain"
	"strings"
	"testing"
)

func sample() domain.Dataset {
	n := int64(100)
	h := strings.Repeat("a", 64)
	return domain.Dataset{SchemaVersion: 1, Sources: []domain.Source{{ID: h, SHA256: h, URL: "https://www.nia.gov.np/report.xlsx", Title: "TEST ONLY", RetrievedAt: "2026-11-27T00:00:00Z", Filename: "test.xlsx", Scope: "life", Version: 1, ParserVersion: "test"}}, Periods: []domain.Period{{ID: "2083-01", FiscalYear: "2083/84", Month: 1, Label: "Shrawan 2083", Granularity: "month"}}, Facts: []domain.Fact{{PeriodID: "2083-01", MetricKey: "gross_premium", Value: &n, Unit: "NPR", Kind: "flow", SourceID: h, Sheet: "Sheet1", Cell: "D2", RawValue: "100", RawUnit: "NPR", Quality: "verified", Scope: "life"}}}
}
func TestImportIdempotentAtomic(t *testing.T) {
	s, e := Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	d := sample()
	if e = s.Import(d); e != nil {
		t.Fatal(e)
	}
	if e = s.Import(d); e != nil {
		t.Fatal(e)
	}
	got, e := s.Load()
	if e != nil || len(got.Facts) != 1 {
		t.Fatalf("duplicate import: %+v %v", got, e)
	}
	invalid := sample()
	invalid.Sources[0].ID = strings.Repeat("b", 64)
	invalid.Sources[0].SHA256 = invalid.Sources[0].ID
	invalid.Facts[0].SourceID = "missing"
	if s.Import(invalid) == nil {
		t.Fatal("invalid source accepted")
	}
	got, _ = s.Load()
	if len(got.Sources) != 1 || len(got.Facts) != 1 {
		t.Fatal("partial import")
	}
}
func TestDuplicateIndustryFactRejected(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	d := sample()
	d.Facts = append(d.Facts, d.Facts[0])
	if s.Import(d) == nil {
		t.Fatal("duplicate nullable insurer key accepted")
	}
}
func TestImmutableHash(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	d := sample()
	if e := s.Import(d); e != nil {
		t.Fatal(e)
	}
	v := int64(999)
	d.Facts[0].Value = &v
	if s.Import(d) == nil {
		t.Fatal("same hash facts silently changed")
	}
}

func TestSourceReplayPreservesIdentityMetadata(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := sample()
	if err := s.Import(d); err != nil {
		t.Fatal(err)
	}
	original := d.Sources[0]
	d.Sources[0].RetrievedAt = "2026-11-27T12:00:00Z"
	d.Sources[0].URL = "https://nia.gov.np/report.xlsx"
	if err := s.Import(d); err != nil {
		t.Fatalf("refetch rejected: %v", err)
	}
	d.Sources[0].Version++
	if err := s.Import(d); err == nil {
		t.Fatal("same hash accepted with a changed source version")
	}
	d.Sources[0].Version = original.Version
	d.Sources[0].ParserVersion = "changed"
	if err := s.Import(d); err == nil {
		t.Fatal("same hash accepted with a changed parser version")
	}
	loaded, err := s.Load()
	if err != nil || len(loaded.Sources) != 1 {
		t.Fatalf("load: %v, sources: %v", err, loaded.Sources)
	}
	if source := loaded.Sources[0]; source.URL != original.URL || source.RetrievedAt != original.RetrievedAt {
		t.Fatalf("refetch replaced original provenance: %+v", source)
	}
}

func TestSourceReplayEnrichesWarnings(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := sample()
	d.Sources[0].Warnings = []string{"original note"}
	if err := s.Import(d); err != nil {
		t.Fatal(err)
	}
	d.Sources[0].Warnings = []string{"reviewed note", "original note"}
	if err := s.Import(d); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(loaded.Sources[0].Warnings, ";"); got != "original note;reviewed note" {
		t.Fatalf("source warning enrichment lost or duplicated notes: %s", got)
	}
}

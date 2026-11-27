package analytics

import (
	"bimalens/internal/domain"
	"slices"
	"testing"
)

func market() domain.Dataset {
	d := domain.Dataset{Periods: []domain.Period{{ID: "2082-12", FiscalYear: "2082/83", Month: 12, Label: "Ashar 2083", Granularity: "month"}, {ID: "2083-01", FiscalYear: "2083/84", Month: 1, Label: "Shrawan 2083", Granularity: "month"}}, Sources: []domain.Source{{ID: "old", Scope: "life", Version: 1}, {ID: "new", Scope: "life", Version: 1}}, Insurers: []domain.Insurer{{ID: "a", Name: "Test A", Segment: "life"}, {ID: "b", Name: "Test B", Segment: "life"}}}
	for p, values := range [][]int64{{100, 20, 80}, {120, 30, 90}} {
		for i, v := range values {
			f := domain.Fact{PeriodID: d.Periods[p].ID, SourceID: d.Sources[p].ID, Scope: "life", MetricKey: "gross_premium", Kind: "flow", Unit: "NPR", Value: ptr(v), Quality: "verified"}
			if i > 0 {
				id := d.Insurers[i-1].ID
				f.InsurerID = &id
			}
			d.Facts = append(d.Facts, f)
		}
	}
	return d
}
func TestOverviewAndShareChange(t *testing.T) {
	s := New(market())
	o := s.Overview("2083-01", "life")
	if o.Growth.Value != float64(20) || o.Premium.Value != "120" {
		t.Fatalf("%+v", o)
	}
	r := s.Rank("2083-01", "life", "gross_premium")
	for _, i := range r.Insurers {
		if i.ID == "a" && (i.ShareChange.Value != float64(5) || i.MarketShare.Value != float64(25)) {
			t.Fatalf("%+v", i)
		}
	}
}
func TestGapSuppressesComparison(t *testing.T) {
	d := market()
	d.Periods[1].ID = "2083-03"
	d.Periods[1].Month = 3
	for i := range d.Facts {
		if d.Facts[i].SourceID == "new" {
			d.Facts[i].PeriodID = "2083-03"
		}
	}
	s := New(d)
	if s.Overview("2083-03", "life").Growth.Value != nil {
		t.Fatal("gap compared")
	}
}
func TestRevisionUsesWholeReport(t *testing.T) {
	d := market()
	d.Sources = append(d.Sources, domain.Source{ID: "revised", Scope: "life", Version: 2})
	f := d.Facts[3]
	f.SourceID = "revised"
	f.Value = ptr(130)
	d.Facts = append(d.Facts, f)
	s := New(d)
	o := s.Overview("2083-01", "life")
	if o.Premium.Value != "130" || o.InsurersCount != 0 {
		t.Fatalf("mixed old and revised report %+v", o)
	}
}
func TestMissingTotalSuppressesShare(t *testing.T) {
	d := market()
	d.Facts = append(d.Facts[:3], d.Facts[4:]...)
	r := New(d).Rank("2083-01", "life", "gross_premium")
	for _, i := range r.Insurers {
		if i.MarketShare.Value != nil {
			t.Fatal("partial scope inferred")
		}
	}
}

func TestOverviewCarriesComparisonReportWarnings(t *testing.T) {
	d := market()
	d.Sources[0].Warnings = []string{"Previous report note"}
	o := New(d).Overview("2083-01", "life")
	if !slices.Contains(o.Warnings, "Previous report note") {
		t.Fatalf("growth uses the previous report, so its warning must be shown: %v", o.Warnings)
	}
}

func TestRevisionTieUsesChronologicalRetrievalTime(t *testing.T) {
	d := market()
	d.Sources[1].RetrievedAt = "2026-11-27T09:00:00Z"
	d.Sources = append(d.Sources, domain.Source{ID: "other", Scope: "life", Version: 1, RetrievedAt: "2026-11-27T10:00:00+05:45"})
	other := d.Facts[3]
	other.SourceID = "other"
	other.Value = ptr(999)
	d.Facts = append(d.Facts, other)
	if got := New(d).Overview("2083-01", "life").Premium.Value; got != "120" {
		t.Fatalf("lexical timestamp order selected the earlier source: %v", got)
	}
}

func TestMonthlyTrendPreservesMetricUnit(t *testing.T) {
	d := market()
	for i := range d.Facts {
		d.Facts[i].MetricKey = "policies_issued"
		d.Facts[i].Unit = "count"
	}
	metric := New(d).Trends("policies_issued", "", "", "life").Points[0].Premium
	if metric.Unit != "count" {
		t.Fatalf("wrong monthly trend unit: %v", metric.Unit)
	}
}

func TestOverviewReportsPolicyCountsAndMissingStocks(t *testing.T) {
	d := market()
	for _, metric := range []string{"policies_issued", "active_policies"} {
		f := d.Facts[0]
		f.MetricKey = metric
		f.Unit = "count"
		if metric == "active_policies" {
			f.Kind = "stock"
		}
		d.Facts = append(d.Facts, f)
	}
	s := New(d)
	reported := s.Overview("2082-12", "life")
	if reported.PoliciesIssued.Value != int64(100) || reported.ActivePolicies.Value != int64(100) ||
		reported.PoliciesIssued.Unit != "count" || reported.ActivePolicies.Unit != "count" ||
		!slices.Contains(reported.ActivePolicies.SourceIDs, "old") {
		t.Fatalf("incorrect reported policy counts: %+v", reported)
	}
	missing := s.Overview("2083-01", "life")
	if missing.PoliciesIssued.Status != "unavailable" || missing.ActivePolicies.Status != "unavailable" ||
		missing.PoliciesIssued.Unit != "count" || missing.ActivePolicies.Unit != "count" {
		t.Fatalf("missing count represented incorrectly: %+v", missing)
	}
}

func TestStructureConcentrationAndRenewalMix(t *testing.T) {
	d := market()
	renewal := d.Facts[3] // 2083-01 market total of 120
	renewal.MetricKey = "renewal_premium"
	renewal.Value = ptr(90)
	d.Facts = append(d.Facts, renewal)
	points := New(d).Structure("life").Points
	if len(points) != 2 {
		t.Fatalf("points = %+v", points)
	}
	latest := points[1]
	if latest.HHI.Value != float64(6250) || latest.HHI.SourceIDs[0] != "new" {
		t.Fatalf("HHI from 25%% and 75%% shares should be 6250: %+v", latest.HHI)
	}
	if latest.TopThreeShare.Status != "unavailable" || len(latest.Leaders) != 0 {
		t.Fatalf("top-three share needs three insurers: %+v", latest)
	}
	if latest.RenewalShare.Value != float64(75) || points[0].RenewalShare.Status != "unavailable" {
		t.Fatalf("renewal share should be 90/120 and missing where unreported: %+v / %+v", latest.RenewalShare, points[0].RenewalShare)
	}
}

func TestStructureNeedsEveryInsurerShare(t *testing.T) {
	d := market()
	d.Facts = append(d.Facts[:3], d.Facts[4:]...) // drop the 2083-01 official total
	if hhi := New(d).Structure("life").Points[1].HHI; hhi.Status != "unavailable" {
		t.Fatalf("HHI without an official total: %+v", hhi)
	}
}

func TestProfileTracksRankShareAndGrowth(t *testing.T) {
	s := New(market())
	if s.Profile("missing", "life") != nil || s.Profile("a", "micro_life") != nil {
		t.Fatal("unknown insurer or wrong scope must return nil")
	}
	p := s.Profile("a", "life")
	if p.Name != "Test A" || p.InsurerCount != 2 || len(p.Points) != 2 {
		t.Fatalf("profile = %+v", p)
	}
	latest := p.Points[1]
	if *latest.Rank != 2 || latest.Premium.Value != "30" || latest.MarketShare.Value != float64(25) ||
		latest.ShareChange.Value != float64(5) || latest.Growth.Value != float64(50) {
		t.Fatalf("latest point = %+v", latest)
	}
	if p.Points[0].Growth.Status != "unavailable" {
		t.Fatal("the first imported period has no comparison month")
	}
}

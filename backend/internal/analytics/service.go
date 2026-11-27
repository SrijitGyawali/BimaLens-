package analytics

import (
	"bimalens/internal/domain"
	"fmt"
	"sort"
	"strconv"
	"time"
)

type Service struct {
	Data           domain.Dataset
	selected       map[string]string
	facts          map[string]domain.Fact
	periods        map[string]domain.Period
	sourceWarnings map[string][]string
}

func New(d domain.Dataset) *Service {
	s := &Service{Data: d, selected: map[string]string{}, facts: map[string]domain.Fact{}, periods: map[string]domain.Period{}, sourceWarnings: map[string][]string{}}
	sources := map[string]domain.Source{}
	retrieved := map[string]time.Time{}
	for _, src := range d.Sources {
		sources[src.ID] = src
		retrieved[src.ID], _ = time.Parse(time.RFC3339, src.RetrievedAt)
		s.sourceWarnings[src.ID] = append([]string(nil), src.Warnings...)
	}
	for _, p := range d.Periods {
		s.periods[p.ID] = p
	}
	for _, f := range d.Facts {
		k := f.Scope + "|" + f.PeriodID
		old := sources[s.selected[k]]
		cur := sources[f.SourceID]
		newTime, oldTime := retrieved[cur.ID], retrieved[old.ID]
		if old.ID == "" || cur.Version > old.Version || cur.Version == old.Version && (newTime.After(oldTime) || newTime.Equal(oldTime) && cur.ID > old.ID) {
			s.selected[k] = cur.ID
		}
		if f.Quality == "warning" {
			s.sourceWarnings[f.SourceID] = merge(s.sourceWarnings[f.SourceID], []string{"Source contains flagged values; inspect cell-level provenance."})
		}
	}
	for _, f := range d.Facts {
		if s.selected[f.Scope+"|"+f.PeriodID] == f.SourceID {
			id := ""
			if f.InsurerID != nil {
				id = *f.InsurerID
			}
			s.facts[f.Scope+"|"+f.PeriodID+"|"+id+"|"+f.MetricKey] = f
		}
	}
	return s
}
func (s *Service) Periods(scope string) []domain.Period {
	out := []domain.Period{}
	for _, p := range s.Data.Periods {
		if s.selected[scope+"|"+p.ID] != "" {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Service) Period(id, scope string) *domain.Period {
	if id == "" {
		ps := s.Periods(scope)
		if len(ps) == 0 {
			return nil
		}
		p := ps[len(ps)-1]
		return &p
	}
	if s.selected[scope+"|"+id] == "" {
		return nil
	}
	p := s.periods[id]
	return &p
}
func (s *Service) previous(p *domain.Period, scope string) *domain.Period {
	if p == nil {
		return nil
	}
	var year int
	fmt.Sscanf(p.FiscalYear, "%d/", &year)
	month := p.Month - 1
	if month == 0 {
		year--
		month = 12
	}
	return s.Period(fmt.Sprintf("%d-%02d", year, month), scope)
}
func (s *Service) fact(p *domain.Period, scope, id, metric string) *domain.Fact {
	if p == nil {
		return nil
	}
	f, ok := s.facts[scope+"|"+p.ID+"|"+id+"|"+metric]
	if !ok {
		return nil
	}
	return &f
}
func missing(unit, reason string) domain.Metric {
	return domain.Metric{Value: nil, Unit: unit, Status: "unavailable", Reason: reason, SourceIDs: []string{}}
}
func ids(fs ...*domain.Fact) []string {
	r := []string{}
	seen := map[string]bool{}
	for _, f := range fs {
		if f != nil && !seen[f.SourceID] {
			r = append(r, f.SourceID)
			seen[f.SourceID] = true
		}
	}
	return r
}
func amount(f *domain.Fact, metric string) domain.Metric {
	if f == nil {
		return missing(metricUnit(metric), "Not reported in the selected source")
	}
	if f.Value == nil {
		m := missing(f.Unit, "Source cell is missing")
		m.SourceIDs = ids(f)
		return m
	}
	return availableAmount(*f.Value, f.Unit, ids(f))
}

func availableAmount(value int64, unit string, refs []string) domain.Metric {
	var result any = value
	if unit == "NPR" {
		result = strconv.FormatInt(value, 10)
	}
	return domain.Metric{Value: result, Unit: unit, Status: "available", SourceIDs: refs}
}
func ratio(v *float64, unit, reason string, refs []string) domain.Metric {
	if v == nil {
		m := missing(unit, reason)
		m.SourceIDs = refs
		return m
	}
	return domain.Metric{Value: *v, Unit: unit, Status: "available", SourceIDs: refs}
}
func value(f *domain.Fact) *int64 {
	if f == nil {
		return nil
	}
	return f.Value
}
func compatible(a, b *domain.Fact) bool {
	return a != nil && b != nil && a.Unit == b.Unit && a.Kind == b.Kind && a.MetricKey == b.MetricKey && a.Scope == b.Scope
}
func (s *Service) monthly(p *domain.Period, scope, id, metric string) (*int64, []string) {
	f := s.fact(p, scope, id, metric)
	if f == nil {
		return nil, []string{}
	}
	prev := s.previous(p, scope)
	pf := s.fact(prev, scope, id, metric)
	fy := ""
	month := 0
	if prev != nil && compatible(f, pf) {
		fy = prev.FiscalYear
		month = prev.Month
	} else {
		pf = nil
	}
	v := MonthlyFlow(f.Value, value(pf), f.Kind, p.FiscalYear, fy, p.Month, month)
	refs := ids(f)
	if f.Kind == "cumulative_flow" && p.Month > 1 {
		refs = ids(f, pf)
	}
	return v, refs
}
func (s *Service) monthlyMetric(p *domain.Period, scope, id, metric string) domain.Metric {
	unit := metricUnit(metric)
	v, refs := s.monthly(p, scope, id, metric)
	if v == nil {
		m := missing(unit, "Monthly flow requires a reported flow or consecutive comparable FY-to-date values")
		m.SourceIDs = refs
		return m
	}
	return availableAmount(*v, unit, refs)
}

func metricUnit(metric string) string {
	switch metric {
	case "policies_issued", "active_policies":
		return "count"
	default:
		return "NPR"
	}
}
func merge(a, b []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, list := range [][]string{a, b} {
		for _, x := range list {
			if !seen[x] {
				out = append(out, x)
				seen[x] = true
			}
		}
	}
	return out
}
func (s *Service) growth(p *domain.Period, scope, id, metric string) domain.Metric {
	prev := s.previous(p, scope)
	a := s.fact(p, scope, id, metric)
	b := s.fact(prev, scope, id, metric)
	cur, ci := s.monthly(p, scope, id, metric)
	old, oi := s.monthly(prev, scope, id, metric)
	var g *float64
	if compatible(a, b) {
		g = Growth(cur, old)
	}
	return ratio(g, "%", "Comparable adjacent monthly flows with a positive baseline are required", merge(ci, oi))
}
func (s *Service) warnings(p *domain.Period, scope string) []string {
	if p == nil {
		return []string{"No verified reports imported for this scope."}
	}
	return s.warningsForSources([]string{s.selected[scope+"|"+p.ID]})
}

func (s *Service) warningsForSources(refs []string) []string {
	out := []string{}
	for _, ref := range refs {
		out = merge(out, s.sourceWarnings[ref])
	}
	return out
}

func (s *Service) flowWarnings(p *domain.Period, scope, id, metric string, flow domain.Metric) []string {
	out := s.warningsForSources(flow.SourceIDs)
	f := s.fact(p, scope, id, metric)
	if f == nil || f.Kind != "cumulative_flow" || p.Month == 1 || flow.Status != "available" {
		return out
	}
	// A derived negative flow can come from two individually nonnegative source cells.
	v, _ := s.monthly(p, scope, id, metric)
	if v != nil && *v < 0 {
		out = append(out, "Derived monthly flow is negative; the cumulative source may have been revised.")
	}
	return out
}

type Overview struct {
	Period           *domain.Period `json:"period"`
	Premium          domain.Metric  `json:"premium"`
	MonthlyPremium   domain.Metric  `json:"monthly_premium"`
	PoliciesIssued   domain.Metric  `json:"policies_issued"`
	ActivePolicies   domain.Metric  `json:"active_policies"`
	Growth           domain.Metric  `json:"growth"`
	InsurersCount    int            `json:"insurers_count"`
	SourcesCount     int            `json:"sources_count"`
	ComparisonPeriod *domain.Period `json:"comparison_period"`
	Kind             string         `json:"measurement_kind"`
	Brief            string         `json:"brief"`
	Warnings         []string       `json:"warnings"`
}

func (s *Service) Overview(id, scope string) Overview {
	p := s.Period(id, scope)
	f := s.fact(p, scope, "", "gross_premium")
	o := Overview{
		Period: p, Premium: amount(f, "gross_premium"),
		MonthlyPremium: s.monthlyMetric(p, scope, "", "gross_premium"),
		PoliciesIssued: amount(s.fact(p, scope, "", "policies_issued"), "policies_issued"),
		ActivePolicies: amount(s.fact(p, scope, "", "active_policies"), "active_policies"),
		Growth:         s.growth(p, scope, "", "gross_premium"), ComparisonPeriod: s.previous(p, scope),
		Warnings: s.warnings(p, scope), Brief: "No verified premium figure is available for this selection.",
	}
	o.Warnings = merge(o.Warnings, s.flowWarnings(p, scope, "", "gross_premium", o.MonthlyPremium))
	previousFlow := s.monthlyMetric(o.ComparisonPeriod, scope, "", "gross_premium")
	o.Warnings = merge(o.Warnings, s.flowWarnings(o.ComparisonPeriod, scope, "", "gross_premium", previousFlow))
	if f != nil {
		o.Kind = f.Kind
		o.SourcesCount = 1
	}
	for _, i := range s.Data.Insurers {
		if s.fact(p, scope, i.ID, "gross_premium") != nil {
			o.InsurersCount++
		}
	}
	if o.Premium.Value != nil {
		o.Brief = fmt.Sprintf("%s: reported premium is NPR %s across %d reported insurers. Figures describe the selected report scope.", p.Label, o.Premium.Value, o.InsurersCount)
		if o.Growth.Value != nil {
			o.Brief += fmt.Sprintf(" Monthly premium changed by %.2f%% from %s. This is a numerical comparison, not a causal explanation.", o.Growth.Value, o.ComparisonPeriod.Label)
		}
	}
	return o
}

type InsurerRow struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Premium     domain.Metric `json:"premium"`
	MarketShare domain.Metric `json:"market_share"`
	Growth      domain.Metric `json:"growth"`
	ShareChange domain.Metric `json:"share_change"`
}
type Ranking struct {
	Period   *domain.Period `json:"period"`
	Insurers []InsurerRow   `json:"insurers"`
	Warnings []string       `json:"warnings"`
}

func (s *Service) Rank(id, scope, metric string) Ranking {
	p := s.Period(id, scope)
	prev := s.previous(p, scope)
	total := s.fact(p, scope, "", metric)
	oldTotal := s.fact(prev, scope, "", metric)
	r := Ranking{Period: p, Insurers: []InsurerRow{}, Warnings: s.warnings(p, scope)}
	for _, i := range s.Data.Insurers {
		if i.Segment != scope {
			continue
		}
		f := s.fact(p, scope, i.ID, metric)
		if f == nil {
			continue
		}
		old := s.fact(prev, scope, i.ID, metric)
		var sh, oldSh, delta *float64
		if compatible(f, total) {
			sh = Share(value(f), value(total))
		}
		if compatible(old, oldTotal) && compatible(f, old) && (f.Kind != "cumulative_flow" || p.FiscalYear == prev.FiscalYear) {
			oldSh = Share(value(old), value(oldTotal))
		}
		if sh != nil && oldSh != nil {
			v := *sh - *oldSh
			delta = &v
		}
		growth := s.growth(p, scope, i.ID, metric)
		r.Warnings = merge(r.Warnings, s.warningsForSources(merge(growth.SourceIDs, ids(f, total, old, oldTotal))))
		for _, period := range []*domain.Period{p, prev} {
			flow := s.monthlyMetric(period, scope, i.ID, metric)
			r.Warnings = merge(r.Warnings, s.flowWarnings(period, scope, i.ID, metric, flow))
		}
		r.Insurers = append(r.Insurers, InsurerRow{ID: i.ID, Name: i.Name, Premium: amount(f, metric), MarketShare: ratio(sh, "%", "Comparable official scope total is required", ids(f, total)), Growth: growth, ShareChange: ratio(delta, "pp", "Consecutive comparable shares are required", ids(f, total, old, oldTotal))})
	}
	sort.SliceStable(r.Insurers, func(i, j int) bool {
		a, _ := strconv.ParseInt(fmt.Sprint(r.Insurers[i].Premium.Value), 10, 64)
		b, _ := strconv.ParseInt(fmt.Sprint(r.Insurers[j].Premium.Value), 10, 64)
		return a > b
	})
	return r
}

type Point struct {
	Period         domain.Period `json:"period"`
	Premium        domain.Metric `json:"premium"`
	MonthlyPremium domain.Metric `json:"monthly_premium"`
}
type Trends struct {
	Metric   string   `json:"metric"`
	Points   []Point  `json:"points"`
	Warnings []string `json:"warnings"`
}

func (s *Service) Trends(metric, from, to, scope string) Trends {
	r := Trends{Metric: metric, Points: []Point{}, Warnings: []string{}}
	for _, p := range s.Periods(scope) {
		if from != "" && p.ID < from || to != "" && p.ID > to {
			continue
		}
		premium := amount(s.fact(&p, scope, "", metric), metric)
		flow := s.monthlyMetric(&p, scope, "", metric)
		r.Points = append(r.Points, Point{p, premium, flow})
		r.Warnings = merge(r.Warnings, s.warningsForSources(premium.SourceIDs))
		r.Warnings = merge(r.Warnings, s.flowWarnings(&p, scope, "", metric, flow))
	}
	return r
}

type Change struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Previous    domain.Metric `json:"previous"`
	Current     domain.Metric `json:"current"`
	Growth      domain.Metric `json:"growth"`
	ShareChange domain.Metric `json:"share_change"`
	Flagged     bool          `json:"flagged"`
}
type Changes struct {
	Period           *domain.Period `json:"period"`
	ComparisonPeriod *domain.Period `json:"comparison_period"`
	Changes          []Change       `json:"changes"`
	Threshold        float64        `json:"threshold"`
	Warnings         []string       `json:"warnings"`
}

func (s *Service) Changes(id, scope string, threshold float64) Changes {
	r := s.Rank(id, scope, "gross_premium")
	prev := s.previous(r.Period, scope)
	out := Changes{Period: r.Period, ComparisonPeriod: prev, Changes: []Change{}, Threshold: threshold, Warnings: r.Warnings}
	for _, i := range r.Insurers {
		flag := false
		if g, ok := i.Growth.Value.(float64); ok {
			flag = g >= threshold || g <= -threshold
		}
		out.Changes = append(out.Changes, Change{i.ID, i.Name, s.monthlyMetric(prev, scope, i.ID, "gross_premium"), s.monthlyMetric(r.Period, scope, i.ID, "gross_premium"), i.Growth, i.ShareChange, flag})
	}
	sort.SliceStable(out.Changes, func(i, j int) bool {
		a, _ := out.Changes[i].ShareChange.Value.(float64)
		b, _ := out.Changes[j].ShareChange.Value.(float64)
		return a > b
	})
	return out
}

type SourceDetail struct {
	Source   domain.Source `json:"source"`
	Facts    []domain.Fact `json:"facts"`
	Warnings []string      `json:"warnings"`
}

func (s *Service) Source(id string) *SourceDetail {
	for _, src := range s.Data.Sources {
		if src.ID == id {
			r := &SourceDetail{Source: src, Facts: []domain.Fact{}, Warnings: src.Warnings}
			for _, f := range s.Data.Facts {
				if f.SourceID == id {
					r.Facts = append(r.Facts, f)
				}
			}
			return r
		}
	}
	return nil
}
func (s *Service) Status(scope string, agentEnabled bool) map[string]any {
	sources := []domain.Source{}
	count := 0
	for _, src := range s.Data.Sources {
		if src.Scope == scope {
			sources = append(sources, src)
		}
	}
	for _, f := range s.Data.Facts {
		if f.Scope == scope {
			count++
		}
	}
	p := s.Period("", scope)
	return map[string]any{"mode": "real", "sources": sources, "periods_count": len(s.Periods(scope)), "facts_count": count, "latest_period": p, "agent_enabled": agentEnabled, "warnings": s.warnings(p, scope)}
}

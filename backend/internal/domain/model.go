package domain

type Period struct {
	ID          string `json:"id"`
	FiscalYear  string `json:"fiscal_year_bs"`
	Month       int    `json:"month_bs"`
	Label       string `json:"original_label"`
	Granularity string `json:"granularity"`
}
type Source struct {
	ID            string   `json:"id"`
	URL           string   `json:"source_url"`
	Title         string   `json:"report_title"`
	RetrievedAt   string   `json:"retrieved_at"`
	SHA256        string   `json:"sha256"`
	Filename      string   `json:"filename"`
	Scope         string   `json:"scope"`
	Version       int      `json:"version"`
	ParserVersion string   `json:"parser_version"`
	Warnings      []string `json:"warnings"`
}
type Insurer struct {
	ID      string `json:"id"`
	Name    string `json:"canonical_name"`
	Segment string `json:"segment"`
}
type Fact struct {
	InsurerID *string `json:"insurer_id"`
	PeriodID  string  `json:"period_id"`
	MetricKey string  `json:"metric_key"`
	Value     *int64  `json:"value"`
	Unit      string  `json:"unit"`
	Kind      string  `json:"measurement_kind"`
	SourceID  string  `json:"source_id"`
	Sheet     string  `json:"sheet_or_page"`
	Cell      string  `json:"cell_or_row"`
	RawValue  string  `json:"raw_value"`
	RawUnit   string  `json:"raw_unit"`
	Quality   string  `json:"quality_status"`
	Scope     string  `json:"scope"`
}
type Dataset struct {
	SchemaVersion int       `json:"schema_version"`
	Sources       []Source  `json:"sources"`
	Periods       []Period  `json:"periods"`
	Insurers      []Insurer `json:"insurers"`
	Facts         []Fact    `json:"facts"`
}
type Metric struct {
	Value     any      `json:"value"`
	Unit      string   `json:"unit"`
	Status    string   `json:"status"`
	Reason    string   `json:"reason,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

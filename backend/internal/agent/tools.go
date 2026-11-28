package agent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"bimalens/internal/analytics"
	"bimalens/internal/domain"
)

const maxTrendPoints = 24

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type toolDefinition struct {
	Type     string       `json:"type"`
	Function toolFunction `json:"function"`
}
type toolFunction struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Parameters  toolSchema `json:"parameters"`
}
type toolSchema struct {
	Type                 string               `json:"type"`
	Properties           map[string]toolField `json:"properties"`
	Required             []string             `json:"required,omitempty"`
	AdditionalProperties bool                 `json:"additionalProperties"`
}
type toolField struct {
	Type        any        `json:"type"`
	Description string     `json:"description,omitempty"`
	Enum        []any      `json:"enum,omitempty"`
	Items       *toolField `json:"items,omitempty"`
}

// submitTool ends the conversation: its arguments are the final answer, {"claim_ids": [...]}.
const submitTool = "submit_answer"

// Optional fields accept null, which some models send to mean "use the default"; it is treated as omitted.
var optional = []string{"string", "null"}
var periodField = toolField{Type: optional, Description: "Fiscal month in YYYY-MM format. Omit for the selected period."}
var premiumField = toolField{Type: optional, Description: "Premium metric. Defaults to gross_premium.", Enum: []any{"gross_premium", "first_year_premium", "renewal_premium", nil}}

var availableTools = []toolDefinition{
	defineTool("get_market_overview", "Reported market gross premium and comparable monthly growth.", map[string]toolField{"period": periodField}),
	defineTool("get_market_trends", "Historical reported monthly market premiums, up to the most recent 24 matching periods.", map[string]toolField{"from": periodField, "to": periodField, "metric": premiumField}),
	defineTool("compare_insurers", "Compare insurers by reported premium, share, growth and share change.", map[string]toolField{"period": periodField, "metric": premiumField}),
	defineTool("get_market_changes", "Comparable changes in monthly premiums and reported market shares.", map[string]toolField{"period": periodField}),
	defineTool("get_market_structure", "Market concentration (HHI, top-three share) and renewal share of premium for each imported period.", map[string]toolField{}),
	defineTool("get_insurer_profile", "One insurer's premium, rank, market share, growth and renewal share across imported periods.", map[string]toolField{"insurer_id": {Type: "string", Description: "Insurer ID from compare_insurers, e.g. nepal-life."}}, "insurer_id"),
	defineTool("get_source", "Look up provenance for an imported source ID in the selected scope.", map[string]toolField{"source_id": {Type: "string", Description: "Imported source ID."}}, "source_id"),
	defineTool(submitTool, "Submit the final answer: up to eight relevant claim IDs returned by the data tools, or an empty list if they do not support the question.",
		map[string]toolField{"claim_ids": {Type: "array", Items: &toolField{Type: "string"}}}, "claim_ids"),
}

func defineTool(name, description string, properties map[string]toolField, required ...string) toolDefinition {
	return toolDefinition{Type: "function", Function: toolFunction{
		Name: name, Description: description,
		Parameters: toolSchema{Type: "object", Properties: properties, Required: required},
	}}
}

type claim struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	SourceIDs []string `json:"source_ids"`
}
type toolResult struct {
	Data     any      `json:"data"`
	Claims   []claim  `json:"claims"`
	Warnings []string `json:"warnings"`
}

func parseTool(call functionCall) (map[string]string, error) {
	var schema *toolSchema
	for _, tool := range availableTools {
		if tool.Function.Name == call.Name {
			schema = &tool.Function.Parameters
			break
		}
	}
	if schema == nil || len(call.Arguments) > 1024 {
		return nil, errInvalidTool
	}
	fields, err := readObject(call.Arguments)
	if err != nil {
		return nil, errInvalidTool
	}
	args := map[string]string{}
	for key, raw := range fields {
		field, allowed := schema.Properties[key]
		var value *string
		if !allowed || json.Unmarshal(raw, &value) != nil {
			return nil, errInvalidTool
		}
		if value == nil {
			if slices.Contains(schema.Required, key) {
				return nil, errInvalidTool
			}
			continue
		}
		if key == "metric" {
			if !slices.Contains(field.Enum, any(*value)) {
				return nil, errInvalidTool
			}
			args[key] = *value
			continue
		}
		pattern := periodPattern
		if key == "source_id" || key == "insurer_id" {
			pattern = idPattern
		}
		if !pattern.MatchString(*value) {
			return nil, errInvalidTool
		}
		args[key] = *value
	}
	for _, key := range schema.Required {
		if args[key] == "" {
			return nil, errInvalidTool
		}
	}
	if args["to"] != "" && args["from"] > args["to"] {
		return nil, errInvalidTool
	}
	return args, nil
}

func runTool(s *analytics.Service, call functionCall, period, scope string, threshold float64, catalog map[string]claim) (toolResult, error) {
	result := toolResult{Claims: []claim{}, Warnings: []string{}}
	args, err := parseTool(call)
	if err != nil {
		return result, err
	}
	if args["period"] != "" {
		period = args["period"]
	}
	premiumKey := args["metric"]
	if premiumKey == "" {
		premiumKey = "gross_premium"
	}
	premiumName := map[string]string{"gross_premium": "gross premium", "first_year_premium": "first premium", "renewal_premium": "renewal premium"}[premiumKey]
	add := func(line string, ids []string) {
		if len(ids) == 0 {
			return
		}
		entry := claim{ID: fmt.Sprintf("c%d", len(catalog)+1), Text: line, SourceIDs: ids}
		catalog[entry.ID] = entry
		result.Claims = append(result.Claims, entry)
	}
	metric := func(label, description string, m domain.Metric) {
		if m.Status == "available" {
			add(fmt.Sprintf("%s %s was %s.", label, description, formatValue(m)), m.SourceIDs)
		}
	}

	switch call.Name {
	case "get_market_overview":
		overview := s.Overview(period, scope)
		result.Data, result.Warnings = overview, overview.Warnings
		if overview.Period != nil {
			label := periodLabel(overview.Period) + " " + marketLabel(scope)
			metric(label, "monthly gross premium", overview.Premium)
			if overview.ComparisonPeriod != nil && overview.Growth.Status == "available" {
				add(fmt.Sprintf("%s monthly gross premium changed by %s from %s.", label, formatValue(overview.Growth), periodLabel(overview.ComparisonPeriod)), overview.Growth.SourceIDs)
			}
		}
	case "get_market_trends":
		trends := s.Trends(premiumKey, args["from"], args["to"], scope)
		if len(trends.Points) > maxTrendPoints {
			trends.Points = trends.Points[len(trends.Points)-maxTrendPoints:]
			trends.Warnings = append(trends.Warnings, "Trend data is limited to the latest 24 matching periods.")
		}
		result.Data, result.Warnings = trends, trends.Warnings
		for _, point := range trends.Points {
			label := periodLabel(&point.Period) + " " + marketLabel(scope)
			metric(label, "monthly "+premiumName, point.Premium)
		}
	case "compare_insurers":
		ranking := s.Rank(period, scope, premiumKey)
		result.Data, result.Warnings = ranking, ranking.Warnings
		for _, row := range ranking.Insurers {
			label := periodLabel(ranking.Period) + " " + row.Name
			metric(label, "reported "+premiumName, row.Premium)
			metric(label, "reported "+premiumName+" share", row.MarketShare)
			metric(label, "monthly "+premiumName+" change from the preceding fiscal month", row.Growth)
			metric(label, "reported "+premiumName+" share change from the preceding fiscal month", row.ShareChange)
		}
		if len(ranking.Insurers) > 0 {
			first := ranking.Insurers[0]
			ids := []string{}
			for _, row := range ranking.Insurers {
				if row.Premium.Status == "available" {
					ids = appendUnique(ids, row.Premium.SourceIDs...)
				}
			}
			if first.Premium.Status == "available" {
				add(fmt.Sprintf("In %s, %s had the highest reported %s among listed %s insurers at %s.", periodLabel(ranking.Period), first.Name, premiumName, marketLabel(scope), formatValue(first.Premium)), ids)
			}
		}
	case "get_market_changes":
		changes := s.Changes(period, scope, threshold)
		result.Data, result.Warnings = changes, changes.Warnings
		var shareGainer, shareLoser []analytics.Change
		var bestGain, worstLoss float64
		shareEvidence, growthEvidence := []string{}, []string{}
		anyFlagged := false
		for _, row := range changes.Changes {
			label := periodLabel(changes.Period) + " " + row.Name
			metric(label, "monthly gross premium", row.Current)
			metric(label, "monthly gross premium change from the preceding fiscal month", row.Growth)
			metric(label, "reported gross premium share change from the preceding fiscal month", row.ShareChange)
			if value, ok := row.ShareChange.Value.(float64); ok {
				shareEvidence = appendUnique(shareEvidence, row.ShareChange.SourceIDs...)
				if value > bestGain {
					bestGain, shareGainer = value, nil
				}
				if value < worstLoss {
					worstLoss, shareLoser = value, nil
				}
				if value > 0 && value == bestGain {
					shareGainer = append(shareGainer, row)
				}
				if value < 0 && value == worstLoss {
					shareLoser = append(shareLoser, row)
				}
			}
			if row.Growth.Status == "available" {
				growthEvidence = appendUnique(growthEvidence, row.Growth.SourceIDs...)
			}
			if row.Flagged {
				anyFlagged = true
				add(fmt.Sprintf("%s met the %g%% monthly gross premium change threshold in %s, changing by %s from %s.", row.Name, changes.Threshold, periodLabel(changes.Period), formatValue(row.Growth), periodLabel(changes.ComparisonPeriod)), row.Growth.SourceIDs)
			}
		}
		if changes.ComparisonPeriod != nil {
			periods := fmt.Sprintf("from %s to %s", periodLabel(changes.ComparisonPeriod), periodLabel(changes.Period))
			addShareMovement(add, shareGainer, "gain", periods, shareEvidence)
			addShareMovement(add, shareLoser, "loss", periods, shareEvidence)
			if !anyFlagged {
				add(fmt.Sprintf("No insurer with comparable monthly gross premium met the %g%% change threshold %s.", changes.Threshold, periods), growthEvidence)
			}
		}
	case "get_market_structure":
		structure := s.Structure(scope)
		result.Data, result.Warnings = structure, structure.Warnings
		for _, point := range structure.Points {
			label := periodLabel(&point.Period) + " " + marketLabel(scope) + " market"
			if point.HHI.Status == "available" {
				add(fmt.Sprintf("%s concentration (HHI of gross premium shares) was %.0f.", label, point.HHI.Value), point.HHI.SourceIDs)
			}
			if point.TopThreeShare.Status == "available" {
				add(fmt.Sprintf("%s top three insurers (%s) held %s of gross premium.", label, strings.Join(point.Leaders, ", "), formatValue(point.TopThreeShare)), point.TopThreeShare.SourceIDs)
			}
			metric(label, "renewal share of gross premium", point.RenewalShare)
		}
	case "get_insurer_profile":
		profile := s.Profile(args["insurer_id"], scope)
		if profile == nil {
			result.Warnings = append(result.Warnings, "The requested insurer is unavailable in the selected scope.")
			break
		}
		result.Data, result.Warnings = profile, profile.Warnings
		for _, point := range profile.Points {
			label := periodLabel(&point.Period) + " " + profile.Name
			if point.Rank != nil && point.Premium.Status == "available" {
				add(fmt.Sprintf("%s ranked %d of %d by gross premium.", label, *point.Rank, profile.InsurerCount), point.Premium.SourceIDs)
			}
			metric(label, "monthly gross premium", point.Premium)
			metric(label, "gross premium share", point.MarketShare)
			metric(label, "monthly gross premium change from the preceding fiscal month", point.Growth)
			metric(label, "renewal share of its gross premium", point.RenewalShare)
		}
	case "get_source":
		source := s.Source(args["source_id"])
		if source == nil || source.Source.Scope != scope {
			result.Warnings = append(result.Warnings, "The requested source is unavailable in the selected scope.")
			break
		}
		// Only send provenance metadata. Raw worksheet text has no role in selecting numeric claims.
		result.Data, result.Warnings = source.Source, source.Warnings
		add(fmt.Sprintf("The imported %s report %q is version %d.", marketLabel(scope), source.Source.Title, source.Source.Version), []string{source.Source.ID})
	}
	return result, nil
}

func addShareMovement(add func(string, []string), rows []analytics.Change, direction, periods string, evidence []string) {
	if len(rows) == 0 {
		return
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.Name)
	}
	add(fmt.Sprintf("%s had the largest reported gross premium share %s among comparable insurers %s, at %s.", strings.Join(names, " and "), direction, periods, formatValue(rows[0].ShareChange)), evidence)
}

func periodLabel(period *domain.Period) string {
	if strings.TrimSpace(period.Label) == "" {
		return period.ID
	}
	return fmt.Sprintf("%s (%s)", period.Label, period.ID)
}

func marketLabel(scope string) string {
	if scope == "micro_life" {
		return "micro-life"
	}
	return "life"
}

func formatValue(metric domain.Metric) string {
	switch metric.Unit {
	case "NPR":
		return "NPR " + analytics.GroupNPR(fmt.Sprint(metric.Value))
	case "%":
		return fmt.Sprintf("%.2f%%", metric.Value)
	case "pp":
		return fmt.Sprintf("%.2f percentage points", metric.Value)
	default:
		return fmt.Sprint(metric.Value)
	}
}

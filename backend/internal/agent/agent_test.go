package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bimalens/internal/analytics"
	"bimalens/internal/domain"
)

func sample() *analytics.Service {
	premium := int64(12345)
	return analytics.New(domain.Dataset{
		Sources: []domain.Source{{ID: "source-1", Scope: "life", Version: 1}},
		Periods: []domain.Period{{ID: "2083-01", FiscalYear: "2083/84", Month: 1, Label: "Shrawan"}},
		Facts:   []domain.Fact{{PeriodID: "2083-01", MetricKey: "gross_premium", Value: &premium, Unit: "NPR", Kind: "flow", SourceID: "source-1", Scope: "life"}},
	})
}

func TestWithoutKeyReturnsVerifiedOverview(t *testing.T) {
	a := New(Config{})
	result, err := a.Ask(context.Background(), sample(), "What is the premium?", "", "life")
	if err != nil || a.Enabled() || result.Mode != "deterministic" || !strings.Contains(result.Answer, "12,345") || !strings.Contains(result.Answer, "disabled") || len(result.SourceIDs) != 1 || result.SourceIDs[0] != "source-1" {
		t.Fatalf("response = %+v, error = %v", result, err)
	}
}

func TestUnsupportedQuestionReturnsRefusal(t *testing.T) {
	for _, question := range []string{"Why did premium grow?", "Forecast next month", "Which stock should I buy?"} {
		result, err := New(Config{}).Ask(context.Background(), sample(), question, "", "life")
		if err != nil || len(result.SourceIDs) != 0 || strings.Contains(result.Answer, "12,345") {
			t.Fatalf("%q: response = %+v, error = %v", question, result, err)
		}
	}
}

type providerTransport func(*http.Request) (*http.Response, error)

func (send providerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return send(r)
}

func TestAnalystToolCycle(t *testing.T) {
	for _, tc := range []struct {
		name, args, final string
		wantError         bool
		wantRequests      int
	}{
		{"valid", "{}", `{"claim_ids":["c1"]}`, false, 2},
		{"fenced json", "{}", "```json\n{\"claim_ids\":[\"c1\"]}\n```", false, 2},
		{"invented claim", "{}", `{"claim_ids":["c999"]}`, true, 3},
		{"invented source", "{}", `{"claim_ids":["c1"],"source_ids":["invented"]}`, true, 3},
		// Failed answers are retried once, so a rejected cycle makes one more provider request.
		{"invalid arguments", `{"query":"SELECT 1"}`, "", true, 2},
		{"null argument", `{"period":null}`, `{"claim_ids":["c1"]}`, false, 2},
		{"duplicate argument", `{"period":"","period":"2083-01"}`, "", true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			a := New(Config{APIKey: "test", Model: "test", BaseURL: "https://provider.example/v1"})
			a.client.Transport = providerTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test" {
					return nil, fmt.Errorf("unexpected provider request")
				}
				w := httptest.NewRecorder()
				requests++
				if requests == 1 {
					fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"1","type":"function","function":{"name":"get_market_overview","arguments":%q}}]}}]}`, tc.args)
					return w.Result(), nil
				}
				fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%q}}]}`, tc.final)
				return w.Result(), nil
			})

			result, err := a.Ask(context.Background(), sample(), "What is the premium?", "", "life")
			if (err != nil) != tc.wantError || requests != tc.wantRequests {
				t.Fatalf("response = %+v, error = %v, requests = %d", result, err, requests)
			}
			if !tc.wantError && (result.Mode != "ai" || !strings.Contains(result.Answer, "12,345") || len(result.SourceIDs) != 1 || result.SourceIDs[0] != "source-1" ||
				len(result.ToolsUsed) != 1 || result.ToolsUsed[0] != "get_market_overview") {
				t.Fatalf("response = %+v", result)
			}
		})
	}
}

func TestChangeClaimsIncludeRankingAndFlagEvidence(t *testing.T) {
	first, second := "aaa", "bbb"
	jan, feb := "2083-01", "2083-02"
	data := domain.Dataset{
		Sources:  []domain.Source{{ID: "one", Scope: "life"}, {ID: "two", Scope: "life"}},
		Periods:  []domain.Period{{ID: jan, FiscalYear: "2083/84", Month: 1}, {ID: feb, FiscalYear: "2083/84", Month: 2}},
		Insurers: []domain.Insurer{{ID: first, Name: "First Insurer", Segment: "life"}, {ID: second, Name: "Second Insurer", Segment: "life"}},
	}
	for _, input := range []struct {
		insurer        *string
		period, source string
		value          int64
	}{
		{nil, jan, "one", 100}, {&first, jan, "one", 20}, {&second, jan, "one", 80},
		{nil, feb, "two", 100}, {&first, feb, "two", 40}, {&second, feb, "two", 60},
	} {
		data.Facts = append(data.Facts, domain.Fact{InsurerID: input.insurer, PeriodID: input.period, MetricKey: "gross_premium",
			Value: &input.value, Unit: "NPR", Kind: "flow", SourceID: input.source, Scope: "life"})
	}
	result, err := runTool(analytics.New(data), functionCall{Name: "get_market_changes", Arguments: "{}"}, feb, "life", 50, map[string]claim{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"First Insurer had the largest reported gross premium share gain", "Second Insurer had the largest reported gross premium share loss", "First Insurer met the 50% monthly gross premium change threshold"} {
		found := false
		for _, approved := range result.Claims {
			if strings.Contains(approved.Text, want) && len(approved.SourceIDs) == 2 {
				found = true
			}
		}
		if !found {
			t.Errorf("claim missing with comparison evidence: %s", want)
		}
	}
}

func TestAcceptsOnlyKnownPremiumMetrics(t *testing.T) {
	for _, name := range []string{"compare_insurers", "get_market_trends"} {
		for _, metric := range []string{"first_year_premium", "renewal_premium", "policies_issued", "SELECT 1"} {
			_, err := parseTool(functionCall{Name: name, Arguments: fmt.Sprintf(`{"metric":%q}`, metric)})
			supported := metric == "first_year_premium" || metric == "renewal_premium"
			if (err == nil) != supported {
				t.Errorf("%s with %s: error = %v", name, metric, err)
			}
		}
	}
}

func TestStructureAndProfileTools(t *testing.T) {
	data := domain.Dataset{
		Sources:  []domain.Source{{ID: "one", Scope: "life"}},
		Periods:  []domain.Period{{ID: "2083-01", FiscalYear: "2083/84", Month: 1, Label: "Shrawan 2083"}},
		Insurers: []domain.Insurer{{ID: "a", Name: "Alpha Life", Segment: "life"}, {ID: "b", Name: "Beta Life", Segment: "life"}},
	}
	a, b := "a", "b"
	for _, input := range []struct {
		insurer *string
		value   int64
	}{{nil, 100}, {&a, 60}, {&b, 40}} {
		data.Facts = append(data.Facts, domain.Fact{InsurerID: input.insurer, PeriodID: "2083-01", MetricKey: "gross_premium",
			Value: &input.value, Unit: "NPR", Kind: "flow", SourceID: "one", Scope: "life"})
	}
	s := analytics.New(data)
	catalog := map[string]claim{}
	structure, err := runTool(s, functionCall{Name: "get_market_structure", Arguments: "{}"}, "", "life", 25, catalog)
	if err != nil || len(structure.Claims) == 0 || !strings.Contains(structure.Claims[0].Text, "HHI of gross premium shares) was 5200") {
		t.Fatalf("structure claims = %+v, error = %v", structure.Claims, err)
	}
	profile, err := runTool(s, functionCall{Name: "get_insurer_profile", Arguments: `{"insurer_id":"b"}`}, "", "life", 25, catalog)
	if err != nil || !strings.Contains(profile.Claims[0].Text, "Beta Life ranked 2 of 2") {
		t.Fatalf("profile claims = %+v, error = %v", profile.Claims, err)
	}
	if _, err := runTool(s, functionCall{Name: "get_insurer_profile", Arguments: `{}`}, "", "life", 25, catalog); err == nil {
		t.Fatal("insurer_id is required")
	}
	if _, err := runTool(s, functionCall{Name: "get_insurer_profile", Arguments: `{"insurer_id":"x; DROP"}`}, "", "life", 25, catalog); err == nil {
		t.Fatal("insurer_id must be a plain slug")
	}
}

func TestFinalAnswerInsideProse(t *testing.T) {
	if got := extractObject("Here are the claims: {\"claim_ids\":[\"c1\"]} Thanks."); got != `{"claim_ids":["c1"]}` {
		t.Fatalf("extractObject = %q", got)
	}
}

func TestSubmitAnswerToolAndRateLimit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		second  func(w *httptest.ResponseRecorder)
		wantErr error
	}{
		{"submit tool", func(w *httptest.ResponseRecorder) {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"2","type":"function","function":{"name":"submit_answer","arguments":"{\"claim_ids\":[\"c1\"]}"}}]}}]}`)
		}, nil},
		{"rate limited", func(w *httptest.ResponseRecorder) {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"Rate limit reached"}}`)
		}, ErrBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			a := New(Config{APIKey: "test", Model: "test", BaseURL: "https://provider.example/v1"})
			a.client.Transport = providerTransport(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				requests++
				if requests == 1 {
					fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"1","type":"function","function":{"name":"get_market_overview","arguments":"{}"}}]}}]}`)
				} else {
					tc.second(w)
				}
				return w.Result(), nil
			})
			result, err := a.Ask(context.Background(), sample(), "What is the premium?", "", "life")
			if tc.wantErr != nil {
				// A rate limit is not retried.
				if !errors.Is(err, tc.wantErr) || requests != 2 {
					t.Fatalf("error = %v, requests = %d", err, requests)
				}
				return
			}
			if err != nil || !strings.Contains(result.Answer, "12,345") || len(result.SourceIDs) != 1 {
				t.Fatalf("response = %+v, error = %v", result, err)
			}
		})
	}
}

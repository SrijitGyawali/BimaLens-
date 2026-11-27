package api

import (
	"bimalens/internal/analytics"
	"bimalens/internal/domain"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutesAndValidation(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25)
	for _, tc := range []struct {
		path string
		want int
	}{{"/api/v1/health", 200}, {"/api/v1/periods", 200}, {"/api/v1/market/overview", 200}, {"/api/v1/insurers", 200}, {"/api/v1/market/trends", 200}, {"/api/v1/data/status", 200}, {"/api/v1/market/changes", 200}, {"/api/v1/market/overview?period=bogus", 400}, {"/api/v1/market/overview?period=2083-01", 404}, {"/api/v1/market/overview?scope=other", 400}, {"/api/v1/market/trends?metric=profit", 400}, {"/api/v1/market/trends?from=2083-03&to=2083-01", 400}, {"/api/v1/sources/missing", 404}, {"/api/v1/market/structure", 200}, {"/api/v1/insurers/unknown", 404}, {"/api/v1/insurers/unknown?scope=other", 400}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s: got %d body %s", tc.path, w.Code, w.Body.String())
		}
	}
}
func TestRejectsForeignOrigin(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/agent/ask", strings.NewReader(`{"question":"brief"}`))
	req.Header.Set("Origin", "https://evil.invalid")
	r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestInvalidJSONAndUnknownFields(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25)
	for _, body := range []string{`{`, `{"question":""}`, `{"question":"brief","sql":"drop"}`, `{"question":"brief"} {}`} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/agent/ask", strings.NewReader(body)))
		if w.Code != 400 {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
}

package api

import (
	"bimalens/internal/agent"
	"bimalens/internal/analytics"
	"bimalens/internal/domain"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoutesAndValidation(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25, "")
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
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25, "")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/agent/ask", strings.NewReader(`{"question":"brief"}`))
	req.Header.Set("Origin", "https://evil.invalid")
	r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestInvalidJSONAndUnknownFields(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25, "")
	for _, body := range []string{`{`, `{"question":""}`, `{"question":"brief","sql":"drop"}`, `{"question":"brief"} {}`} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/agent/ask", strings.NewReader(body)))
		if w.Code != 400 {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
}

func TestServesFrontendWithoutLeavingStaticDir(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "assets"), 0755)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0644)
	os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0644)
	os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.txt"), []byte("secret"), 0644)
	r := New(analytics.New(domain.Dataset{}), nil, "http://localhost:5173", 25, dir)
	for _, tc := range []struct{ path, want string }{
		{"/", "app"}, {"/assets/app.js", "console.log"}, {"/anything", "app"}, {"/api/v1/missing", "not_found"},
		{"/../secret.txt", ""}, {"/assets/../../secret.txt", ""}, {"/%2e%2e/secret.txt", ""}, // traversal: never the secret
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: %d %q", tc.path, w.Code, w.Body.String())
		}
	}
}
func TestAllowsSameOriginAndRateLimitsAnalyst(t *testing.T) {
	r := New(analytics.New(domain.Dataset{}), agent.New(agent.Config{}), "http://localhost:5173", 25, "")
	ask := func(origin string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "https://bimalens.example/api/v1/agent/ask", strings.NewReader(`{"question":"brief"}`))
		req.Header.Set("Origin", origin)
		r.ServeHTTP(w, req)
		return w.Code
	}
	if code := ask("https://bimalens.example"); code != 200 {
		t.Fatalf("same-origin request rejected: %d", code)
	}
	if code := ask("https://evil.example"); code != 403 {
		t.Fatalf("foreign origin accepted: %d", code)
	}
	for i := 0; i < 29; i++ {
		ask("https://bimalens.example")
	}
	if code := ask("https://bimalens.example"); code != 429 {
		t.Fatalf("31st analyst request in a minute should be limited: %d", code)
	}
}

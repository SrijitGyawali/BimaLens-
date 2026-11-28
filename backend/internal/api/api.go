package api

import (
	"bimalens/internal/agent"
	"bimalens/internal/analytics"
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var periodPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

// limiter allows at most max requests per minute across all callers.
type limiter struct {
	mu     sync.Mutex
	window time.Time
	count  int
	max    int
}

func (l *limiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.window) >= time.Minute {
		l.window, l.count = now, 0
	}
	if l.count >= l.max {
		return false
	}
	l.count++
	return true
}

// sameOrigin reports whether the browser's Origin header names the host that served this request.
func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, host)
}

// New builds the HTTP handler. When staticDir is set, it also serves the built frontend from that folder.
func New(s *analytics.Service, a *agent.Agent, origin string, threshold float64, staticDir string) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	asks := &limiter{max: 30}
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Cache-Control", "no-store")
		}
		incoming := c.GetHeader("Origin")
		if incoming != "" && incoming != origin && !sameOrigin(incoming, c.Request.Host) {
			fail(c, 403, "origin_not_allowed", "This origin is not allowed.")
			return
		}
		if incoming == origin {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		if c.Request.Method == "OPTIONS" {
			c.Status(204)
			c.Abort()
			return
		}
		c.Next()
	})
	v := r.Group("/api/v1")
	v.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	selection := func(c *gin.Context) (string, string, bool) {
		p := c.Query("period")
		scope := c.DefaultQuery("scope", "life")
		if scope != "life" && scope != "micro_life" {
			fail(c, 400, "invalid_scope", "Scope must be life or micro_life.")
			return "", "", false
		}
		if p != "" && !periodPattern.MatchString(p) {
			fail(c, 400, "invalid_period", "Period must be a fiscal-year month such as 2083-01.")
			return "", "", false
		}
		if p != "" && s.Period(p, scope) == nil {
			fail(c, 404, "period_not_found", "No verified report is available for this period and scope.")
			return "", "", false
		}
		return p, scope, true
	}
	v.GET("/periods", func(c *gin.Context) {
		_, scope, ok := selection(c)
		if ok {
			c.JSON(200, gin.H{"periods": s.Periods(scope)})
		}
	})
	v.GET("/market/overview", func(c *gin.Context) {
		p, scope, ok := selection(c)
		if ok {
			c.JSON(200, s.Overview(p, scope))
		}
	})
	v.GET("/insurers", func(c *gin.Context) {
		p, scope, ok := selection(c)
		if ok {
			metric := c.DefaultQuery("metric", "gross_premium")
			if !validMetric(metric) {
				fail(c, 400, "invalid_metric", "Unsupported premium metric.")
				return
			}
			c.JSON(200, s.Rank(p, scope, metric))
		}
	})
	v.GET("/insurers/:id", func(c *gin.Context) {
		_, scope, ok := selection(c)
		if !ok {
			return
		}
		profile := s.Profile(c.Param("id"), scope)
		if profile == nil {
			fail(c, 404, "insurer_not_found", "No insurer with this ID is imported for this scope.")
			return
		}
		c.JSON(200, profile)
	})
	v.GET("/market/structure", func(c *gin.Context) {
		_, scope, ok := selection(c)
		if ok {
			c.JSON(200, s.Structure(scope))
		}
	})
	v.GET("/market/changes", func(c *gin.Context) {
		p, scope, ok := selection(c)
		if ok {
			c.JSON(200, s.Changes(p, scope, threshold))
		}
	})
	v.GET("/market/trends", func(c *gin.Context) {
		_, scope, ok := selection(c)
		if !ok {
			return
		}
		metric := c.DefaultQuery("metric", "gross_premium")
		from, to := c.Query("from"), c.Query("to")
		if !validMetric(metric) {
			fail(c, 400, "invalid_metric", "Unsupported premium metric.")
			return
		}
		if from != "" && !periodPattern.MatchString(from) || to != "" && !periodPattern.MatchString(to) || from != "" && to != "" && from > to {
			fail(c, 400, "invalid_range", "Use valid fiscal months with from no later than to.")
			return
		}
		c.JSON(200, s.Trends(metric, from, to, scope))
	})
	v.GET("/data/status", func(c *gin.Context) {
		_, scope, ok := selection(c)
		if ok {
			c.JSON(200, s.Status(scope, a != nil && a.Enabled()))
		}
	})
	v.GET("/sources/:id", func(c *gin.Context) {
		detail := s.Source(c.Param("id"))
		if detail == nil {
			fail(c, 404, "source_not_found", "Source not found.")
			return
		}
		c.JSON(200, detail)
	})
	v.POST("/agent/ask", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
		var q struct {
			Question string `json:"question"`
			Period   string `json:"period"`
			Scope    string `json:"scope"`
		}
		dec := json.NewDecoder(c.Request.Body)
		dec.DisallowUnknownFields()
		if e := dec.Decode(&q); e != nil {
			fail(c, 400, "invalid_question", "Supply a JSON question with optional period and scope.")
			return
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			fail(c, 400, "invalid_question", "Supply one JSON object.")
			return
		}
		q.Question = strings.TrimSpace(q.Question)
		if len(q.Question) == 0 || len(q.Question) > 2000 {
			fail(c, 400, "invalid_question", "Question must contain 1–2000 bytes.")
			return
		}
		if q.Scope == "" {
			q.Scope = "life"
		}
		if q.Scope != "life" && q.Scope != "micro_life" || q.Period != "" && !periodPattern.MatchString(q.Period) {
			fail(c, 400, "invalid_selection", "Invalid period or scope.")
			return
		}
		if q.Period != "" && s.Period(q.Period, q.Scope) == nil {
			fail(c, 404, "period_not_found", "No verified report is available for this selection.")
			return
		}
		if a == nil {
			fail(c, 503, "agent_unavailable", "The analyst is unavailable.")
			return
		}
		if !asks.allow(time.Now()) {
			fail(c, 429, "rate_limited", "The analyst is busy. Please try again in a minute.")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
		defer cancel()
		answer, e := a.Ask(ctx, s, q.Question, q.Period, q.Scope)
		if e != nil {
			log.Printf("analyst failed: %v", e)
			if errors.Is(e, agent.ErrBusy) {
				fail(c, 429, "analyst_busy", "The analyst has reached its free AI usage limit for this minute. Please try again shortly.")
				return
			}
			fail(c, 502, "analyst_failed", "The provider could not produce a verified answer. Please retry or use the market overview.")
			return
		}
		c.JSON(200, answer)
	})
	r.NoRoute(func(c *gin.Context) {
		get := c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead
		if staticDir == "" || !get || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			fail(c, 404, "not_found", "Endpoint not found.")
			return
		}
		// path.Clean on a rooted path removes any ".." so requests cannot leave staticDir.
		name := filepath.Join(staticDir, filepath.FromSlash(path.Clean("/"+c.Request.URL.Path)))
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			if strings.HasPrefix(c.Request.URL.Path, "/assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable") // Vite fingerprints these names
			}
			c.File(name)
			return
		}
		c.File(filepath.Join(staticDir, "index.html"))
	})
	return r
}
func validMetric(m string) bool {
	return m == "gross_premium" || m == "first_year_premium" || m == "renewal_premium"
}

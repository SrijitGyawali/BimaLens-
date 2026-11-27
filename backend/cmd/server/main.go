package main

import (
	"bimalens/internal/agent"
	"bimalens/internal/analytics"
	"bimalens/internal/api"
	"bimalens/internal/store"
	"context"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"
)

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func main() {
	dbPath := env("BIMALENS_DB", "../data/bimalens.db")
	if e := os.MkdirAll(filepath.Dir(dbPath), 0755); e != nil {
		log.Fatal(e)
	}
	db, e := store.Open(dbPath)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	d, e := db.Load()
	if e != nil {
		log.Fatal(e)
	}
	threshold, e := strconv.ParseFloat(env("CHANGE_THRESHOLD", "25"), 64)
	if e != nil || math.IsNaN(threshold) || threshold <= 0 || threshold > 1000 {
		log.Fatal("CHANGE_THRESHOLD must be a finite number between 0 and 1000")
	}
	a := agent.New(agent.Config{BaseURL: env("LLM_BASE_URL", ""), APIKey: env("LLM_API_KEY", ""), Model: env("LLM_MODEL", ""), ChangeThreshold: threshold})
	r := api.New(analytics.New(d), a, env("FRONTEND_ORIGIN", "http://127.0.0.1:5173"), threshold, os.Getenv("STATIC_DIR"))
	// Hosting platforms such as Render provide PORT; locally the API stays on loopback.
	addr := env("LISTEN_ADDR", "127.0.0.1:8080")
	if port := os.Getenv("PORT"); port != "" && os.Getenv("LISTEN_ADDR") == "" {
		addr = "0.0.0.0:" + port
	}
	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("BimaLens listening on http://%s (%d verified source files); restart after import", srv.Addr, len(d.Sources))
	if e = srv.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}

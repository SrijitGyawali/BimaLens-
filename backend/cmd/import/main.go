package main

import (
	"bimalens/internal/domain"
	"bimalens/internal/store"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

func main() {
	file := flag.String("file", "../data/staging/facts.json", "canonical JSON file")
	dbPath := flag.String("db", "../data/bimalens.db", "SQLite path")
	flag.Parse()
	f, e := os.Open(*file)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 64<<20))
	var d domain.Dataset
	if e = dec.Decode(&d); e != nil {
		log.Fatal(e)
	}
	var extra any
	if e = dec.Decode(&extra); e != io.EOF {
		log.Fatal("expected exactly one JSON object")
	}
	if e = os.MkdirAll(filepath.Dir(*dbPath), 0755); e != nil {
		log.Fatal(e)
	}
	s, e := store.Open(*dbPath)
	if e != nil {
		log.Fatal(e)
	}
	defer s.Close()
	if e = s.Import(d); e != nil {
		log.Fatal(e)
	}
	loaded, e := s.Load()
	if e != nil {
		log.Fatal(e)
	}
	fmt.Printf("Import complete. Database contains %d sources, %d periods, %d insurers, %d facts.\n", len(loaded.Sources), len(loaded.Periods), len(loaded.Insurers), len(loaded.Facts))
}

package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestPerfBenchmarkOutputs(t *testing.T) {
	outDir := t.TempDir()
	err := runPerf([]string{
		"--profiles", "../../config/profiles.yaml",
		"--profile", "P1",
		"--catalog", "../../data/catalog.json",
		"--discounts", "../../data/discounts.json",
		"--runs", "2",
		"--warmup", "1",
		"--out", outDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{"env.json", "summary.csv", "sizes.csv", filepath.Join("P1", "keygen_total.csv"), filepath.Join("P1", "e2e_transact.csv")} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}

	f, err := os.Open(filepath.Join(outDir, "P1", "e2e_transact.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("raw sample rows = %d (want header + 2 runs), err = %v", len(rows), err)
	}
}

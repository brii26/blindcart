package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestSIMDBenchmarkOutputs(t *testing.T) {
	outDir := t.TempDir()
	err := runSIMD([]string{
		"--profiles", "../../config/profiles.yaml",
		"--profile", "P1",
		"--catalog", "../../data/catalog.json",
		"--discounts", "../../data/discounts.json",
		"--ns", "2",
		"--runs", "2",
		"--warmup", "1",
		"--out", outDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{"correctness.csv", "summary.csv", filepath.Join("P1", "n2_batch_eval.csv"), filepath.Join("P1", "n2_batch_e2e.csv")} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}

	f, err := os.Open(filepath.Join(outDir, "correctness.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("correctness rows = %d (want header + 2 slots), err = %v", len(rows), err)
	}
}

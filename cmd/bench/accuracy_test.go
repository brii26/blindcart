package main

import (
	"encoding/csv"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

func TestComputeRatErrorsZeroReference(t *testing.T) {
	absErr, relStr, _, hasRel, err := computeRatErrors(big.NewRat(0, 1), "1.25e-07")
	if err != nil || hasRel || relStr != "undefined" || absErr <= 0 {
		t.Fatalf("got (%v, %q, %v, %v), want rel=undefined", absErr, relStr, hasRel, err)
	}
}

func TestAccuracySeriesEndToEnd(t *testing.T) {
	dataDir := t.TempDir()
	outDir := t.TempDir()
	sample := `{
  "name": "S_TEST",
  "description": "compact accuracy smoke",
  "ops": [
    { "op": "topup", "amount": "10000" },
    { "op": "transact", "product_code": "P001", "discount_code": "COMBO", "quantity": 2 }
  ]
}`
	if err := os.WriteFile(filepath.Join(dataDir, "s_test.json"), []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runAccuracy([]string{
		"--profiles", "../../config/profiles.yaml",
		"--profile", "P1",
		"--catalog", "../../data/catalog.json",
		"--discounts", "../../data/discounts.json",
		"--data", dataDir,
		"--out", outDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(filepath.Join(outDir, "P1", "s_test.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("series csv rows = %d, err = %v", len(rows), err)
	}
	if rows[2][1] != "transact" || rows[2][3] != "22000" || rows[2][7] != "-12000" {
		t.Fatalf("unexpected row: %v", rows[2])
	}
}

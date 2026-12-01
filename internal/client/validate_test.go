package client

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateAmountAndQuantity(t *testing.T) {
	const maxAbs = 8_000_000

	validAmounts := map[string]float64{
		"1":        1,
		"50000":    50000,
		"25000.75": 25000.75,
		"1.2":      1.2,
		"8000000":  8000000,
	}
	for raw, want := range validAmounts {
		got, err := ParseAndValidateAmount(json.Number(raw), maxAbs)
		if err != nil || got != want {
			t.Errorf("ParseAndValidateAmount(%q) = (%v, %v), want (%v, nil)", raw, got, err, want)
		}
	}

	badAmounts := []string{"", "0", "-5", "-0.01", "1.234", "1.200", "1.", "abc", "8000001", "1e-3"}
	for _, raw := range badAmounts {
		if got, err := ParseAndValidateAmount(json.Number(raw), maxAbs); err == nil {
			t.Errorf("ParseAndValidateAmount(%q) = %v, want error", raw, got)
		}
	}

	for _, qty := range []string{"1", "2", "1000"} {
		if _, err := ParseAndValidateQuantity(json.Number(qty), maxAbs); err != nil {
			t.Errorf("ParseAndValidateQuantity(%q) unexpected error: %v", qty, err)
		}
	}
	for _, qty := range []string{"", "0", "-1", "1.5", "1001", "abc"} {
		if got, err := ParseAndValidateQuantity(json.Number(qty), maxAbs); err == nil {
			t.Errorf("ParseAndValidateQuantity(%q) = %v, want error", qty, got)
		}
	}
}

func TestFormatIDR(t *testing.T) {
	cases := []struct {
		val  float64
		want string
	}{
		{0, "Rp0,00"},
		{-0.0001, "Rp0,00"},
		{78000, "Rp78.000,00"},
		{25000.75, "Rp25.000,75"},
		{1000000, "Rp1.000.000,00"},
		{-12500.5, "-Rp12.500,50"},
	}
	for _, tc := range cases {
		if got := FormatIDR(tc.val); got != tc.want {
			t.Errorf("FormatIDR(%v) = %q, want %q", tc.val, got, tc.want)
		}
	}
}

func TestBuildPreviewAndAbbreviate(t *testing.T) {
	longRaw := strings.Repeat("A", 90)
	longB64 := base64.StdEncoding.EncodeToString([]byte(longRaw))
	prev := BuildPreview(longB64, len(longRaw), CiphertextMeta{Level: 1, LogScale: 36})
	if len(prev.Preview) != previewBase64Len+3 || !strings.HasSuffix(prev.Preview, "...") {
		t.Fatalf("unexpected preview: %q", prev.Preview)
	}
	if prev.B64Length != len(longB64) || prev.BinaryBytes != len(longRaw) {
		t.Fatalf("unexpected lengths: %+v", prev)
	}

	dv := BuildDecryptedValue(-0.5, prev)
	if !dv.Negative || dv.Display != "-Rp0,50" {
		t.Fatalf("unexpected decrypted value: %+v", dv)
	}

	abbrev, err := AbbreviateRequestJSON(map[string]any{
		"user_id": "alice",
		"amount":  longB64,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := abbrev.(map[string]any)
	if m["user_id"] != "alice" || !strings.HasSuffix(m["amount"].(string), "...") {
		t.Fatalf("unexpected abbreviated map: %+v", m)
	}
}

package config

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

const testProfilesFile = "../../config/profiles.yaml"

func TestLoadProfiles(t *testing.T) {
	profiles, selected, err := LoadProfiles(testProfilesFile)
	if err != nil {
		t.Fatal(err)
	}
	if selected != "P1" || len(profiles) != 2 {
		t.Fatalf("default = %q, profiles = %v", selected, profiles)
	}
	for _, tc := range []struct {
		name  string
		level int
		slots int
	}{{"P1", 2, 8192}, {"P2", 3, 16384}} {
		t.Run(tc.name, func(t *testing.T) {
			profile := profiles[tc.name]
			params, err := profile.Params()
			if err != nil {
				t.Fatal(err)
			}
			if profile.Name != tc.name || params.MaxLevel() != tc.level || params.MaxSlots() != tc.slots {
				t.Fatalf("profile %q: level %d, slots %d", profile.Name, params.MaxLevel(), params.MaxSlots())
			}
			t.Logf("log(QP)=%.4f", params.LogQP())
			testBill(t, params)
		})
	}
}

func testBill(t *testing.T, params ckks.Parameters) {
	t.Helper()
	generator := rlwe.NewKeyGenerator(params)
	sk, pk := generator.GenKeyPairNew()
	evaluator := ckks.NewEvaluator(params, rlwe.NewMemEvaluationKeySet(generator.GenRelinearizationKeyNew(sk)))
	encoder := ckks.NewEncoder(params)
	encryptor := rlwe.NewEncryptor(params, pk)
	encrypt := func(value float64, level int, scale rlwe.Scale) *rlwe.Ciphertext {
		plaintext := ckks.NewPlaintext(params, level)
		plaintext.Scale = scale
		if err := encoder.Encode([]float64{value}, plaintext); err != nil {
			t.Fatal(err)
		}
		ciphertext, err := encryptor.EncryptNew(plaintext)
		if err != nil {
			t.Fatal(err)
		}
		return ciphertext
	}
	multiply := func(left, right *rlwe.Ciphertext) *rlwe.Ciphertext {
		product, err := evaluator.MulRelinNew(left, right)
		if err != nil {
			t.Fatal(err)
		}
		if err := evaluator.Rescale(product, product); err != nil {
			t.Fatal(err)
		}
		return product
	}

	level := params.MaxLevel()
	price := encrypt(12500, level, rlwe.NewScale(params.Q()[level]))
	quantity := encrypt(2, level, params.DefaultScale())
	discount := encrypt(0.9, level-1, rlwe.NewScale(params.Q()[level-1]))
	fixed := encrypt(500, level-2, params.DefaultScale())
	bill := multiply(multiply(price, quantity), discount)
	if err := evaluator.Sub(bill, fixed, bill); err != nil {
		t.Fatal(err)
	}
	if bill.Level() != level-2 {
		t.Fatalf("bill level = %d, want %d", bill.Level(), level-2)
	}
	actual := make([]float64, 1)
	if err := encoder.Decode(rlwe.NewDecryptor(params, sk).DecryptNew(bill), actual); err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(actual[0]) || math.Abs(actual[0]-22000) > 0.01 {
		t.Fatalf("bill = %.8f, want 22000 within 0.01", actual[0])
	}
}

func TestRejectInvalidProfiles(t *testing.T) {
	sample, err := os.ReadFile(testProfilesFile)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		replacement string
		field       string
	}{
		{"security budget", "log_q: [60, 60, 60, 60, 60, 60, 60]", "log(QP)"},
		{"multiplication depth", "log_q: [60, 33]", "log_q"},
		{"insufficient headroom", "log_q: [59, 42, 42]", "log_q[0]"},
		{"invalid YAML", "log_q: [", "yaml:"},
		{"invalid modulus", "log_q: [61, 42, 42]", "logQ[0]"},
		{"unknown field", "log_q: [60, 42, 42]\n    log_scales: 999", "log_scales"},
		{"duplicate profile", "log_q: [60, 42, 42]\n  P1:\n    log_n: 14", "already defined"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "profiles.yaml")
			contents := strings.Replace(string(sample), "log_q: [60, 42, 42]", tc.replacement, 1)
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := LoadProfiles(path); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("error = %v, want field %q", err, tc.field)
			}
		})
	}
}

func TestConfiguredProfiles(t *testing.T) {
	t.Setenv("BLINDCART_PROFILES_FILE", testProfilesFile)
	t.Setenv("BLINDCART_PROFILE", "P2")
	profiles, selected, err := LoadConfiguredProfiles()
	if err != nil || selected != "P2" || !slices.Equal(profiles[selected].LogQ, []int{60, 42, 42, 42}) {
		t.Fatalf("selected profile = %q, error = %v", selected, err)
	}
	t.Setenv("BLINDCART_PROFILE", "missing")
	if _, _, err := LoadConfiguredProfiles(); err == nil || !strings.Contains(err.Error(), "BLINDCART_PROFILE") {
		t.Fatalf("missing profile error = %v", err)
	}
}

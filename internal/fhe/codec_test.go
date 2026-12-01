package fhe

import (
	"errors"
	"math"
	"testing"
)

func TestEncryptDecryptScalarAndVector(t *testing.T) {
	profiles := loadTestProfiles(t)
	for _, name := range []string{"P1", "P2"} {
		t.Run(name, func(t *testing.T) {
			prof := profiles[name]
			params := mustParams(t, prof)
			ks, err := GenerateKeys(params)
			if err != nil {
				t.Fatal(err)
			}
			enc := NewEncryptorWithLimit(ks.Public(), prof.MaxAbsValue)
			dec := NewDecryptor(ks)

			scalars := []float64{0, 1, 12500, 0.9, 500, 123456.78, -22000, prof.MaxAbsValue}
			for _, x := range scalars {
				ct, err := enc.EncryptScalar(x)
				if err != nil {
					t.Fatalf("EncryptScalar(%v): %v", x, err)
				}
				if ct.Level() != params.MaxLevel() || !ct.Scale.Equal(params.DefaultScale()) {
					t.Fatalf("ct level=%d scale=%v, want level=%d scale=%v", ct.Level(), ct.Scale, params.MaxLevel(), params.DefaultScale())
				}
				got, err := dec.DecryptScalar(ct)
				if err != nil {
					t.Fatal(err)
				}
				absErr := math.Abs(got - x)
				t.Logf("%s scalar=%v decoded=%.10f abs_err=%.3e", name, x, got, absErr)
				if absErr >= 1e-4 {
					t.Fatalf("scalar %v abs_err = %g >= 1e-4", x, absErr)
				}
			}

			vec := []float64{3, 2, 1, 4.5, -6, 7.25, 8, 9}
			ct, err := enc.EncryptVector(vec)
			if err != nil {
				t.Fatal(err)
			}
			got, err := dec.DecryptVector(ct, len(vec)+4)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range vec {
				if math.Abs(got[i]-want) >= 1e-4 {
					t.Fatalf("slot %d = %v, want %v", i, got[i], want)
				}
			}
			for i := len(vec); i < len(got); i++ {
				if math.Abs(got[i]) >= 1e-4 {
					t.Fatalf("padding slot %d = %v, want ~0", i, got[i])
				}
			}

			if _, err := enc.EncryptVector(make([]float64, params.MaxSlots()+1)); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("MaxSlots+1 error = %v, want ErrInvalidInput", err)
			}
			for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), prof.MaxAbsValue + 1} {
				if _, err := enc.EncryptScalar(bad); !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("EncryptScalar(%v) error = %v, want ErrInvalidInput", bad, err)
				}
			}
		})
	}
}

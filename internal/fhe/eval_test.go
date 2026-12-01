package fhe

import (
	"errors"
	"math"
	"testing"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
)

func TestEvaluatorPrimitives(t *testing.T) {
	profiles := loadTestProfiles(t)
	params := mustParams(t, profiles["P1"])
	ks, err := GenerateKeys(params)
	if err != nil {
		t.Fatal(err)
	}
	pub := ks.Public()
	enc := NewEncryptor(pub)
	dec := NewDecryptor(ks)
	eval := NewEvaluator(pub)

	a, err := enc.EncryptAt([]float64{12500}, params.MaxLevel(), eval.ScaleForExactRescale(params.MaxLevel()))
	if err != nil {
		t.Fatal(err)
	}
	b, err := enc.EncryptScalar(2)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := eval.Mul(a, b)
	if err != nil || raw.Degree() != 2 {
		t.Fatalf("Mul degree = %v, err = %v", raw.Degree(), err)
	}
	relin, err := eval.Relinearize(raw)
	if err != nil || relin.Degree() != 1 {
		t.Fatalf("Relinearize degree = %v, err = %v", relin.Degree(), err)
	}
	rescaled, err := eval.Rescale(relin)
	if err != nil {
		t.Fatal(err)
	}
	if rescaled.Level() != params.MaxLevel()-1 || !rescaled.Scale.Equal(params.DefaultScale()) {
		t.Fatalf("rescaled level=%d scale=%v, want level=%d scale=%v",
			rescaled.Level(), rescaled.Scale, params.MaxLevel()-1, params.DefaultScale())
	}
	got, err := dec.DecryptScalar(rescaled)
	if err != nil || math.Abs(got-25000) >= 0.01 {
		t.Fatalf("MulRelinRescale = %v, err = %v", got, err)
	}

	cAtMax, _ := enc.EncryptScalar(100)
	cAtZero := eval.AlignLevel(cAtMax, 0)
	sum, err := eval.Add(cAtMax, cAtZero)
	if err != nil || sum.Level() != 0 {
		t.Fatalf("Add cross-level = %v, err = %v", sum, err)
	}
	sumVal, _ := dec.DecryptScalar(sum)
	if math.Abs(sumVal-200) >= 0.01 {
		t.Fatalf("Add cross-level decoded = %v", sumVal)
	}
	diff, err := eval.Sub(cAtMax, cAtZero)
	if err != nil || diff.Level() != 0 {
		t.Fatalf("Sub cross-level = %v, err = %v", diff, err)
	}
	diffVal, _ := dec.DecryptScalar(diff)
	if math.Abs(diffVal) >= 0.01 {
		t.Fatalf("Sub cross-level decoded = %v", diffVal)
	}

	wrongScale, _ := enc.EncryptAt([]float64{5}, params.MaxLevel(), rlwe.NewScale(1<<30))
	if _, err := eval.Add(cAtMax, wrongScale); !errors.Is(err, ErrScaleMismatch) {
		t.Fatalf("Add scale mismatch = %v, want ErrScaleMismatch", err)
	}
	if _, err := eval.Sub(cAtMax, wrongScale); !errors.Is(err, ErrScaleMismatch) {
		t.Fatalf("Sub scale mismatch = %v, want ErrScaleMismatch", err)
	}

	if _, err := eval.Rescale(cAtZero); !errors.Is(err, ErrLevelTooLow) {
		t.Fatalf("Rescale level 0 = %v, want ErrLevelTooLow", err)
	}
}

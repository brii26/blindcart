package stats

import (
	"errors"
	"testing"
)

func TestMedianAndNearestRankP95(t *testing.T) {
	xs := make([]float64, 100)
	for i := range 100 {
		// Fill in reverse order to verify non-mutating sort.
		xs[i] = float64(100 - i)
	}
	med, p95, err := Summary(xs)
	if err != nil {
		t.Fatal(err)
	}
	if med != 50.5 || p95 != 95 {
		t.Fatalf("Summary(1..100) = (med=%v, p95=%v), want (50.5, 95)", med, p95)
	}
	if xs[0] != 100 {
		t.Fatal("input slice was mutated")
	}

	oddMed, err := Median([]float64{30, 10, 20})
	if err != nil || oddMed != 20 {
		t.Fatalf("Median([30,10,20]) = (%v, %v), want 20", oddMed, err)
	}

	if _, err := Median(nil); !errors.Is(err, ErrEmptySamples) {
		t.Fatalf("empty Median = %v, want ErrEmptySamples", err)
	}
	if _, err := NearestRankPercentile([]float64{1}, 0); !errors.Is(err, ErrInvalidPercentile) {
		t.Fatalf("p=0 error = %v, want ErrInvalidPercentile", err)
	}
}

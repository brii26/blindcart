// Package stats computes median and nearest-rank percentiles for benchmark samples.
package stats

import (
	"errors"
	"math"
	"slices"
)

var (
	ErrEmptySamples      = errors.New("stats: empty sample slice")
	ErrInvalidPercentile = errors.New("stats: percentile must be in (0, 100]")
)

// Median returns the sample median without mutating xs.
func Median(xs []float64) (float64, error) {
	if len(xs) == 0 {
		return 0, ErrEmptySamples
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2], nil
	}
	return (s[n/2-1] + s[n/2]) / 2, nil
}

// NearestRankPercentile returns element ceil(p/100 * n) (1-based) of the sorted samples.
func NearestRankPercentile(xs []float64, p float64) (float64, error) {
	if len(xs) == 0 {
		return 0, ErrEmptySamples
	}
	if !(p > 0 && p <= 100) || math.IsNaN(p) {
		return 0, ErrInvalidPercentile
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	idx := int(math.Ceil((p/100)*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx], nil
}

// Summary returns (median, P95) for xs.
func Summary(xs []float64) (median, p95 float64, err error) {
	median, err = Median(xs)
	if err != nil {
		return 0, 0, err
	}
	p95, err = NearestRankPercentile(xs, 95)
	if err != nil {
		return 0, 0, err
	}
	return median, p95, nil
}

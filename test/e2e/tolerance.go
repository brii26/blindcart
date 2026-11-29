package e2e

import "math"

const (
	AbsTol = 0.01
	RelTol = 1e-6
	IDTol  = 0.01
)

// ToleranceFor returns max(AbsTol, RelTol*|expected|) for approximate CKKS financial comparisons.
func ToleranceFor(expected float64) float64 {
	return math.Max(AbsTol, RelTol*math.Abs(expected))
}

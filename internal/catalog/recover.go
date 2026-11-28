package catalog

import "math"

// IDTolerance is the largest distance from an integer at which a decrypted value still counts as that ID.
const IDTolerance = 0.01

// RecoverID turns a decrypted CKKS value back into an ID without rounding away real errors.
func RecoverID(x float64) (int, bool) {
	r := math.Round(x)
	if !(math.Abs(x-r) <= IDTolerance) || r < 0 || r > math.MaxInt32 {
		return 0, false
	}
	return int(r), true
}

package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	BalanceTolerance = 0.01
	MinQuantity      = 1
	MaxQuantity      = 1000
)

// ParseAndValidateAmount checks that amount is a finite positive number with at most 2 decimals and within maxAbs.
func ParseAndValidateAmount(num json.Number, maxAbs float64) (float64, error) {
	raw := strings.TrimSpace(num.String())
	if raw == "" {
		return 0, errors.New("amount is required")
	}
	if !strings.ContainsAny(raw, "eE") {
		if _, frac, hasDot := strings.Cut(raw, "."); hasDot {
			if len(frac) == 0 || len(frac) > 2 {
				return 0, errors.New("amount may have at most 2 decimal places")
			}
		}
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("amount must be a finite number")
	}
	if v <= 0 {
		return 0, errors.New("amount must be greater than 0")
	}
	if math.Abs(v*100-math.Round(v*100)) > 1e-6 {
		return 0, errors.New("amount may have at most 2 decimal places")
	}
	if maxAbs > 0 && v > maxAbs {
		return 0, fmt.Errorf("amount exceeds profile max_abs_value (%g)", maxAbs)
	}
	return v, nil
}

// ParseAndValidateQuantity parses a JSON number as an integer in [1, 1000] and within maxAbs.
func ParseAndValidateQuantity(num json.Number, maxAbs float64) (int, error) {
	raw := strings.TrimSpace(num.String())
	if raw == "" {
		return 0, errors.New("quantity is required")
	}
	if strings.ContainsAny(raw, ".eE") {
		return 0, errors.New("quantity must be an integer")
	}
	qty, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errors.New("quantity must be an integer")
	}
	if err := ValidateQuantity(qty, maxAbs); err != nil {
		return 0, err
	}
	return qty, nil
}

// ValidateQuantity checks integer range [1, 1000] and profile limit.
func ValidateQuantity(qty int, maxAbs float64) error {
	if qty < MinQuantity || qty > MaxQuantity {
		return fmt.Errorf("quantity must be between %d and %d", MinQuantity, MaxQuantity)
	}
	if maxAbs > 0 && float64(qty) > maxAbs {
		return fmt.Errorf("quantity exceeds profile max_abs_value (%g)", maxAbs)
	}
	return nil
}

package main

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/brii26/blindcart/internal/wire"
)

func parseRat(s string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(s))
	if !ok {
		return nil, fmt.Errorf("invalid rational %q", s)
	}
	return r, nil
}

func floatToRat(f float64) (*big.Rat, error) {
	return parseRat(strconv.FormatFloat(f, 'f', -1, 64))
}

func calcBillRat(p wire.Product, qty int, d wire.Discount) (*big.Rat, error) {
	price, err := floatToRat(p.Price)
	if err != nil {
		return nil, err
	}
	pct, err := floatToRat(d.Percent)
	if err != nil {
		return nil, err
	}
	fixed, err := floatToRat(d.Fixed)
	if err != nil {
		return nil, err
	}
	factor := new(big.Rat).Sub(big.NewRat(1, 1), pct)
	bill := new(big.Rat).Mul(price, big.NewRat(int64(qty), 1))
	bill.Mul(bill, factor)
	bill.Sub(bill, fixed)
	return bill, nil
}

func parseDecryptedRat(rawStr string) (*big.Rat, error) {
	s := strings.TrimSpace(rawStr)
	if r, ok := new(big.Rat).SetString(s); ok {
		return r, nil
	}
	f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		return nil, fmt.Errorf("invalid decrypted_raw %q: %w", rawStr, err)
	}
	r, _ := f.Rat(nil)
	if r == nil {
		return nil, fmt.Errorf("non-finite decrypted_raw %q", rawStr)
	}
	return r, nil
}

// computeRatErrors computes e_abs = |y - y_hat| and e_rel = e_abs / |y| (or "undefined" when y == 0).
func computeRatErrors(expected *big.Rat, rawStr string) (absErr float64, relStr string, relVal float64, hasRel bool, err error) {
	actual, err := parseDecryptedRat(rawStr)
	if err != nil {
		return 0, "", 0, false, err
	}
	diff := new(big.Rat).Sub(actual, expected)
	diff.Abs(diff)
	absErr, _ = diff.Float64()
	if expected.Sign() == 0 {
		return absErr, "undefined", 0, false, nil
	}
	relRat := new(big.Rat).Quo(diff, new(big.Rat).Abs(expected))
	relVal, _ = relRat.Float64()
	return absErr, fmt.Sprintf("%.10e", relVal), relVal, true, nil
}

func ratDecimal(r *big.Rat) string {
	if r.Sign() == 0 {
		return "0"
	}
	s := r.FloatString(10)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

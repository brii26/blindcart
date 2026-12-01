package fhe

import "github.com/tuneinsight/lattigo/v6/core/rlwe"

// BatchItem holds the public pricing operands for one SIMD batch slot.
type BatchItem struct {
	Price          float64
	DiscountFactor float64
	FixedDiscount  float64
}

// EvalBatchBills computes n bills in one SIMD ciphertext without modifying any account balance.
func EvalBatchBills(pub PublicKeySet, quantities *rlwe.Ciphertext, items []BatchItem) (*rlwe.Ciphertext, []Trace, error) {
	prices := make([]float64, len(items))
	discounts := make([]float64, len(items))
	fixed := make([]float64, len(items))
	for i, item := range items {
		prices[i] = item.Price
		discounts[i] = item.DiscountFactor
		fixed[i] = item.FixedDiscount
	}
	return evalBillVectors(pub, quantities, prices, discounts, fixed)
}

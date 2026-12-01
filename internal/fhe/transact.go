package fhe

import (
	"errors"
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"

	"github.com/brii26/blindcart/internal/catalog"
)

type BillInput = catalog.BillInput

// TransactResult holds the encrypted bill, updated balance at level L-2, and step traces.
type TransactResult struct {
	Bill       *rlwe.Ciphertext
	NewBalance *rlwe.Ciphertext
	Trace      []Trace
}

func traceStep(step string, ct *rlwe.Ciphertext) Trace {
	return Trace{Step: step, Level: ct.Level(), LogScale: ct.Scale.Log2()}
}

func validateBillOperand(price, discountFactor, fixedDiscount float64) error {
	if !(price > 0) || math.IsInf(price, 0) ||
		!(discountFactor >= 0 && discountFactor <= 1) ||
		!(fixedDiscount >= 0) || math.IsInf(fixedDiscount, 0) {
		return fmt.Errorf("%w: invalid bill operands", ErrInvalidInput)
	}
	return nil
}

// evalBillVectors evaluates t = (p * q * (1 - d)) - k slot-wise via two ct*ct multiplications.
func evalBillVectors(pub PublicKeySet, qty *rlwe.Ciphertext, prices, discounts, fixed []float64) (*rlwe.Ciphertext, []Trace, error) {
	if pub.Params.N() == 0 || pub.PK == nil || pub.RLK == nil {
		return nil, nil, ErrInvalidKey
	}
	maxLevel := pub.Params.MaxLevel()
	if maxLevel < 2 {
		return nil, nil, fmt.Errorf("%w: max level %d < 2", ErrInvalidParams, maxLevel)
	}
	defaultScale := pub.Params.DefaultScale()
	if qty == nil || qty.Degree() != 1 || qty.Level() != maxLevel || !qty.Scale.Equal(defaultScale) {
		return nil, nil, fmt.Errorf("%w: quantity must be at max level %d with default scale", ErrInvalidCiphertext, maxLevel)
	}
	if len(prices) == 0 || len(prices) != len(discounts) || len(prices) != len(fixed) || len(prices) > pub.Params.MaxSlots() {
		return nil, nil, fmt.Errorf("%w: invalid batch length %d", ErrInvalidInput, len(prices))
	}
	for i := range prices {
		if err := validateBillOperand(prices[i], discounts[i], fixed[i]); err != nil {
			return nil, nil, err
		}
	}

	enc := NewEncryptor(pub)
	eval := NewEvaluator(pub)
	trace := make([]Trace, 0, 7)

	// Encrypt p at L with scale q_L and (1-d) at L-1 with scale q_{L-1} so each rescale lands on Δ.
	cp, err := enc.EncryptAt(prices, maxLevel, eval.ScaleForExactRescale(maxLevel))
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_p = Enc(p)", cp), traceStep("c_q", qty))

	cd, err := enc.EncryptAt(discounts, maxLevel-1, eval.ScaleForExactRescale(maxLevel-1))
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_d = Enc(1-d)", cd))

	cuRaw, err := eval.Mul(cp, qty)
	if err != nil {
		return nil, nil, err
	}
	cuRelin, err := eval.Relinearize(cuRaw)
	if err != nil {
		return nil, nil, err
	}
	cu, err := eval.Rescale(cuRelin)
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_u = Rescale(Relin(c_p * c_q))", cu))

	cvRaw, err := eval.Mul(cu, cd)
	if err != nil {
		return nil, nil, err
	}
	cvRelin, err := eval.Relinearize(cvRaw)
	if err != nil {
		return nil, nil, err
	}
	cv, err := eval.Rescale(cvRelin)
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_v = Rescale(Relin(c_u * c_d))", cv))

	ck, err := enc.EncryptAt(fixed, maxLevel-2, defaultScale)
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_k = Enc(k)", ck))

	bill, err := eval.Sub(cv, ck)
	if err != nil {
		return nil, nil, err
	}
	trace = append(trace, traceStep("c_t = c_v - c_k", bill))
	return bill, trace, nil
}

// EvalTransact evaluates t = (p * q * (1 - d)) - k and b' = b - t using ct*ct multiplications.
func EvalTransact(pub PublicKeySet, balance, quantity *rlwe.Ciphertext, in BillInput) (*TransactResult, error) {
	if pub.Params.N() == 0 || pub.PK == nil || pub.RLK == nil {
		return nil, ErrInvalidKey
	}
	maxLevel := pub.Params.MaxLevel()
	defaultScale := pub.Params.DefaultScale()
	if balance == nil || balance.Degree() != 1 || balance.Level() < maxLevel-2 || !balance.Scale.Equal(defaultScale) {
		return nil, fmt.Errorf("%w: balance level or scale mismatch", ErrInvalidCiphertext)
	}

	bill, trace, err := evalBillVectors(pub, quantity, []float64{in.Price}, []float64{in.DiscountFactor}, []float64{in.FixedDiscount})
	if err != nil {
		return nil, err
	}
	eval := NewEvaluator(pub)
	balAligned := eval.AlignLevel(balance, maxLevel-2)
	trace = append(trace, traceStep("c_b_aligned", balAligned))

	newBalance, err := eval.Sub(balAligned, bill)
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_b' = c_b_aligned - c_t", newBalance))
	return &TransactResult{Bill: bill, NewBalance: newBalance, Trace: trace}, nil
}

// EvalTopup homomorphically adds an encrypted topup amount to the encrypted balance.
func EvalTopup(pub PublicKeySet, balance, amount *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	if pub.Params.N() == 0 {
		return nil, ErrInvalidParams
	}
	if balance == nil || amount == nil || balance.Degree() != 1 || amount.Degree() != 1 {
		return nil, ErrInvalidCiphertext
	}
	if !amount.Scale.Equal(pub.Params.DefaultScale()) || !balance.Scale.Equal(pub.Params.DefaultScale()) {
		return nil, errors.Join(ErrInvalidCiphertext, ErrScaleMismatch)
	}
	return NewEvaluator(pub).Add(balance, amount)
}

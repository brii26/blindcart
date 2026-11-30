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

// EvalTransact evaluates t = (p * q * (1 - d)) - k and b' = b - t using ct*ct multiplications.
func EvalTransact(pub PublicKeySet, balance, quantity *rlwe.Ciphertext, in BillInput) (*TransactResult, error) {
	if pub.Params.N() == 0 || pub.PK == nil || pub.RLK == nil {
		return nil, ErrInvalidKey
	}
	maxLevel := pub.Params.MaxLevel()
	if maxLevel < 2 {
		return nil, fmt.Errorf("%w: max level %d < 2", ErrInvalidParams, maxLevel)
	}
	if balance == nil || quantity == nil || balance.Degree() != 1 || quantity.Degree() != 1 {
		return nil, ErrInvalidCiphertext
	}
	defaultScale := pub.Params.DefaultScale()
	if quantity.Level() != maxLevel || !quantity.Scale.Equal(defaultScale) {
		return nil, fmt.Errorf("%w: quantity must be at max level %d with default scale", ErrInvalidCiphertext, maxLevel)
	}
	if balance.Level() < maxLevel-2 || !balance.Scale.Equal(defaultScale) {
		return nil, fmt.Errorf("%w: balance level or scale mismatch", ErrInvalidCiphertext)
	}
	if !(in.Price > 0) || math.IsInf(in.Price, 0) ||
		!(in.DiscountFactor >= 0 && in.DiscountFactor <= 1) ||
		!(in.FixedDiscount >= 0) || math.IsInf(in.FixedDiscount, 0) {
		return nil, fmt.Errorf("%w: invalid bill operands", ErrInvalidInput)
	}

	enc := NewEncryptor(pub)
	eval := NewEvaluator(pub)
	trace := make([]Trace, 0, 9)

	// Encrypt p at L with scale q_L and (1-d) at L-1 with scale q_{L-1} so each rescale lands on Δ.
	cp, err := enc.EncryptAt([]float64{in.Price}, maxLevel, eval.ScaleForExactRescale(maxLevel))
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_p = Enc(p)", cp), traceStep("c_q", quantity))

	cd, err := enc.EncryptAt([]float64{in.DiscountFactor}, maxLevel-1, eval.ScaleForExactRescale(maxLevel-1))
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_d = Enc(1-d)", cd))

	cuRaw, err := eval.Mul(cp, quantity)
	if err != nil {
		return nil, err
	}
	cuRelin, err := eval.Relinearize(cuRaw)
	if err != nil {
		return nil, err
	}
	cu, err := eval.Rescale(cuRelin)
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_u = Rescale(Relin(c_p * c_q))", cu))

	cvRaw, err := eval.Mul(cu, cd)
	if err != nil {
		return nil, err
	}
	cvRelin, err := eval.Relinearize(cvRaw)
	if err != nil {
		return nil, err
	}
	cv, err := eval.Rescale(cvRelin)
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_v = Rescale(Relin(c_u * c_d))", cv))

	ck, err := enc.EncryptAt([]float64{in.FixedDiscount}, maxLevel-2, defaultScale)
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_k = Enc(k)", ck))

	bill, err := eval.Sub(cv, ck)
	if err != nil {
		return nil, err
	}
	trace = append(trace, traceStep("c_t = c_v - c_k", bill))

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

package fhe

import (
	"errors"
	"fmt"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

var (
	ErrScaleMismatch = errors.New("fhe: ciphertext scale mismatch")
	ErrLevelTooLow   = errors.New("fhe: ciphertext level too low for rescale")
	ErrInvalidDegree = errors.New("fhe: unexpected ciphertext degree")
)

// Trace records level and log2(scale) after a homomorphic step.
type Trace struct {
	Step     string
	Level    int
	LogScale float64
}

// Evaluator wraps Lattigo's CKKS evaluator with strict level and scale invariants.
type Evaluator struct {
	params ckks.Parameters
	eval   *ckks.Evaluator
	hasRLK bool
}

// NewEvaluator constructs an Evaluator using pub.RLK when present.
func NewEvaluator(pub PublicKeySet) *Evaluator {
	if pub.Params.N() == 0 {
		return &Evaluator{}
	}
	var evk rlwe.EvaluationKeySet
	if pub.RLK != nil {
		evk = rlwe.NewMemEvaluationKeySet(pub.RLK)
	}
	return &Evaluator{
		params: pub.Params,
		eval:   ckks.NewEvaluator(pub.Params, evk),
		hasRLK: pub.RLK != nil,
	}
}

// ScaleForExactRescale returns q_level so multiplying by Δ and rescaling yields exact Δ.
func (e *Evaluator) ScaleForExactRescale(level int) rlwe.Scale {
	if e == nil || e.params.N() == 0 || level < 0 || level > e.params.MaxLevel() {
		return rlwe.Scale{}
	}
	return rlwe.NewScale(e.params.Q()[level])
}

func (e *Evaluator) Mul(a, b *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	if e == nil || e.eval == nil {
		return nil, errors.New("fhe: uninitialized evaluator")
	}
	if a == nil || b == nil {
		return nil, ErrInvalidCiphertext
	}
	if a.Degree() != 1 || b.Degree() != 1 {
		return nil, fmt.Errorf("%w: want degree 1 inputs, got %d and %d", ErrInvalidDegree, a.Degree(), b.Degree())
	}
	return e.eval.MulNew(a, b)
}

func (e *Evaluator) Relinearize(ct *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	if e == nil || e.eval == nil {
		return nil, errors.New("fhe: uninitialized evaluator")
	}
	if !e.hasRLK {
		return nil, fmt.Errorf("%w: relinearization key missing", ErrInvalidKey)
	}
	if ct == nil {
		return nil, ErrInvalidCiphertext
	}
	return e.eval.RelinearizeNew(ct)
}

func (e *Evaluator) Rescale(ct *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	if e == nil || e.eval == nil {
		return nil, errors.New("fhe: uninitialized evaluator")
	}
	if ct == nil {
		return nil, ErrInvalidCiphertext
	}
	if ct.Level() < e.params.LevelsConsumedPerRescaling() {
		return nil, fmt.Errorf("%w: level %d", ErrLevelTooLow, ct.Level())
	}
	out := ct.CopyNew()
	if err := e.eval.Rescale(out, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Evaluator) MulRelinRescale(a, b *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	prod, err := e.Mul(a, b)
	if err != nil {
		return nil, err
	}
	relin, err := e.Relinearize(prod)
	if err != nil {
		return nil, err
	}
	return e.Rescale(relin)
}

// AlignLevel lowers ct to target level via modulus switching without modifying ct in place.
func (e *Evaluator) AlignLevel(ct *rlwe.Ciphertext, level int) *rlwe.Ciphertext {
	if ct == nil || e == nil || e.eval == nil {
		return nil
	}
	if level < 0 {
		level = 0
	}
	if ct.Level() > level {
		return e.eval.DropLevelNew(ct, ct.Level()-level)
	}
	return ct.CopyNew()
}

func (e *Evaluator) Add(a, b *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	return e.addSub(a, b, false)
}

func (e *Evaluator) Sub(a, b *rlwe.Ciphertext) (*rlwe.Ciphertext, error) {
	return e.addSub(a, b, true)
}

// addSub aligns levels before rejecting any scale mismatch instead of letting Lattigo rescale silently.
func (e *Evaluator) addSub(a, b *rlwe.Ciphertext, subtract bool) (*rlwe.Ciphertext, error) {
	if e == nil || e.eval == nil {
		return nil, errors.New("fhe: uninitialized evaluator")
	}
	if a == nil || b == nil {
		return nil, ErrInvalidCiphertext
	}
	targetLevel := min(a.Level(), b.Level())
	left := e.AlignLevel(a, targetLevel)
	right := e.AlignLevel(b, targetLevel)
	if !left.Scale.Equal(right.Scale) {
		return nil, fmt.Errorf("%w: log2 scales %.4f and %.4f", ErrScaleMismatch, left.Scale.Log2(), right.Scale.Log2())
	}
	if subtract {
		return e.eval.SubNew(left, right)
	}
	return e.eval.AddNew(left, right)
}

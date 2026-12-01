package fhe

import (
	"errors"
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

var ErrInvalidInput = errors.New("fhe: invalid plaintext input")

// Encryptor encodes and public-key encrypts scalars and vectors.
type Encryptor struct {
	params  ckks.Parameters
	encoder *ckks.Encoder
	enc     *rlwe.Encryptor
	maxAbs  float64
}

// Decryptor decrypts and decodes ciphertexts using the local secret key.
type Decryptor struct {
	params  ckks.Parameters
	encoder *ckks.Encoder
	dec     *rlwe.Decryptor
}

// NewEncryptor constructs an Encryptor bounded by parameter Q[0] headroom.
func NewEncryptor(pub PublicKeySet) *Encryptor {
	if pub.PK == nil || pub.Params.N() == 0 {
		return &Encryptor{}
	}
	headroom := math.Ldexp(float64(pub.Params.Q()[0]), -(pub.Params.LogDefaultScale() + 1))
	return NewEncryptorWithLimit(pub, headroom)
}

// NewEncryptorWithLimit constructs an Encryptor enforcing an explicit maxAbs bound.
func NewEncryptorWithLimit(pub PublicKeySet, maxAbs float64) *Encryptor {
	if pub.PK == nil || pub.Params.N() == 0 || maxAbs <= 0 || math.IsNaN(maxAbs) || math.IsInf(maxAbs, 0) {
		return &Encryptor{}
	}
	return &Encryptor{
		params:  pub.Params,
		encoder: ckks.NewEncoder(pub.Params),
		enc:     rlwe.NewEncryptor(pub.Params, pub.PK),
		maxAbs:  maxAbs,
	}
}

// NewDecryptor constructs a Decryptor bound to ks.SK.
func NewDecryptor(ks *KeySet) *Decryptor {
	if ks == nil || ks.SK == nil || ks.Params.N() == 0 {
		return &Decryptor{}
	}
	return &Decryptor{
		params:  ks.Params,
		encoder: ckks.NewEncoder(ks.Params),
		dec:     rlwe.NewDecryptor(ks.Params, ks.SK),
	}
}

// EncryptScalar encrypts x in slot 0 at MaxLevel and default scale.
func (e *Encryptor) EncryptScalar(x float64) (*rlwe.Ciphertext, error) {
	return e.EncryptAt([]float64{x}, e.params.MaxLevel(), e.params.DefaultScale())
}

// EncryptVector encrypts xs in slots 0..len(xs)-1 at MaxLevel and default scale.
func (e *Encryptor) EncryptVector(xs []float64) (*rlwe.Ciphertext, error) {
	return e.EncryptAt(xs, e.params.MaxLevel(), e.params.DefaultScale())
}

// EncryptAt encodes and encrypts xs at an explicit level and scale.
func (e *Encryptor) EncryptAt(xs []float64, level int, scale rlwe.Scale) (*rlwe.Ciphertext, error) {
	if e == nil || e.enc == nil || e.encoder == nil {
		return nil, errors.New("fhe: uninitialized encryptor")
	}
	if len(xs) == 0 || len(xs) > e.params.MaxSlots() {
		return nil, fmt.Errorf("%w: vector length %d out of range [1, %d]", ErrInvalidInput, len(xs), e.params.MaxSlots())
	}
	if level < 0 || level > e.params.MaxLevel() {
		return nil, fmt.Errorf("%w: level %d out of range [0, %d]", ErrInvalidInput, level, e.params.MaxLevel())
	}
	if scale.Cmp(rlwe.NewScale(0)) <= 0 {
		return nil, fmt.Errorf("%w: scale must be positive", ErrInvalidInput)
	}
	for i, v := range xs {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > e.maxAbs {
			return nil, fmt.Errorf("%w: value at index %d exceeds bounds", ErrInvalidInput, i)
		}
	}
	pt := ckks.NewPlaintext(e.params, level)
	pt.Scale = scale
	if err := e.encoder.Encode(xs, pt); err != nil {
		return nil, err
	}
	return e.enc.EncryptNew(pt)
}

// DecryptScalar returns slot 0 as a raw unrounded float64.
func (d *Decryptor) DecryptScalar(ct *rlwe.Ciphertext) (float64, error) {
	vals, err := d.DecryptVector(ct, 1)
	if err != nil {
		return 0, err
	}
	return vals[0], nil
}

// DecryptVector returns the first n decoded real slots without rounding.
func (d *Decryptor) DecryptVector(ct *rlwe.Ciphertext, n int) ([]float64, error) {
	if d == nil || d.dec == nil || d.encoder == nil {
		return nil, errors.New("fhe: uninitialized decryptor")
	}
	if ct == nil || ct.Degree() < 1 || ct.N() != d.params.N() {
		return nil, errors.New("fhe: invalid ciphertext for decryption")
	}
	if n <= 0 || n > d.params.MaxSlots() {
		return nil, fmt.Errorf("%w: decode length %d out of range [1, %d]", ErrInvalidInput, n, d.params.MaxSlots())
	}
	pt := d.dec.DecryptNew(ct)
	out := make([]float64, n)
	if err := d.encoder.Decode(pt, out); err != nil {
		return nil, err
	}
	return out, nil
}

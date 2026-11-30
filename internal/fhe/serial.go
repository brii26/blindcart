package fhe

import (
	"encoding"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/ring"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"

	"github.com/brii26/blindcart/internal/wire"
)

const (
	FormatVersion         = wire.FormatVersion
	lattigoModulePath     = "github.com/tuneinsight/lattigo/v6"
	defaultLattigoVersion = "v6.2.0"
)

var (
	ErrInvalidParams     = errors.New("fhe: invalid parameters")
	ErrInvalidKey        = errors.New("fhe: invalid key")
	ErrInvalidCiphertext = errors.New("fhe: invalid ciphertext")
)

// CTCheck specifies structural and parameter expectations when unmarshaling a ciphertext.
type CTCheck struct {
	Degree     int
	CheckLevel bool
	Level      int
	CheckScale bool
	Scale      rlwe.Scale
}

// safeReader implements Lattigo's buffer.Reader while breaking ReadUint*Slice EOF loops on truncated inputs.
type safeReader struct {
	buf       []byte
	off       int
	zeroPeeks int
}

func (r *safeReader) Read(p []byte) (int, error) {
	n := copy(p, r.buf[r.off:])
	r.off += n
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (r *safeReader) Size() int {
	return len(r.buf) - r.off
}

func (r *safeReader) Peek(n int) ([]byte, error) {
	if n < 0 || r.off+n > len(r.buf) {
		return nil, io.EOF
	}
	if n == 0 && r.off == len(r.buf) {
		r.zeroPeeks++
		if r.zeroPeeks > 2 {
			return nil, io.EOF
		}
	} else {
		r.zeroPeeks = 0
	}
	return r.buf[r.off : r.off+n], nil
}

func (r *safeReader) Discard(n int) (int, error) {
	if n < 0 || r.off+n > len(r.buf) {
		rem := len(r.buf) - r.off
		r.off = len(r.buf)
		return rem, io.EOF
	}
	r.off += n
	return n, nil
}

// LattigoVersion returns the pinned Lattigo module version from build metadata.
func LattigoVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return defaultLattigoVersion
	}
	for _, dep := range info.Deps {
		if dep.Path == lattigoModulePath && dep.Version != "" {
			return dep.Version
		}
	}
	return defaultLattigoVersion
}

func MarshalParams(p ckks.Parameters) ([]byte, error) {
	if p.N() == 0 {
		return nil, ErrInvalidParams
	}
	return p.MarshalBinary()
}

func UnmarshalParams(b []byte) (ckks.Parameters, error) {
	var p ckks.Parameters
	if err := runSafe(b, func(data []byte) error {
		return p.UnmarshalBinary(data)
	}); err != nil {
		return ckks.Parameters{}, fmt.Errorf("%w: %w", ErrInvalidParams, err)
	}
	if p.N() == 0 || p.MaxLevel() < 0 || p.RingType() != ring.Standard || !p.NTTFlag() {
		return ckks.Parameters{}, ErrInvalidParams
	}
	return p, nil
}

func MarshalSK(sk *rlwe.SecretKey) ([]byte, error) {
	if sk == nil {
		return nil, ErrInvalidKey
	}
	return sk.MarshalBinary()
}

func UnmarshalSK(params ckks.Parameters, b []byte) (*rlwe.SecretKey, error) {
	if params.N() == 0 {
		return nil, ErrInvalidParams
	}
	if len(b) != rlwe.NewSecretKey(params).BinarySize() {
		return nil, fmt.Errorf("%w: secret key size mismatch", ErrInvalidKey)
	}
	var sk rlwe.SecretKey
	if err := readSafe(b, sk.ReadFrom); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	if sk.LevelQ() != params.MaxLevel() || sk.LevelP() != params.MaxLevelP() ||
		sk.Value.Q.N() != params.N() || (params.MaxLevelP() >= 0 && sk.Value.P.N() != params.N()) {
		return nil, fmt.Errorf("%w: secret key does not match parameters", ErrInvalidKey)
	}
	return &sk, nil
}

func MarshalPK(pk *rlwe.PublicKey) ([]byte, error) {
	if pk == nil {
		return nil, ErrInvalidKey
	}
	return pk.MarshalBinary()
}

func UnmarshalPK(params ckks.Parameters, b []byte) (*rlwe.PublicKey, error) {
	if params.N() == 0 {
		return nil, ErrInvalidParams
	}
	if len(b) != rlwe.NewPublicKey(params).BinarySize() {
		return nil, fmt.Errorf("%w: public key size mismatch", ErrInvalidKey)
	}
	var pk rlwe.PublicKey
	if err := readSafe(b, pk.ReadFrom); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	if len(pk.Value) != 2 || pk.LevelQ() != params.MaxLevel() || pk.LevelP() != params.MaxLevelP() {
		return nil, fmt.Errorf("%w: public key does not match parameters", ErrInvalidKey)
	}
	for _, qp := range pk.Value {
		if qp.Q.N() != params.N() || (params.MaxLevelP() >= 0 && qp.P.N() != params.N()) {
			return nil, fmt.Errorf("%w: public key ring degree mismatch", ErrInvalidKey)
		}
	}
	return &pk, nil
}

func MarshalRLK(rlk *rlwe.RelinearizationKey) ([]byte, error) {
	if rlk == nil {
		return nil, ErrInvalidKey
	}
	return rlk.MarshalBinary()
}

func UnmarshalRLK(params ckks.Parameters, b []byte) (*rlwe.RelinearizationKey, error) {
	if params.N() == 0 {
		return nil, ErrInvalidParams
	}
	if len(b) != rlwe.NewRelinearizationKey(params).BinarySize() {
		return nil, fmt.Errorf("%w: relinearization key size mismatch", ErrInvalidKey)
	}
	var rlk rlwe.RelinearizationKey
	if err := readSafe(b, rlk.ReadFrom); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	if rlk.Degree() != 1 || rlk.LevelQ() != params.MaxLevel() || rlk.LevelP() != params.MaxLevelP() ||
		len(rlk.Value) == 0 || len(rlk.Value[0]) == 0 {
		return nil, fmt.Errorf("%w: relinearization key does not match parameters", ErrInvalidKey)
	}
	for _, row := range rlk.Value {
		for _, v := range row {
			if len(v) != 2 {
				return nil, fmt.Errorf("%w: malformed relinearization key", ErrInvalidKey)
			}
			for _, qp := range v {
				if qp.Q.N() != params.N() || (params.MaxLevelP() >= 0 && qp.P.N() != params.N()) {
					return nil, fmt.Errorf("%w: relinearization key ring degree mismatch", ErrInvalidKey)
				}
			}
		}
	}
	return &rlk, nil
}

func MarshalCT(ct *rlwe.Ciphertext) ([]byte, error) {
	if ct == nil {
		return nil, ErrInvalidCiphertext
	}
	return ct.MarshalBinary()
}

func UnmarshalCT(params ckks.Parameters, b []byte, check CTCheck) (*rlwe.Ciphertext, error) {
	if params.N() == 0 {
		return nil, ErrInvalidParams
	}
	wantDegree := check.Degree
	if wantDegree == 0 {
		wantDegree = 1
	}
	if wantDegree < 1 || len(b) > rlwe.NewCiphertext(params, wantDegree, params.MaxLevel()).BinarySize() {
		return nil, fmt.Errorf("%w: ciphertext size exceeds profile bound", ErrInvalidCiphertext)
	}
	var ct rlwe.Ciphertext
	if err := readSafe(b, ct.ReadFrom); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCiphertext, err)
	}
	if ct.MetaData == nil || !ct.IsNTT || ct.N() != params.N() || ct.Degree() != wantDegree ||
		len(ct.Value) != wantDegree+1 || ct.Level() < 0 || ct.Level() > params.MaxLevel() {
		return nil, fmt.Errorf("%w: ciphertext structure or context mismatch", ErrInvalidCiphertext)
	}
	if len(b) != rlwe.NewCiphertext(params, wantDegree, ct.Level()).BinarySize() {
		return nil, fmt.Errorf("%w: ciphertext size mismatch", ErrInvalidCiphertext)
	}
	for _, poly := range ct.Value {
		if poly.N() != params.N() || poly.Level() != ct.Level() {
			return nil, fmt.Errorf("%w: polynomial dimension mismatch", ErrInvalidCiphertext)
		}
	}
	if check.CheckLevel && ct.Level() != check.Level {
		return nil, fmt.Errorf("%w: got level %d, want %d", ErrInvalidCiphertext, ct.Level(), check.Level)
	}
	if check.CheckScale && !ct.Scale.Equal(check.Scale) {
		return nil, fmt.Errorf("%w: scale mismatch", ErrInvalidCiphertext)
	}
	return &ct, nil
}

// SizeOf returns the serialized binary length and canonical Base64 length of a Lattigo object.
func SizeOf(obj any) (binaryLen, base64Len int, err error) {
	m, ok := obj.(encoding.BinaryMarshaler)
	if !ok {
		return 0, 0, fmt.Errorf("fhe: unsupported type %T", obj)
	}
	b, err := m.MarshalBinary()
	if err != nil {
		return 0, 0, err
	}
	return len(b), base64.StdEncoding.EncodedLen(len(b)), nil
}

func readSafe(b []byte, fn func(io.Reader) (int64, error)) error {
	return runSafe(b, func(data []byte) error {
		sr := &safeReader{buf: data}
		if _, err := fn(sr); err != nil {
			return err
		}
		if sr.Size() != 0 {
			return errors.New("trailing bytes after payload")
		}
		return nil
	})
}

func runSafe(b []byte, fn func([]byte) error) (err error) {
	if len(b) == 0 {
		return errors.New("empty binary payload")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic during unmarshal: %v", r)
		}
	}()
	return fn(b)
}

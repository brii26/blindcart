package client

import (
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/keystore"
)

// CiphertextMeta captures level and scale metadata for GUI ciphertext previews.
type CiphertextMeta struct {
	Level    int
	LogScale float64
}

// Crypto abstracts client-side CKKS operations and imported keyset validation.
type Crypto interface {
	keystore.Validator
	GenerateKeys(profile config.Profile) (keystore.KeyMaterial, error)
	EncryptScalar(mat keystore.KeyMaterial, x float64) ([]byte, CiphertextMeta, error)
	EncryptVector(mat keystore.KeyMaterial, xs []float64) ([]byte, CiphertextMeta, error)
	DecryptScalar(mat keystore.KeyMaterial, ct []byte) (float64, CiphertextMeta, error)
	DecryptVector(mat keystore.KeyMaterial, ct []byte, n int) ([]float64, CiphertextMeta, error)
}

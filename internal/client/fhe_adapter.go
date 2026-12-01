package client

import (
	"errors"
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/keystore"
)

const importConsistencyTol = 1e-4

type fheProfileEntry struct {
	profile config.Profile
	params  ckks.Parameters
}

type fheCrypto struct {
	profiles map[string]fheProfileEntry
}

// NewFHECrypto returns a production Crypto adapter backed by internal/fhe.
func NewFHECrypto(profiles map[string]config.Profile) Crypto {
	entries := make(map[string]fheProfileEntry, len(profiles))
	for name, prof := range profiles {
		p, err := prof.Params()
		if err != nil {
			continue
		}
		entries[name] = fheProfileEntry{profile: prof, params: p}
	}
	return &fheCrypto{profiles: entries}
}

func (c *fheCrypto) matchProfile(paramsBytes []byte) (string, fheProfileEntry, error) {
	cand, err := fhe.UnmarshalParams(paramsBytes)
	if err != nil {
		return "", fheProfileEntry{}, err
	}
	for name, entry := range c.profiles {
		if cand.Equal(&entry.params) {
			return name, entry, nil
		}
	}
	return "", fheProfileEntry{}, errors.New("client: parameters do not match any configured profile")
}

func (c *fheCrypto) GenerateKeys(profile config.Profile) (keystore.KeyMaterial, error) {
	var params ckks.Parameters
	if entry, ok := c.profiles[profile.Name]; ok {
		params = entry.params
	} else {
		var err error
		params, err = profile.Params()
		if err != nil {
			return keystore.KeyMaterial{}, err
		}
	}
	ks, err := fhe.GenerateKeys(params)
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	paramsBytes, err := fhe.MarshalParams(ks.Params)
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	skBytes, err := fhe.MarshalSK(ks.SK)
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	pkBytes, err := fhe.MarshalPK(ks.PK)
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	rlkBytes, err := fhe.MarshalRLK(ks.RLK)
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	return keystore.KeyMaterial{
		Params:    paramsBytes,
		SecretKey: skBytes,
		PublicKey: pkBytes,
		RelinKey:  rlkBytes,
	}, nil
}

func (c *fheCrypto) ValidateImport(mat keystore.KeyMaterial) (string, error) {
	name, entry, err := c.matchProfile(mat.Params)
	if err != nil {
		return "", err
	}
	sk, err := fhe.UnmarshalSK(entry.params, mat.SecretKey)
	if err != nil {
		return "", err
	}
	pk, err := fhe.UnmarshalPK(entry.params, mat.PublicKey)
	if err != nil {
		return "", err
	}
	rlk, err := fhe.UnmarshalRLK(entry.params, mat.RelinKey)
	if err != nil {
		return "", err
	}

	ks := &fhe.KeySet{Params: entry.params, SK: sk, PK: pk, RLK: rlk}
	enc := fhe.NewEncryptorWithLimit(ks.Public(), entry.profile.MaxAbsValue)
	dec := fhe.NewDecryptor(ks)

	const testValue = 1234.5
	ct, err := enc.EncryptScalar(testValue)
	if err != nil {
		return "", fmt.Errorf("client: keypair consistency encrypt failed: %w", err)
	}
	got, err := dec.DecryptScalar(ct)
	if err != nil {
		return "", fmt.Errorf("client: keypair consistency decrypt failed: %w", err)
	}
	if math.IsNaN(got) || math.Abs(got-testValue) > importConsistencyTol {
		return "", fmt.Errorf("client: pk/sk pair consistency check failed (got %g, want %g)", got, testValue)
	}
	return name, nil
}

func (c *fheCrypto) EncryptScalar(mat keystore.KeyMaterial, x float64) ([]byte, CiphertextMeta, error) {
	enc, err := c.newEncryptor(mat)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	ct, err := enc.EncryptScalar(x)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	b, err := fhe.MarshalCT(ct)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	return b, ciphertextMeta(ct), nil
}

func (c *fheCrypto) EncryptVector(mat keystore.KeyMaterial, xs []float64) ([]byte, CiphertextMeta, error) {
	enc, err := c.newEncryptor(mat)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	ct, err := enc.EncryptVector(xs)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	b, err := fhe.MarshalCT(ct)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	return b, ciphertextMeta(ct), nil
}

func (c *fheCrypto) DecryptScalar(mat keystore.KeyMaterial, ctBytes []byte) (float64, CiphertextMeta, error) {
	ks, err := c.loadSecretKeySet(mat)
	if err != nil {
		return 0, CiphertextMeta{}, err
	}
	ct, err := fhe.UnmarshalCT(ks.Params, ctBytes, fhe.CTCheck{Degree: 1})
	if err != nil {
		return 0, CiphertextMeta{}, err
	}
	val, err := fhe.NewDecryptor(ks).DecryptScalar(ct)
	if err != nil {
		return 0, CiphertextMeta{}, err
	}
	return val, ciphertextMeta(ct), nil
}

func (c *fheCrypto) DecryptVector(mat keystore.KeyMaterial, ctBytes []byte, n int) ([]float64, CiphertextMeta, error) {
	ks, err := c.loadSecretKeySet(mat)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	ct, err := fhe.UnmarshalCT(ks.Params, ctBytes, fhe.CTCheck{Degree: 1})
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	vals, err := fhe.NewDecryptor(ks).DecryptVector(ct, n)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	return vals, ciphertextMeta(ct), nil
}

func (c *fheCrypto) newEncryptor(mat keystore.KeyMaterial) (*fhe.Encryptor, error) {
	_, entry, err := c.matchProfile(mat.Params)
	if err != nil {
		return nil, err
	}
	pk, err := fhe.UnmarshalPK(entry.params, mat.PublicKey)
	if err != nil {
		return nil, err
	}
	pub := fhe.PublicKeySet{Params: entry.params, PK: pk}
	return fhe.NewEncryptorWithLimit(pub, entry.profile.MaxAbsValue), nil
}

func (c *fheCrypto) loadSecretKeySet(mat keystore.KeyMaterial) (*fhe.KeySet, error) {
	_, entry, err := c.matchProfile(mat.Params)
	if err != nil {
		return nil, err
	}
	sk, err := fhe.UnmarshalSK(entry.params, mat.SecretKey)
	if err != nil {
		return nil, err
	}
	return &fhe.KeySet{Params: entry.params, SK: sk}, nil
}

func ciphertextMeta(ct *rlwe.Ciphertext) CiphertextMeta {
	logScale := 0.0
	if sf := ct.Scale.Float64(); sf > 0 {
		logScale = math.Log2(sf)
	}
	return CiphertextMeta{
		Level:    ct.Level(),
		LogScale: logScale,
	}
}

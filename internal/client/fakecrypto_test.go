package client

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/server"
)

type fakePairCrypto struct{}

var (
	_ Crypto        = fakePairCrypto{}
	_ server.Crypto = fakePairCrypto{}
)

type fakeCTPayload struct {
	Profile  string    `json:"profile"`
	Tag      string    `json:"tag"`
	Level    int       `json:"level"`
	LogScale float64   `json:"log_scale"`
	Values   []float64 `json:"values"`
	Padding  string    `json:"padding"`
}

func newTag() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func parseKeyTag(data []byte, expectedKind string) (profile, tag string, err error) {
	parts := strings.Split(string(data), ":")
	if len(parts) != 3 || parts[1] != expectedKind || parts[2] == "" {
		return "", "", errors.New("invalid key format")
	}
	if parts[0] != "P1" && parts[0] != "P2" {
		return "", "", fmt.Errorf("unsupported profile %q", parts[0])
	}
	return parts[0], parts[2], nil
}

func encodeFakeCT(profile, tag string, level int, logScale float64, values []float64) ([]byte, CiphertextMeta, error) {
	payload := fakeCTPayload{
		Profile:  profile,
		Tag:      tag,
		Level:    level,
		LogScale: logScale,
		Values:   values,
		Padding:  strings.Repeat("x", 48),
	}
	b, err := json.Marshal(payload)
	return b, CiphertextMeta{Level: level, LogScale: logScale}, err
}

func decodeFakeCT(ct []byte) (fakeCTPayload, error) {
	var payload fakeCTPayload
	if err := json.Unmarshal(ct, &payload); err != nil {
		return fakeCTPayload{}, server.ErrInvalidCiphertext
	}
	if len(payload.Values) == 0 || payload.Tag == "" {
		return fakeCTPayload{}, server.ErrInvalidCiphertext
	}
	return payload, nil
}

func (fakePairCrypto) GenerateKeys(profile config.Profile) (keystore.KeyMaterial, error) {
	tag, err := newTag()
	if err != nil {
		return keystore.KeyMaterial{}, err
	}
	return keystore.KeyMaterial{
		Params:    []byte(profile.Name),
		SecretKey: []byte(profile.Name + ":secret:" + tag),
		PublicKey: []byte(profile.Name + ":public:" + tag),
		RelinKey:  []byte(profile.Name + ":relin:" + tag),
	}, nil
}

func (fakePairCrypto) ValidateImport(mat keystore.KeyMaterial) (string, error) {
	profile := string(mat.Params)
	if profile != "P1" && profile != "P2" {
		return "", fmt.Errorf("unsupported profile %q", profile)
	}
	skProf, skTag, err := parseKeyTag(mat.SecretKey, "secret")
	if err != nil || skProf != profile {
		return "", errors.New("invalid secret key")
	}
	pkProf, pkTag, err := parseKeyTag(mat.PublicKey, "public")
	if err != nil || pkProf != profile {
		return "", errors.New("invalid public key")
	}
	rkProf, rkTag, err := parseKeyTag(mat.RelinKey, "relin")
	if err != nil || rkProf != profile {
		return "", errors.New("invalid relin key")
	}
	if skTag != pkTag || skTag != rkTag {
		return "", errors.New("keypair mismatch")
	}
	return profile, nil
}

func (fakePairCrypto) EncryptScalar(mat keystore.KeyMaterial, x float64) ([]byte, CiphertextMeta, error) {
	profile, tag, err := parseKeyTag(mat.PublicKey, "public")
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	return encodeFakeCT(profile, tag, 2, 36, []float64{x})
}

func (fakePairCrypto) EncryptVector(mat keystore.KeyMaterial, xs []float64) ([]byte, CiphertextMeta, error) {
	profile, tag, err := parseKeyTag(mat.PublicKey, "public")
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	return encodeFakeCT(profile, tag, 2, 36, xs)
}

func (fakePairCrypto) DecryptScalar(mat keystore.KeyMaterial, ct []byte) (float64, CiphertextMeta, error) {
	profile, tag, err := parseKeyTag(mat.SecretKey, "secret")
	if err != nil {
		return 0, CiphertextMeta{}, err
	}
	p, err := decodeFakeCT(ct)
	if err != nil {
		return 0, CiphertextMeta{}, err
	}
	if p.Profile != profile || p.Tag != tag {
		return 0, CiphertextMeta{}, errors.New("ciphertext does not match secret key")
	}
	return p.Values[0], CiphertextMeta{Level: p.Level, LogScale: p.LogScale}, nil
}

func (fakePairCrypto) DecryptVector(mat keystore.KeyMaterial, ct []byte, n int) ([]float64, CiphertextMeta, error) {
	profile, tag, err := parseKeyTag(mat.SecretKey, "secret")
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	p, err := decodeFakeCT(ct)
	if err != nil {
		return nil, CiphertextMeta{}, err
	}
	if p.Profile != profile || p.Tag != tag {
		return nil, CiphertextMeta{}, errors.New("ciphertext does not match secret key")
	}
	out := make([]float64, n)
	copy(out, p.Values)
	return out, CiphertextMeta{Level: p.Level, LogScale: p.LogScale}, nil
}

func (fakePairCrypto) ValidateActivation(params, pk, rlk, balance []byte) (string, error) {
	profile := string(params)
	if profile != "P1" && profile != "P2" {
		return "", server.ErrUnsupportedParams
	}
	pkProf, pkTag, err := parseKeyTag(pk, "public")
	if err != nil || pkProf != profile {
		return "", server.ErrInvalidKey
	}
	rkProf, rkTag, err := parseKeyTag(rlk, "relin")
	if err != nil || rkProf != profile || rkTag != pkTag {
		return "", server.ErrInvalidKey
	}
	p, err := decodeFakeCT(balance)
	if err != nil || p.Profile != profile || p.Tag != pkTag {
		return "", server.ErrInvalidCiphertext
	}
	return profile, nil
}

func (fakePairCrypto) Topup(k server.AccountKeys, balance, amount []byte) ([]byte, error) {
	_, pkTag, err := parseKeyTag(k.PublicKey, "public")
	if err != nil {
		return nil, server.ErrInvalidKey
	}
	bal, err := decodeFakeCT(balance)
	if err != nil || bal.Tag != pkTag {
		return nil, server.ErrInvalidCiphertext
	}
	amt, err := decodeFakeCT(amount)
	if err != nil || amt.Tag != pkTag {
		return nil, server.ErrInvalidCiphertext
	}
	out, _, err := encodeFakeCT(k.Profile, pkTag, bal.Level, bal.LogScale, []float64{bal.Values[0] + amt.Values[0]})
	return out, err
}

func (fakePairCrypto) Transact(k server.AccountKeys, balance, quantity, metadata []byte, in catalog.BillInput) ([]byte, []byte, error) {
	_, pkTag, err := parseKeyTag(k.PublicKey, "public")
	if err != nil {
		return nil, nil, server.ErrInvalidKey
	}
	bal, err := decodeFakeCT(balance)
	if err != nil || bal.Tag != pkTag {
		return nil, nil, server.ErrInvalidCiphertext
	}
	qty, err := decodeFakeCT(quantity)
	if err != nil || qty.Tag != pkTag {
		return nil, nil, server.ErrInvalidCiphertext
	}
	meta, err := decodeFakeCT(metadata)
	if err != nil || meta.Tag != pkTag {
		return nil, nil, server.ErrInvalidCiphertext
	}
	billVal := in.Price*qty.Values[0]*in.DiscountFactor - in.FixedDiscount
	billCT, _, err := encodeFakeCT(k.Profile, pkTag, 0, bal.LogScale, []float64{billVal})
	if err != nil {
		return nil, nil, err
	}
	newBalCT, _, err := encodeFakeCT(k.Profile, pkTag, 0, bal.LogScale, []float64{bal.Values[0] - billVal})
	if err != nil {
		return nil, nil, err
	}
	return billCT, newBalCT, nil
}

func (fakePairCrypto) BatchBills(k server.AccountKeys, quantities []byte, items []catalog.BillInput) ([]byte, error) {
	_, pkTag, err := parseKeyTag(k.PublicKey, "public")
	if err != nil {
		return nil, server.ErrInvalidKey
	}
	qty, err := decodeFakeCT(quantities)
	if err != nil || qty.Tag != pkTag || len(qty.Values) < len(items) {
		return nil, server.ErrInvalidCiphertext
	}
	bills := make([]float64, len(items))
	for i, in := range items {
		bills[i] = in.Price*qty.Values[i]*in.DiscountFactor - in.FixedDiscount
	}
	out, _, err := encodeFakeCT(k.Profile, pkTag, 0, qty.LogScale, bills)
	return out, err
}

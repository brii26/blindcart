package fhe

import (
	"errors"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

// KeySet holds client-side keys; SK must never leave the client device.
type KeySet struct {
	Params ckks.Parameters
	SK     *rlwe.SecretKey
	PK     *rlwe.PublicKey
	RLK    *rlwe.RelinearizationKey
}

// PublicKeySet holds the public context shared with the server.
type PublicKeySet struct {
	Params ckks.Parameters
	PK     *rlwe.PublicKey
	RLK    *rlwe.RelinearizationKey
}

// GenerateKeys creates a fresh CSPRNG secret, public, and relinearization key set.
func GenerateKeys(params ckks.Parameters) (*KeySet, error) {
	if params.N() == 0 || params.MaxLevel() < 0 {
		return nil, errors.New("fhe: invalid CKKS parameters")
	}
	kgen := rlwe.NewKeyGenerator(params)
	sk, pk := kgen.GenKeyPairNew()
	rlk := kgen.GenRelinearizationKeyNew(sk)
	return &KeySet{Params: params, SK: sk, PK: pk, RLK: rlk}, nil
}

// Public returns the shareable public keys without any secret key material.
func (k *KeySet) Public() PublicKeySet {
	if k == nil {
		return PublicKeySet{}
	}
	return PublicKeySet{Params: k.Params, PK: k.PK, RLK: k.RLK}
}

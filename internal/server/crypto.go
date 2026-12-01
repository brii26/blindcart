package server

import (
	"errors"

	"github.com/brii26/blindcart/internal/catalog"
)

type AccountKeys struct {
	Profile                     string
	Params, PublicKey, RelinKey []byte
}

// BillInput holds the public operands for bill evaluation.
type BillInput = catalog.BillInput

type Crypto interface {
	ValidateActivation(params, pk, rlk, balance []byte) (profile string, err error)
	Topup(k AccountKeys, balance, amount []byte) (newBalance []byte, err error)
	Transact(k AccountKeys, balance, quantity, metadata []byte, in BillInput) (bill, newBalance []byte, err error)
	BatchBills(k AccountKeys, quantities []byte, items []BillInput) (bills []byte, err error)
}

var (
	ErrInvalidCiphertext = errors.New("invalid ciphertext")
	ErrInvalidKey        = errors.New("invalid key")
	ErrUnsupportedParams = errors.New("unsupported parameters")
	ErrBatchTooLarge     = errors.New("batch too large")
)

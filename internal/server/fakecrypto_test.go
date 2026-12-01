package server

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/brii26/blindcart/internal/catalog"
)

type fakeCrypto struct{}

var _ Crypto = fakeCrypto{}

func fakeCiphertext(value float64) []byte {
	return binary.LittleEndian.AppendUint64(nil, math.Float64bits(value))
}

func fakeValue(data []byte) (float64, error) {
	if len(data) != 8 {
		return 0, ErrInvalidCiphertext
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(data)), nil
}

func (fakeCrypto) ValidateActivation(params, pk, rlk, balance []byte) (string, error) {
	profile := string(params)
	if profile != "P1" && profile != "P2" {
		return "", ErrUnsupportedParams
	}
	if !strings.HasPrefix(string(pk), profile+":public:") || !strings.HasPrefix(string(rlk), profile+":relin:") {
		return "", ErrInvalidKey
	}
	if _, err := fakeValue(balance); err != nil {
		return "", err
	}
	return profile, nil
}

func (fakeCrypto) Topup(_ AccountKeys, balance, amount []byte) ([]byte, error) {
	current, err := fakeValue(balance)
	if err != nil {
		return nil, err
	}
	addition, err := fakeValue(amount)
	if err != nil {
		return nil, err
	}
	return fakeCiphertext(current + addition), nil
}

func (fakeCrypto) Transact(_ AccountKeys, balance, quantity, metadata []byte, in catalog.BillInput) ([]byte, []byte, error) {
	current, err := fakeValue(balance)
	if err != nil {
		return nil, nil, err
	}
	count, err := fakeValue(quantity)
	if err != nil {
		return nil, nil, err
	}
	if _, err := fakeValue(metadata); err != nil {
		return nil, nil, err
	}
	bill := in.Price*count*in.DiscountFactor - in.FixedDiscount
	return fakeCiphertext(bill), fakeCiphertext(current - bill), nil
}

func (fakeCrypto) BatchBills(_ AccountKeys, quantities []byte, _ []catalog.BillInput) ([]byte, error) {
	if _, err := fakeValue(quantities); err != nil {
		return nil, err
	}
	return quantities, nil
}

package fhe

import (
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/server"
)

type profileEntry struct {
	profile config.Profile
	params  ckks.Parameters
}

type serverCrypto struct {
	profiles map[string]profileEntry
}

// NewServerCrypto constructs a production server.Crypto backed by the profile whitelist.
func NewServerCrypto(profiles map[string]config.Profile) server.Crypto {
	entries := make(map[string]profileEntry, len(profiles))
	for name, prof := range profiles {
		p, err := prof.Params()
		if err != nil {
			continue
		}
		entries[name] = profileEntry{profile: prof, params: p}
	}
	return &serverCrypto{profiles: entries}
}

func (s *serverCrypto) matchProfile(paramsBytes []byte) (string, profileEntry, error) {
	cand, err := UnmarshalParams(paramsBytes)
	if err != nil {
		return "", profileEntry{}, server.ErrUnsupportedParams
	}
	for name, entry := range s.profiles {
		if cand.Equal(&entry.params) {
			return name, entry, nil
		}
	}
	return "", profileEntry{}, server.ErrUnsupportedParams
}

func (s *serverCrypto) loadAccountContext(k server.AccountKeys) (PublicKeySet, error) {
	entry, ok := s.profiles[k.Profile]
	if !ok {
		return PublicKeySet{}, server.ErrUnsupportedParams
	}
	cand, err := UnmarshalParams(k.Params)
	if err != nil || !cand.Equal(&entry.params) {
		return PublicKeySet{}, server.ErrUnsupportedParams
	}
	pk, err := UnmarshalPK(entry.params, k.PublicKey)
	if err != nil {
		return PublicKeySet{}, server.ErrInvalidKey
	}
	rlk, err := UnmarshalRLK(entry.params, k.RelinKey)
	if err != nil {
		return PublicKeySet{}, server.ErrInvalidKey
	}
	return PublicKeySet{Params: entry.params, PK: pk, RLK: rlk}, nil
}

func (s *serverCrypto) ValidateActivation(paramsBytes, pkBytes, rlkBytes, balanceBytes []byte) (string, error) {
	name, entry, err := s.matchProfile(paramsBytes)
	if err != nil {
		return "", err
	}
	if _, err := UnmarshalPK(entry.params, pkBytes); err != nil {
		return "", server.ErrInvalidKey
	}
	if _, err := UnmarshalRLK(entry.params, rlkBytes); err != nil {
		return "", server.ErrInvalidKey
	}
	check := CTCheck{
		Degree:     1,
		CheckLevel: true,
		Level:      entry.params.MaxLevel(),
		CheckScale: true,
		Scale:      entry.params.DefaultScale(),
	}
	if _, err := UnmarshalCT(entry.params, balanceBytes, check); err != nil {
		return "", server.ErrInvalidCiphertext
	}
	return name, nil
}

func (s *serverCrypto) Topup(k server.AccountKeys, balanceBytes, amountBytes []byte) ([]byte, error) {
	pub, err := s.loadAccountContext(k)
	if err != nil {
		return nil, err
	}
	balCheck := CTCheck{Degree: 1, CheckScale: true, Scale: pub.Params.DefaultScale()}
	bal, err := UnmarshalCT(pub.Params, balanceBytes, balCheck)
	if err != nil {
		return nil, server.ErrInvalidCiphertext
	}
	amtCheck := CTCheck{Degree: 1, CheckLevel: true, Level: pub.Params.MaxLevel(), CheckScale: true, Scale: pub.Params.DefaultScale()}
	amt, err := UnmarshalCT(pub.Params, amountBytes, amtCheck)
	if err != nil {
		return nil, server.ErrInvalidCiphertext
	}
	updated, err := EvalTopup(pub, bal, amt)
	if err != nil {
		return nil, server.ErrInvalidCiphertext
	}
	return MarshalCT(updated)
}

func (s *serverCrypto) Transact(k server.AccountKeys, balanceBytes, quantityBytes, metadataBytes []byte, in server.BillInput) ([]byte, []byte, error) {
	pub, err := s.loadAccountContext(k)
	if err != nil {
		return nil, nil, err
	}
	balCheck := CTCheck{Degree: 1, CheckScale: true, Scale: pub.Params.DefaultScale()}
	bal, err := UnmarshalCT(pub.Params, balanceBytes, balCheck)
	if err != nil {
		return nil, nil, server.ErrInvalidCiphertext
	}
	inputCheck := CTCheck{Degree: 1, CheckLevel: true, Level: pub.Params.MaxLevel(), CheckScale: true, Scale: pub.Params.DefaultScale()}
	qty, err := UnmarshalCT(pub.Params, quantityBytes, inputCheck)
	if err != nil {
		return nil, nil, server.ErrInvalidCiphertext
	}
	if _, err := UnmarshalCT(pub.Params, metadataBytes, inputCheck); err != nil {
		return nil, nil, server.ErrInvalidCiphertext
	}
	res, err := EvalTransact(pub, bal, qty, in)
	if err != nil {
		return nil, nil, server.ErrInvalidCiphertext
	}
	billBytes, err := MarshalCT(res.Bill)
	if err != nil {
		return nil, nil, err
	}
	balBytes, err := MarshalCT(res.NewBalance)
	if err != nil {
		return nil, nil, err
	}
	return billBytes, balBytes, nil
}

func (s *serverCrypto) BatchBills(k server.AccountKeys, quantitiesBytes []byte, items []server.BillInput) ([]byte, error) {
	pub, err := s.loadAccountContext(k)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, server.ErrInvalidCiphertext
	}
	if len(items) > pub.Params.MaxSlots() {
		return nil, server.ErrBatchTooLarge
	}
	qtyCheck := CTCheck{Degree: 1, CheckLevel: true, Level: pub.Params.MaxLevel(), CheckScale: true, Scale: pub.Params.DefaultScale()}
	qty, err := UnmarshalCT(pub.Params, quantitiesBytes, qtyCheck)
	if err != nil {
		return nil, server.ErrInvalidCiphertext
	}
	batchItems := make([]BatchItem, len(items))
	for i, in := range items {
		batchItems[i] = BatchItem{Price: in.Price, DiscountFactor: in.DiscountFactor, FixedDiscount: in.FixedDiscount}
	}
	bills, _, err := EvalBatchBills(pub, qty, batchItems)
	if err != nil {
		return nil, server.ErrInvalidCiphertext
	}
	return MarshalCT(bills)
}

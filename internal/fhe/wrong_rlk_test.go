package fhe

import (
	"math"
	"testing"

	"github.com/brii26/blindcart/internal/server"
)

func TestWrongRLKU09(t *testing.T) {
	profiles := loadTestProfiles(t)
	p1 := mustParams(t, profiles["P1"])

	for _, tc := range []struct {
		name, p, other string
	}{
		{name: "P1", p: "P1", other: "P2"},
		{name: "P2", p: "P2", other: "P1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cur := mustParams(t, profiles[tc.p])
			other := mustParams(t, profiles[tc.other])
			rep, err := RunWrongRLKExperiment(tc.name, cur, other)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Control.MulErr != "" || rep.Control.MulAbsErr >= 0.01 ||
				rep.Control.BillErr != "" || rep.Control.BillAbsErr >= 0.01 {
				t.Fatalf("control failed: %+v", rep.Control)
			}
			if rep.WrongKeyPair.MulErr == "" && rep.WrongKeyPair.MulAbsErr <= 1 {
				t.Fatalf("wrong rlk mul unexpectedly accurate: %+v", rep.WrongKeyPair)
			}
			if rep.WrongKeyPair.BillErr == "" && rep.WrongKeyPair.BillAbsErr <= 1 {
				t.Fatalf("wrong rlk bill unexpectedly accurate: %+v", rep.WrongKeyPair)
			}
			if rep.CrossProfileLoad == "accepted" {
				t.Fatal("cross-profile RLK unmarshal should be rejected")
			}
			t.Logf("%s wrong rlk: mul=%g (err=%q) bill=%g (err=%q) cross_load=%q",
				tc.name, rep.WrongKeyPair.MulDecoded, rep.WrongKeyPair.MulErr,
				rep.WrongKeyPair.BillDecoded, rep.WrongKeyPair.BillErr, rep.CrossProfileLoad)
		})
	}

	// Verify ServerCrypto accepts format-valid (pk_A, rlk_B) and Transact corrupts the bill.
	sc := NewServerCrypto(profiles)
	ksA, _ := GenerateKeys(p1)
	ksB, _ := GenerateKeys(p1)
	paramsB, _ := MarshalParams(p1)
	pkAB, _ := MarshalPK(ksA.PK)
	rlkBB, _ := MarshalRLK(ksB.RLK)

	enc := NewEncryptor(ksA.Public())
	dec := NewDecryptor(ksA)
	balCT, _ := enc.EncryptScalar(100000)
	balB, _ := MarshalCT(balCT)
	qtyCT, _ := enc.EncryptScalar(2)
	qtyB, _ := MarshalCT(qtyCT)
	metaCT, _ := enc.EncryptVector([]float64{1, 2, 3})
	metaB, _ := MarshalCT(metaCT)

	prof, err := sc.ValidateActivation(paramsB, pkAB, rlkBB, balB)
	if err != nil || prof != "P1" {
		t.Fatalf("ValidateActivation(pkA, rlkB) = (%q, %v), want (P1, nil)", prof, err)
	}
	billB, _, err := sc.Transact(server.AccountKeys{
		Profile: "P1", Params: paramsB, PublicKey: pkAB, RelinKey: rlkBB,
	}, balB, qtyB, metaB, server.BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500})
	if err != nil {
		t.Fatalf("server Transact with rlkB returned error: %v", err)
	}
	billCT, err := UnmarshalCT(p1, billB, CTCheck{Degree: 1})
	if err != nil {
		t.Fatal(err)
	}
	billVal, _ := dec.DecryptScalar(billCT)
	if !math.IsNaN(billVal) && math.Abs(billVal-22000) <= 1 {
		t.Fatalf("server Transact with rlkB produced accurate bill=%v", billVal)
	}
}

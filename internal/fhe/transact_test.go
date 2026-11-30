package fhe

import (
	"math"
	"math/big"
	"testing"
)

func TestEvalTransactAnd50ChainedOps(t *testing.T) {
	profiles := loadTestProfiles(t)
	for _, name := range []string{"P1", "P2"} {
		t.Run(name, func(t *testing.T) {
			params := mustParams(t, profiles[name])
			ks, err := GenerateKeys(params)
			if err != nil {
				t.Fatal(err)
			}
			pub := ks.Public()
			enc := NewEncryptor(pub)
			dec := NewDecryptor(ks)

			bal, _ := enc.EncryptScalar(100000)
			qty, _ := enc.EncryptScalar(2)
			res, err := EvalTransact(pub, bal, qty, BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500})
			if err != nil {
				t.Fatal(err)
			}
			billVal, _ := dec.DecryptScalar(res.Bill)
			balVal, _ := dec.DecryptScalar(res.NewBalance)
			if math.Abs(billVal-22000) >= 0.01 || math.Abs(balVal-78000) >= 0.01 {
				t.Fatalf("reference bill=%v bal=%v, want 22000 / 78000", billVal, balVal)
			}
			if res.NewBalance.Level() != params.MaxLevel()-2 {
				t.Fatalf("balance level = %d, want %d", res.NewBalance.Level(), params.MaxLevel()-2)
			}
			if len(res.Trace) == 0 {
				t.Fatal("empty trace")
			}

			variants := []struct {
				bal, qty float64
				in       BillInput
			}{
				{1000, 2, BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500}},
				{100000, 3, BillInput{Price: 5000, DiscountFactor: 1, FixedDiscount: 0}},
				{100000, 4, BillInput{Price: 5000, DiscountFactor: 0.85, FixedDiscount: 0}},
				{100000, 1, BillInput{Price: 15000, DiscountFactor: 1, FixedDiscount: 500}},
			}
			for i, v := range variants {
				bCT, _ := enc.EncryptScalar(v.bal)
				qCT, _ := enc.EncryptScalar(v.qty)
				out, err := EvalTransact(pub, bCT, qCT, v.in)
				if err != nil {
					t.Fatalf("variant %d: %v", i, err)
				}
				refBill := ratBill(v.in.Price, v.qty, v.in.DiscountFactor, v.in.FixedDiscount)
				refBal := new(big.Rat).Sub(new(big.Rat).SetFloat64(v.bal), refBill)
				gotBill, _ := dec.DecryptScalar(out.Bill)
				gotBal, _ := dec.DecryptScalar(out.NewBalance)
				wantBillF, _ := refBill.Float64()
				wantBalF, _ := refBal.Float64()
				if math.Abs(gotBill-wantBillF) >= 0.01 || math.Abs(gotBal-wantBalF) >= 0.01 {
					t.Fatalf("variant %d: got (%v, %v), want (%v, %v)", i, gotBill, gotBal, wantBillF, wantBalF)
				}
			}

			curBal, _ := enc.EncryptScalar(500000)
			refCur := new(big.Rat).SetFloat64(500000)
			var maxErr float64
			for step := range 50 {
				if step%5 == 0 {
					amt, _ := enc.EncryptScalar(10000)
					curBal, err = EvalTopup(pub, curBal, amt)
					if err != nil {
						t.Fatalf("topup %d: %v", step, err)
					}
					refCur.Add(refCur, new(big.Rat).SetFloat64(10000))
				} else {
					q, _ := enc.EncryptScalar(1)
					in := BillInput{Price: 2000, DiscountFactor: 0.9, FixedDiscount: 100}
					out, err := EvalTransact(pub, curBal, q, in)
					if err != nil {
						t.Fatalf("transact %d: %v", step, err)
					}
					curBal = out.NewBalance
					refCur.Sub(refCur, ratBill(in.Price, 1, in.DiscountFactor, in.FixedDiscount))
				}
				if step > 0 && curBal.Level() != params.MaxLevel()-2 {
					t.Fatalf("step %d level = %d, want %d", step, curBal.Level(), params.MaxLevel()-2)
				}
				got, _ := dec.DecryptScalar(curBal)
				want, _ := refCur.Float64()
				if d := math.Abs(got - want); d > maxErr {
					maxErr = d
				}
			}
			t.Logf("%s 50 chained ops max abs error = %.6e", name, maxErr)
			if maxErr >= 0.01 {
				t.Fatalf("50 chained ops max abs error = %v >= 0.01", maxErr)
			}
		})
	}
}

func ratBill(price, qty, df, fixed float64) *big.Rat {
	p := new(big.Rat).SetFloat64(price)
	q := new(big.Rat).SetFloat64(qty)
	d := new(big.Rat).SetFloat64(df)
	k := new(big.Rat).SetFloat64(fixed)
	prod := new(big.Rat).Mul(new(big.Rat).Mul(p, q), d)
	return new(big.Rat).Sub(prod, k)
}

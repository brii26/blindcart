package fhe

import (
	"math"
	"math/big"
	"testing"
)

func TestEvalBatchBillsMatchesSingleAndZeroPads(t *testing.T) {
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

			items := []BatchItem{
				{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500},
				{Price: 8000, DiscountFactor: 1.0, FixedDiscount: 0},
				{Price: 15000, DiscountFactor: 0.85, FixedDiscount: 250},
				{Price: 5000, DiscountFactor: 0.5, FixedDiscount: 100},
				{Price: 20000, DiscountFactor: 0.9, FixedDiscount: 0},
				{Price: 3500, DiscountFactor: 1.0, FixedDiscount: 500},
				{Price: 9200, DiscountFactor: 0.95, FixedDiscount: 150},
				{Price: 11000, DiscountFactor: 0.8, FixedDiscount: 300},
			}
			qtys := []float64{2, 3, 1, 4, 2, 5, 3, 2}

			for _, n := range []int{2, 8} {
				qtyCT, err := enc.EncryptVector(qtys[:n])
				if err != nil {
					t.Fatal(err)
				}
				billsCT, trace, err := EvalBatchBills(pub, qtyCT, items[:n])
				if err != nil {
					t.Fatal(err)
				}
				if billsCT == nil || len(trace) == 0 || billsCT.Level() != params.MaxLevel()-2 {
					t.Fatalf("unexpected batch output: ct=%v level=%v trace=%d", billsCT != nil, billsCT.Level(), len(trace))
				}

				got, err := dec.DecryptVector(billsCT, n+4)
				if err != nil {
					t.Fatal(err)
				}
				for i := range n {
					ref := ratBill(items[i].Price, qtys[i], items[i].DiscountFactor, items[i].FixedDiscount)
					want, _ := ref.Float64()
					if math.Abs(got[i]-want) >= 0.01 {
						t.Fatalf("n=%d slot %d batch=%v, want=%v", n, i, got[i], want)
					}
					balCT, _ := enc.EncryptScalar(500000)
					qCT, _ := enc.EncryptScalar(qtys[i])
					singleRes, err := EvalTransact(pub, balCT, qCT, BillInput(items[i]))
					if err != nil {
						t.Fatal(err)
					}
					singleBill, _ := dec.DecryptScalar(singleRes.Bill)
					if math.Abs(got[i]-singleBill) >= 0.01 {
						t.Fatalf("n=%d slot %d batch=%v differs from single=%v", n, i, got[i], singleBill)
					}
				}
				for i := n; i < n+4; i++ {
					if math.Abs(got[i]) >= 0.01 {
						t.Fatalf("n=%d padding slot %d = %v, want ~0", n, i, got[i])
					}
				}
			}

			// Verify empty batch is rejected.
			qCT, _ := enc.EncryptScalar(1)
			if _, _, err := EvalBatchBills(pub, qCT, nil); err == nil {
				t.Fatal("empty batch succeeded, want error")
			}
			_ = new(big.Rat)
		})
	}
}

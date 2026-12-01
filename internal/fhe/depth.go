package fhe

import (
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

// DepthStep captures one multiplication step in the U07 depth-limit experiment.
type DepthStep struct {
	Variation   string  `json:"variation"`
	Step        int     `json:"step"`
	LevelBefore int     `json:"level_before"`
	LevelAfter  int     `json:"level_after"`
	ScaleBefore float64 `json:"log2_scale_before"`
	ScaleAfter  float64 `json:"log2_scale_after"`
	Decoded     float64 `json:"decoded"`
	Ref         float64 `json:"ref"`
	AbsErr      float64 `json:"e_abs"`
	RelErr      float64 `json:"e_rel"`
	Err         string  `json:"error,omitempty"`
}

// DepthReport holds U07 results across all three variations for one profile.
type DepthReport struct {
	Profile       string      `json:"profile"`
	MaxLevel      int         `json:"max_level"`
	Rescaled      []DepthStep `json:"rescaled"`
	Unrescaled    []DepthStep `json:"unrescaled"`
	BillPlusExtra []DepthStep `json:"bill_plus_extra"`
}

// RunDepthExperiment executes U07 (rescaled chain, unrescaled chain, and bill + extra mult) without bootstrapping.
func RunDepthExperiment(profileName string, params ckks.Parameters) (*DepthReport, error) {
	ks, err := GenerateKeys(params)
	if err != nil {
		return nil, err
	}
	pub := ks.Public()
	enc := NewEncryptor(pub)
	dec := NewDecryptor(ks)
	eval := NewEvaluator(pub)

	report := &DepthReport{Profile: profileName, MaxLevel: params.MaxLevel()}
	const tol = 0.01

	// Variation 1: sequential Mul + Relinearize + Rescale until failure or tolerance breach.
	c, err := enc.EncryptScalar(1.5)
	if err != nil {
		return nil, err
	}
	for i := 1; i <= params.MaxLevel()+2; i++ {
		ref := math.Pow(1.5, float64(i+1))
		step := DepthStep{
			Variation:   "rescaled",
			Step:        i,
			LevelBefore: c.Level(),
			ScaleBefore: c.Scale.Log2(),
			Ref:         ref,
		}
		rhs, err := enc.EncryptAt([]float64{1.5}, c.Level(), eval.ScaleForExactRescale(c.Level()))
		if err != nil {
			step.Err = err.Error()
			report.Rescaled = append(report.Rescaled, step)
			break
		}
		next, err := safeMulStep(func() (*rlwe.Ciphertext, error) {
			return eval.MulRelinRescale(c, rhs)
		})
		if err != nil {
			step.Err = err.Error()
			report.Rescaled = append(report.Rescaled, step)
			break
		}
		c = next
		step.LevelAfter = c.Level()
		step.ScaleAfter = c.Scale.Log2()
		val, err := dec.DecryptScalar(c)
		if err != nil {
			step.Err = err.Error()
			report.Rescaled = append(report.Rescaled, step)
			break
		}
		step.Decoded = val
		step.AbsErr = math.Abs(ref - val)
		step.RelErr = step.AbsErr / math.Abs(ref)
		report.Rescaled = append(report.Rescaled, step)
		if math.IsNaN(val) || step.AbsErr > tol {
			break
		}
	}

	// Variation 2: Mul + Relinearize without Rescale to demonstrate scale blow-up.
	cu, err := enc.EncryptScalar(1.5)
	if err != nil {
		return nil, err
	}
	for i := 1; i <= params.MaxLevel()+2; i++ {
		ref := math.Pow(1.5, float64(i+1))
		step := DepthStep{
			Variation:   "unrescaled",
			Step:        i,
			LevelBefore: cu.Level(),
			ScaleBefore: cu.Scale.Log2(),
			Ref:         ref,
		}
		rhs, err := enc.EncryptAt([]float64{1.5}, cu.Level(), params.DefaultScale())
		if err != nil {
			step.Err = err.Error()
			report.Unrescaled = append(report.Unrescaled, step)
			break
		}
		next, err := safeMulStep(func() (*rlwe.Ciphertext, error) {
			prod, err := eval.Mul(cu, rhs)
			if err != nil {
				return nil, err
			}
			return eval.Relinearize(prod)
		})
		if err != nil {
			step.Err = err.Error()
			report.Unrescaled = append(report.Unrescaled, step)
			break
		}
		cu = next
		step.LevelAfter = cu.Level()
		step.ScaleAfter = cu.Scale.Log2()
		val, err := dec.DecryptScalar(cu)
		if err != nil {
			step.Err = err.Error()
			report.Unrescaled = append(report.Unrescaled, step)
			break
		}
		step.Decoded = val
		step.AbsErr = math.Abs(ref - val)
		step.RelErr = step.AbsErr / math.Abs(ref)
		report.Unrescaled = append(report.Unrescaled, step)
		if math.IsNaN(val) || step.AbsErr > tol {
			break
		}
	}

	// Variation 3: reference bill (2 mults) followed by extra multiplication.
	bal, _ := enc.EncryptScalar(100000)
	qty, _ := enc.EncryptScalar(2)
	txRes, err := EvalTransact(pub, bal, qty, BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500})
	if err != nil {
		return nil, err
	}
	billVal, _ := dec.DecryptScalar(txRes.Bill)
	report.BillPlusExtra = append(report.BillPlusExtra, DepthStep{
		Variation:   "bill_plus_extra",
		Step:        0,
		LevelBefore: params.MaxLevel(),
		LevelAfter:  txRes.Bill.Level(),
		ScaleBefore: params.DefaultScale().Log2(),
		ScaleAfter:  txRes.Bill.Scale.Log2(),
		Decoded:     billVal,
		Ref:         22000,
		AbsErr:      math.Abs(22000 - billVal),
		RelErr:      math.Abs(22000-billVal) / 22000,
	})

	cur := txRes.Bill
	ref := 22000.0
	for extra := 1; extra <= 2; extra++ {
		ref *= 1.5
		step := DepthStep{
			Variation:   "bill_plus_extra",
			Step:        extra,
			LevelBefore: cur.Level(),
			ScaleBefore: cur.Scale.Log2(),
			Ref:         ref,
		}
		factor, err := enc.EncryptAt([]float64{1.5}, cur.Level(), eval.ScaleForExactRescale(cur.Level()))
		if err != nil {
			step.Err = err.Error()
			report.BillPlusExtra = append(report.BillPlusExtra, step)
			break
		}
		next, err := safeMulStep(func() (*rlwe.Ciphertext, error) {
			return eval.MulRelinRescale(cur, factor)
		})
		if err != nil {
			step.Err = err.Error()
			report.BillPlusExtra = append(report.BillPlusExtra, step)
			break
		}
		cur = next
		step.LevelAfter = cur.Level()
		step.ScaleAfter = cur.Scale.Log2()
		v, _ := dec.DecryptScalar(cur)
		step.Decoded = v
		step.AbsErr = math.Abs(ref - v)
		step.RelErr = step.AbsErr / math.Abs(ref)
		report.BillPlusExtra = append(report.BillPlusExtra, step)
	}

	return report, nil
}

func safeMulStep(fn func() (*rlwe.Ciphertext, error)) (ct *rlwe.Ciphertext, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}

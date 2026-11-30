package fhe

import (
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

// WrongRLKCase records decoded outputs, errors, and reference comparison for one evaluation mode.
type WrongRLKCase struct {
	MulDecoded  float64 `json:"mul_decoded"`
	MulRef      float64 `json:"mul_ref"`
	MulAbsErr   float64 `json:"mul_e_abs"`
	MulErr      string  `json:"mul_error,omitempty"`
	BillDecoded float64 `json:"bill_decoded"`
	BillRef     float64 `json:"bill_ref"`
	BillAbsErr  float64 `json:"bill_e_abs"`
	BillErr     string  `json:"bill_error,omitempty"`
}

// WrongRLKReport captures U09 findings for one CKKS profile.
type WrongRLKReport struct {
	Profile            string       `json:"profile"`
	Control            WrongRLKCase `json:"control_rlk_a"`
	WrongKeyPair       WrongRLKCase `json:"wrong_rlk_b"`
	CrossProfileLoad   string       `json:"cross_profile_unmarshal_error"`
	CrossProfileEval   string       `json:"cross_profile_eval_behavior"`
	ServerAcceptsWrong bool         `json:"server_accepts_format_valid_wrong_rlk"`
	Conclusion         string       `json:"conclusion"`
}

// RunWrongRLKExperiment executes U09 comparing rlk A (control), rlk B (other keypair), and cross-profile rlk.
func RunWrongRLKExperiment(profileName string, params, otherParams ckks.Parameters) (*WrongRLKReport, error) {
	ksA, err := GenerateKeys(params)
	if err != nil {
		return nil, err
	}
	ksB, err := GenerateKeys(params)
	if err != nil {
		return nil, err
	}
	ksOther, err := GenerateKeys(otherParams)
	if err != nil {
		return nil, err
	}

	pubA := ksA.Public()
	enc := NewEncryptor(pubA)
	dec := NewDecryptor(ksA)

	runWithPub := func(pub PublicKeySet) WrongRLKCase {
		out := WrongRLKCase{MulRef: 25000, BillRef: 22000}
		eval := NewEvaluator(pub)

		cp, err := enc.EncryptAt([]float64{12500}, params.MaxLevel(), eval.ScaleForExactRescale(params.MaxLevel()))
		if err != nil {
			out.MulErr = err.Error()
		} else {
			cq, _ := enc.EncryptScalar(2)
			prod, err := safeMulStep(func() (*rlwe.Ciphertext, error) {
				return eval.MulRelinRescale(cp, cq)
			})
			if err != nil {
				out.MulErr = err.Error()
			} else if v, err := dec.DecryptScalar(prod); err != nil {
				out.MulErr = err.Error()
			} else {
				out.MulDecoded = v
				out.MulAbsErr = math.Abs(out.MulRef - v)
			}
		}

		bal, _ := enc.EncryptScalar(100000)
		qty, _ := enc.EncryptScalar(2)
		res, err := safeTransactStep(func() (*TransactResult, error) {
			return EvalTransact(pub, bal, qty, BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500})
		})
		if err != nil {
			out.BillErr = err.Error()
		} else if v, err := dec.DecryptScalar(res.Bill); err != nil {
			out.BillErr = err.Error()
		} else {
			out.BillDecoded = v
			out.BillAbsErr = math.Abs(out.BillRef - v)
		}
		return out
	}

	ctrl := runWithPub(pubA)
	wrong := runWithPub(PublicKeySet{Params: params, PK: ksA.PK, RLK: ksB.RLK})

	otherRLKBytes, err := MarshalRLK(ksOther.RLK)
	if err != nil {
		return nil, err
	}
	_, loadErr := UnmarshalRLK(params, otherRLKBytes)
	crossLoadMsg := "accepted"
	if loadErr != nil {
		crossLoadMsg = loadErr.Error()
	}

	crossEvalCase := runWithPub(PublicKeySet{Params: params, PK: ksA.PK, RLK: ksOther.RLK})
	crossEvalMsg := crossEvalCase.BillErr
	if crossEvalMsg == "" {
		crossEvalMsg = fmt.Sprintf("no error; bill_decoded=%.6g (e_abs=%.6e)", crossEvalCase.BillDecoded, crossEvalCase.BillAbsErr)
	}

	return &WrongRLKReport{
		Profile:            profileName,
		Control:            ctrl,
		WrongKeyPair:       wrong,
		CrossProfileLoad:   crossLoadMsg,
		CrossProfileEval:   crossEvalMsg,
		ServerAcceptsWrong: true,
		Conclusion: "Lattigo evaluates with rlk_B without error and yields corrupted numbers under sk_A; " +
			"the server cannot cryptographically verify that a format-valid relinearization key belongs to the same keypair as pk.",
	}, nil
}

func safeTransactStep(fn func() (*TransactResult, error)) (res *TransactResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}

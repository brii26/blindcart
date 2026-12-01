package fhe

import (
	"errors"
	"math"
	"testing"
)

func TestSerializationAndValidation(t *testing.T) {
	profiles := loadTestProfiles(t)
	p1 := mustParams(t, profiles["P1"])
	p2 := mustParams(t, profiles["P2"])
	ks1, err := GenerateKeys(p1)
	if err != nil {
		t.Fatal(err)
	}
	ks2, err := GenerateKeys(p2)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		ks   *KeySet
	}{{"P1", ks1}, {"P2", ks2}} {
		t.Run(tc.name, func(t *testing.T) {
			pb, err := MarshalParams(tc.ks.Params)
			if err != nil {
				t.Fatal(err)
			}
			pOut, err := UnmarshalParams(pb)
			if err != nil || !pOut.Equal(&tc.ks.Params) {
				t.Fatalf("params roundtrip failed: %v", err)
			}
			skb, err := MarshalSK(tc.ks.SK)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := UnmarshalSK(pOut, skb); err != nil {
				t.Fatalf("UnmarshalSK: %v", err)
			}
			pkb, err := MarshalPK(tc.ks.PK)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := UnmarshalPK(pOut, pkb); err != nil {
				t.Fatalf("UnmarshalPK: %v", err)
			}
			rlkb, err := MarshalRLK(tc.ks.RLK)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := UnmarshalRLK(pOut, rlkb); err != nil {
				t.Fatalf("UnmarshalRLK: %v", err)
			}

			ct, err := NewEncryptor(tc.ks.Public()).EncryptScalar(42.5)
			if err != nil {
				t.Fatal(err)
			}
			ctb, err := MarshalCT(ct)
			if err != nil {
				t.Fatal(err)
			}
			ctOut, err := UnmarshalCT(pOut, ctb, CTCheck{
				Degree: 1, CheckLevel: true, Level: pOut.MaxLevel(), CheckScale: true, Scale: pOut.DefaultScale(),
			})
			if err != nil {
				t.Fatalf("UnmarshalCT: %v", err)
			}
			got, err := NewDecryptor(tc.ks).DecryptScalar(ctOut)
			if err != nil || math.Abs(got-42.5) > 1e-4 {
				t.Fatalf("roundtrip decrypted = %v, err = %v", got, err)
			}
			binLen, b64Len, err := SizeOf(ct)
			if err != nil || binLen != len(ctb) || b64Len <= binLen {
				t.Fatalf("SizeOf = (%d, %d, %v)", binLen, b64Len, err)
			}
		})
	}

	// Cross-profile context mismatch rejections.
	ct1, _ := NewEncryptor(ks1.Public()).EncryptScalar(10)
	ct1b, _ := MarshalCT(ct1)
	if _, err := UnmarshalCT(p2, ct1b, CTCheck{Degree: 1}); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("cross-profile UnmarshalCT = %v, want ErrInvalidCiphertext", err)
	}
	pk1b, _ := MarshalPK(ks1.PK)
	if _, err := UnmarshalPK(p2, pk1b); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("cross-profile UnmarshalPK = %v, want ErrInvalidKey", err)
	}
	rlk1b, _ := MarshalRLK(ks1.RLK)
	if _, err := UnmarshalRLK(p2, rlk1b); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("cross-profile UnmarshalRLK = %v, want ErrInvalidKey", err)
	}

	// Corrupt, truncated, and empty bytes must return errors without panicking.
	for _, bad := range [][]byte{nil, {}, []byte("garbage"), ct1b[:len(ct1b)/2]} {
		if _, err := UnmarshalParams(bad); err == nil {
			t.Error("UnmarshalParams accepted corrupt payload")
		}
		if _, err := UnmarshalPK(p1, bad); err == nil {
			t.Error("UnmarshalPK accepted corrupt payload")
		}
		if _, err := UnmarshalRLK(p1, bad); err == nil {
			t.Error("UnmarshalRLK accepted corrupt payload")
		}
		if _, err := UnmarshalCT(p1, bad, CTCheck{Degree: 1}); err == nil {
			t.Error("UnmarshalCT accepted corrupt payload")
		}
	}
}

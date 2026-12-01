package fhe

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"

	"github.com/brii26/blindcart/internal/config"
)

func loadTestProfiles(t *testing.T) map[string]config.Profile {
	t.Helper()
	profiles, _, err := config.LoadProfiles("../../config/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return profiles
}

func mustParams(t *testing.T, p config.Profile) ckks.Parameters {
	t.Helper()
	params, err := p.Params()
	if err != nil {
		t.Fatal(err)
	}
	return params
}

func TestGenerateKeysAndPublicIsolation(t *testing.T) {
	profiles := loadTestProfiles(t)
	for _, name := range []string{"P1", "P2"} {
		t.Run(name, func(t *testing.T) {
			params := mustParams(t, profiles[name])
			ks1, err := GenerateKeys(params)
			if err != nil {
				t.Fatal(err)
			}
			ks2, err := GenerateKeys(params)
			if err != nil {
				t.Fatal(err)
			}
			sk1, err := ks1.SK.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			sk2, err := ks2.SK.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(sk1, sk2) {
				t.Fatal("two GenerateKeys calls produced identical secret keys")
			}

			pub := ks1.Public()
			pubTyp := reflect.TypeOf(pub)
			for i := range pubTyp.NumField() {
				if pubTyp.Field(i).Type == reflect.TypeOf(&rlwe.SecretKey{}) || strings.Contains(strings.ToLower(pubTyp.Field(i).Name), "sk") {
					t.Fatalf("PublicKeySet exposes secret field %s", pubTyp.Field(i).Name)
				}
			}
			pkBytes, err := pub.PK.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(pkBytes, sk1) {
				t.Fatal("public key bytes match secret key bytes")
			}

			// Verify pk/sk encryption roundtrip directly with Lattigo before #5 lands.
			ecd := ckks.NewEncoder(params)
			pt := ckks.NewPlaintext(params, params.MaxLevel())
			if err := ecd.Encode([]float64{12345.67}, pt); err != nil {
				t.Fatal(err)
			}
			ct, err := rlwe.NewEncryptor(params, pub.PK).EncryptNew(pt)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]float64, 1)
			if err := ecd.Decode(rlwe.NewDecryptor(params, ks1.SK).DecryptNew(ct), out); err != nil {
				t.Fatal(err)
			}
			if math.Abs(out[0]-12345.67) >= 1e-6 {
				t.Fatalf("roundtrip = %.10f, diff = %g", out[0], math.Abs(out[0]-12345.67))
			}
		})
	}
}

package client

import (
	"math"
	"testing"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/keystore"
)

func TestFHECryptoRoundtripAndImportValidation(t *testing.T) {
	profiles, _, err := config.LoadProfiles("../../config/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	crypto := NewFHECrypto(profiles)

	matA, err := crypto.GenerateKeys(profiles["P1"])
	if err != nil {
		t.Fatalf("GenerateKeys P1 failed: %v", err)
	}
	if prof, err := crypto.ValidateImport(matA); err != nil || prof != "P1" {
		t.Fatalf("ValidateImport valid P1 = (%q, %v), want (P1, nil)", prof, err)
	}

	ct, meta, err := crypto.EncryptScalar(matA, 78000.25)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Level != 2 || math.Abs(meta.LogScale-36) > 0.5 {
		t.Fatalf("unexpected encrypt meta: %+v", meta)
	}
	got, decMeta, err := crypto.DecryptScalar(matA, ct)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-78000.25) > 1e-3 || decMeta.Level != 2 {
		t.Fatalf("DecryptScalar = (%v, %+v), want ~78000.25", got, decMeta)
	}

	// Mismatched secret key from another keypair must fail ValidateImport.
	matB, err := crypto.GenerateKeys(profiles["P1"])
	if err != nil {
		t.Fatal(err)
	}
	mismatched := keystore.KeyMaterial{
		Params:    matA.Params,
		SecretKey: matB.SecretKey,
		PublicKey: matA.PublicKey,
		RelinKey:  matA.RelinKey,
	}
	if prof, err := crypto.ValidateImport(mismatched); err == nil {
		t.Fatalf("ValidateImport accepted mismatched sk as %q", prof)
	}
}

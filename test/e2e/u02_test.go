//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestU02KeyAndSessionPersistence(t *testing.T) {
	result := Result{
		ID:       "U02",
		Category: "Key and session persistence",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs: map[string]any{
			"topup":        "100000",
			"transactions": []string{"P001 qty 2 COMBO", "P002 qty 1"},
		},
		Steps: []string{
			"Create, activate, topup, and run 2 transactions",
			"Export 4 key artifacts and record public key SHA-256",
			"Stop server and client, wipe client keystore, restart both",
			"Import 4 key artifacts and verify identical public key hash, balance, and history",
			"Verify restart persistence without deleting keystore",
		},
		Expected: "Balance, history, and public key hash stay identical after restart with and without re-import",
	}
	dir := scenariosDir(t)
	byProfile := map[string]any{}
	captures := []Capture{}

	t.Cleanup(func() {
		result.Pass = !t.Failed()
		result.Finished = time.Now()
		result.Actual = byProfile
		if err := Record(dir, result); err != nil {
			t.Error(err)
		}
		if len(captures) > 0 {
			if err := CaptureHTTP(dir, result.ID, captures); err != nil {
				t.Error(err)
			}
		}
	})

	for _, profile := range []string{"P1", "P2"} {
		t.Run(profile, func(t *testing.T) {
			env := StartEnv(t, profile)
			api := newLocalAPI(env.ClientURL)
			userID := "u02_" + strings.ToLower(profile)

			api.createAccount(t, userID, profile)
			api.activate(t, userID)
			api.topup(t, userID, "100000")
			api.transact(t, userID, "P001", "COMBO", 2)
			api.transact(t, userID, "P002", "", 1)

			balBefore := api.balance(t, userID)
			histBefore := api.transactions(t, userID)
			if len(histBefore.Transactions) != 2 {
				t.Fatalf("%s pre-restart transactions = %d, want 2", profile, len(histBefore.Transactions))
			}

			backupDir := t.TempDir()
			kinds := []string{"params", "secret", "public", "relin"}
			exportedNames := map[string]string{}
			for _, kind := range kinds {
				data, filename := api.exportFile(t, userID, kind)
				if err := os.WriteFile(filepath.Join(backupDir, filename), data, 0o600); err != nil {
					t.Fatal(err)
				}
				exportedNames[kind] = filename
			}
			pubBytesBefore, err := os.ReadFile(filepath.Join(backupDir, exportedNames["public"]))
			if err != nil {
				t.Fatal(err)
			}
			hashBefore := sha256Hex(pubBytesBefore)

			// Simulate closing client/server and wiping the client keystore while keeping server DB.
			env.Stop()
			if err := os.RemoveAll(env.KeysDir); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(env.KeysDir, 0o700); err != nil {
				t.Fatal(err)
			}

			env.RestartServer(t)
			env.RestartClient(t)
			api = newLocalAPI(env.ClientURL)

			importFiles := map[string][]byte{}
			for _, filename := range exportedNames {
				data, err := os.ReadFile(filepath.Join(backupDir, filename))
				if err != nil {
					t.Fatal(err)
				}
				importFiles[filename] = data
			}
			api.importAccount(t, userID, importFiles, false)

			pubBytesAfter, _ := api.exportFile(t, userID, "public")
			hashAfter := sha256Hex(pubBytesAfter)
			if hashBefore != hashAfter {
				t.Errorf("%s public key SHA-256 changed across export/import: before=%s after=%s", profile, hashBefore, hashAfter)
			}

			balAfter := api.balance(t, userID)
			histAfter := api.transactions(t, userID)

			balBeforeRat := parseDecryptedRat(t, balBefore.Balance.DecryptedRaw)
			balDiff, _ := computeErrors(t, balBeforeRat, balAfter.Balance.DecryptedRaw)
			if ok, tol := withinTol(balBeforeRat, balDiff); !ok {
				t.Errorf("%s post-import balance diff = %g > tol (%g) (before=%s after=%s)",
					profile, balDiff, tol, balBefore.Balance.DecryptedRaw, balAfter.Balance.DecryptedRaw)
			}
			if len(histAfter.Transactions) != len(histBefore.Transactions) {
				t.Fatalf("%s post-import history len = %d, want %d", profile, len(histAfter.Transactions), len(histBefore.Transactions))
			}
			for i := range histBefore.Transactions {
				b := histBefore.Transactions[i]
				a := histAfter.Transactions[i]
				if a.TransactionID != b.TransactionID || a.ProductCode != b.ProductCode ||
					a.Quantity != b.Quantity || a.DiscountCode != b.DiscountCode {
					t.Errorf("%s tx %d metadata mismatch after import: before=%+v after=%+v", profile, i, b, a)
				}
				bRat := parseDecryptedRat(t, b.Bill.DecryptedRaw)
				billDiff, _ := computeErrors(t, bRat, a.Bill.DecryptedRaw)
				if ok, tol := withinTol(bRat, billDiff); !ok {
					t.Errorf("%s tx %d bill diff = %g > tol (%g)", profile, i, billDiff, tol)
				}
			}

			// Variant B: restart server & client while keeping local keystore intact.
			keepID := "u02_keep_" + strings.ToLower(profile)
			api.createAccount(t, keepID, profile)
			api.activate(t, keepID)
			api.topup(t, keepID, "50000")
			api.transact(t, keepID, "P002", "", 1)

			keepBalBefore := api.balance(t, keepID)
			keepHistBefore := api.transactions(t, keepID)

			env.RestartServer(t)
			env.RestartClient(t)
			api = newLocalAPI(env.ClientURL)

			keepBalAfter := api.balance(t, keepID)
			keepHistAfter := api.transactions(t, keepID)
			keepBeforeRat := parseDecryptedRat(t, keepBalBefore.Balance.DecryptedRaw)
			keepBalDiff, _ := computeErrors(t, keepBeforeRat, keepBalAfter.Balance.DecryptedRaw)
			if ok, tol := withinTol(keepBeforeRat, keepBalDiff); !ok {
				t.Errorf("%s restart-without-wipe balance diff = %g > tol (%g)", profile, keepBalDiff, tol)
			}
			if len(keepHistAfter.Transactions) != len(keepHistBefore.Transactions) {
				t.Errorf("%s restart-without-wipe history len = %d, want %d", profile, len(keepHistAfter.Transactions), len(keepHistBefore.Transactions))
			}

			byProfile[profile] = map[string]any{
				"public_key_sha256_before": hashBefore,
				"public_key_sha256_after":  hashAfter,
				"balance_before_raw":       balBefore.Balance.DecryptedRaw,
				"balance_after_raw":        balAfter.Balance.DecryptedRaw,
				"balance_diff":             balDiff,
				"history_count":            len(histAfter.Transactions),
				"keep_keystore_diff":       keepBalDiff,
			}

			if profile == "P1" {
				captures = append(captures,
					Capture{
						Method: http.MethodGet,
						Path:   wire.APIPrefix + "/balance/" + userID,
						Status: http.StatusOK,
						Response: map[string]any{
							"user_id": balAfter.UserID,
							"balance": balAfter.Balance.Ciphertext.Preview,
						},
					},
					Capture{
						Method: http.MethodGet,
						Path:   wire.APIPrefix + "/transactions/" + userID,
						Status: http.StatusOK,
						Response: map[string]any{
							"user_id": histAfter.UserID,
							"count":   len(histAfter.Transactions),
						},
					},
				)
			}
		})
	}
}

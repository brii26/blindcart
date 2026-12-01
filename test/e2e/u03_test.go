//go:build e2e

package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/wire"
)

func TestU03UserIsolation(t *testing.T) {
	result := Result{
		ID:       "U03",
		Category: "User isolation",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs: map[string]any{
			"alice":  map[string]any{"topup": "100000", "transact": "P001 qty 2 COMBO"},
			"bob":    map[string]any{"topup": "5000", "transact": "P002 qty 3 HEMAT10"},
			"alice2": map[string]any{"topup": "100000", "cross_key_topup_with_bob_pk": "5000"},
		},
		Steps: []string{
			"Activate alice and bob with distinct keys and execute separate transactions",
			"Verify balances and histories are isolated",
			"Fetch alice encrypted balance and attempt decryption with bob sk",
			"Send cross-key topup encrypted with bob pk to alice2 and observe corruption",
		},
		Expected: "Accounts remain isolated, bob sk cannot recover alice balance, and cross-key topup is accepted by format check then corrupts alice2 balance",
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

	httpClient := &http.Client{Timeout: 30 * time.Second}

	for _, profile := range []string{"P1", "P2"} {
		t.Run(profile, func(t *testing.T) {
			env := StartEnv(t, profile)
			api := newLocalAPI(env.ClientURL)
			low := strings.ToLower(profile)
			alice := "u03_alice_" + low
			bob := "u03_bob_" + low

			api.createAccount(t, alice, profile)
			api.activate(t, alice)
			api.createAccount(t, bob, profile)
			api.activate(t, bob)

			api.topup(t, alice, "100000")
			aliceTx := api.transact(t, alice, "P001", "COMBO", 2)

			api.topup(t, bob, "5000")
			bobTx := api.transact(t, bob, "P002", "HEMAT10", 3)

			aliceBal := api.balance(t, alice)
			aliceHist := api.transactions(t, alice)
			bobBal := api.balance(t, bob)
			bobHist := api.transactions(t, bob)

			aliceExpBal := parseRat(t, "78000")
			aliceDiff, _ := computeErrors(t, aliceExpBal, aliceBal.Balance.DecryptedRaw)
			if ok, tol := withinTol(aliceExpBal, aliceDiff); !ok {
				t.Errorf("%s alice balance diff = %g > tol (%g)", profile, aliceDiff, tol)
			}
			if len(aliceHist.Transactions) != 1 || aliceHist.Transactions[0].ProductCode != "P001" ||
				aliceHist.Transactions[0].Quantity != 2 || aliceHist.Transactions[0].DiscountCode != "COMBO" {
				t.Fatalf("%s unexpected alice history: %+v", profile, aliceHist.Transactions)
			}

			bobExpBal := parseRat(t, "-16600")
			bobDiff, _ := computeErrors(t, bobExpBal, bobBal.Balance.DecryptedRaw)
			if ok, tol := withinTol(bobExpBal, bobDiff); !ok {
				t.Errorf("%s bob balance diff = %g > tol (%g)", profile, bobDiff, tol)
			}
			if !bobBal.Balance.Negative || !bobTx.Balance.Negative {
				t.Errorf("%s expected bob balance negative=true", profile)
			}
			if len(bobHist.Transactions) != 1 || bobHist.Transactions[0].ProductCode != "P002" ||
				bobHist.Transactions[0].Quantity != 3 || bobHist.Transactions[0].DiscountCode != "HEMAT10" {
				t.Fatalf("%s unexpected bob history: %+v", profile, bobHist.Transactions)
			}

			// Steps 4-6: Fetch alice's server ciphertext and decrypt locally using bob's secret key.
			res, err := httpClient.Get(env.ServerURL + wire.APIPrefix + "/balance/" + alice)
			if err != nil {
				t.Fatal(err)
			}
			var serverAliceBal wire.BalanceResponse
			err = json.NewDecoder(res.Body).Decode(&serverAliceBal)
			_ = res.Body.Close()
			if err != nil || res.StatusCode != http.StatusOK {
				t.Fatalf("%s fetch alice balance from server failed: status=%d err=%v", profile, res.StatusCode, err)
			}

			ctBytes, err := wire.DecodeB64Strict(serverAliceBal.Balance)
			if err != nil {
				t.Fatal(err)
			}
			_, bobMat, err := keystore.Load(env.KeysDir, bob)
			if err != nil {
				t.Fatal(err)
			}
			params, err := fhe.UnmarshalParams(bobMat.Params)
			if err != nil {
				t.Fatal(err)
			}
			bobSK, err := fhe.UnmarshalSK(params, bobMat.SecretKey)
			if err != nil {
				t.Fatal(err)
			}
			ct, err := fhe.UnmarshalCT(params, ctBytes, fhe.CTCheck{Degree: 1})
			if err != nil {
				t.Fatal(err)
			}

			wrongVal, wrongErr := fhe.NewDecryptor(&fhe.KeySet{Params: params, SK: bobSK}).DecryptScalar(ct)
			wrongKeyInfo := map[string]any{
				"error": nil,
			}
			if wrongErr != nil {
				wrongKeyInfo["error"] = wrongErr.Error()
			} else {
				wrongDiff := math.Abs(wrongVal - 78000)
				wrongKeyInfo["decrypted_raw"] = strconv.FormatFloat(wrongVal, 'g', 17, 64)
				wrongKeyInfo["diff_from_alice_true"] = wrongDiff
				if !math.IsNaN(wrongVal) && !math.IsInf(wrongVal, 0) && wrongDiff <= AbsTol*100 {
					t.Errorf("%s bob sk unexpectedly recovered alice balance: got %v (diff=%g)", profile, wrongVal, wrongDiff)
				}
			}

			// Step 7: Cross-key topup to separate account alice2 using bob's public key.
			alice2 := "u03_alice2_" + low
			api.createAccount(t, alice2, profile)
			api.activate(t, alice2)
			api.topup(t, alice2, "100000")

			bobPK, err := fhe.UnmarshalPK(params, bobMat.PublicKey)
			if err != nil {
				t.Fatal(err)
			}
			bobEncCT, err := fhe.NewEncryptor(fhe.PublicKeySet{Params: params, PK: bobPK}).EncryptScalar(5000)
			if err != nil {
				t.Fatal(err)
			}
			bobEncBytes, err := fhe.MarshalCT(bobEncCT)
			if err != nil {
				t.Fatal(err)
			}
			crossReq := wire.TopupRequest{
				UserID: alice2,
				Amount: base64.StdEncoding.EncodeToString(bobEncBytes),
			}
			crossBody, _ := json.Marshal(crossReq)
			crossRes, err := httpClient.Post(env.ServerURL+wire.APIPrefix+"/topup", "application/json", bytes.NewReader(crossBody))
			if err != nil {
				t.Fatal(err)
			}
			crossRespBytes, _ := io.ReadAll(crossRes.Body)
			_ = crossRes.Body.Close()
			if crossRes.StatusCode != http.StatusOK {
				t.Fatalf("%s cross-key topup status = %d, want 200: %s", profile, crossRes.StatusCode, string(crossRespBytes))
			}

			corruptedBal := api.balance(t, alice2)
			corruptedFloat, parseErr := strconv.ParseFloat(corruptedBal.Balance.DecryptedRaw, 64)
			if parseErr == nil && !math.IsNaN(corruptedFloat) && !math.IsInf(corruptedFloat, 0) && math.Abs(corruptedFloat-105000) <= AbsTol*100 {
				t.Errorf("%s expected alice2 balance corrupted after cross-key topup, got %v", profile, corruptedFloat)
			}

			byProfile[profile] = map[string]any{
				"alice_true_balance_raw": aliceBal.Balance.DecryptedRaw,
				"alice_bill_raw":         aliceTx.Bill.DecryptedRaw,
				"bob_true_balance_raw":   bobBal.Balance.DecryptedRaw,
				"bob_bill_raw":           bobTx.Bill.DecryptedRaw,
				"wrong_key_attempt":      wrongKeyInfo,
				"cross_key_topup": map[string]any{
					"server_status":         crossRes.StatusCode,
					"expected_if_same_key":  "105000",
					"corrupted_balance_raw": corruptedBal.Balance.DecryptedRaw,
				},
				"conclusion":        "Lattigo DecryptScalar returns garbage without error when using another user's sk; server accepts format-valid ciphertexts encrypted under another user's pk, corrupting the recipient's balance.",
				"integrity_finding": "CKKS ensures confidentiality against other users' secret keys but does not authenticate key ownership or ciphertext integrity.",
			}

			if profile == "P1" {
				captures = append(captures,
					Capture{
						Method: http.MethodGet,
						Path:   wire.APIPrefix + "/balance/" + alice,
						Status: http.StatusOK,
						Response: map[string]any{
							"user_id": serverAliceBal.UserID,
							"balance": aliceBal.Balance.Ciphertext.Preview,
						},
					},
					Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/topup",
						Status:  crossRes.StatusCode,
						Request: crossReq,
						Response: map[string]any{
							"user_id": alice2,
							"balance": corruptedBal.Balance.Ciphertext.Preview,
						},
					},
				)
			}
		})
	}
}

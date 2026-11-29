//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

func TestU06InsufficientBalance(t *testing.T) {
	result := Result{
		ID:       "U06",
		Category: "Insufficient balance",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs: map[string]any{
			"initial_topup":  "10000",
			"transact":       "P001 qty 2 no discount",
			"recovery_topup": "20000",
		},
		Steps: []string{
			"Activate and topup 10000",
			"Transact P001 qty 2 (bill 25000 > balance 10000)",
			"Verify negative balance (-15000) flagged by client on transact and CheckBalance",
			"Topup 20000 and verify positive balance (~5000) and history count 1",
		},
		Expected: "Server subtracts without balance check; client detects negative=true around -15000 then clears flag after recovery topup",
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
			userID := "u06_" + strings.ToLower(profile)

			api.createAccount(t, userID, profile)
			api.activate(t, userID)
			api.topup(t, userID, "10000")

			txResp := api.transact(t, userID, "P001", "", 2)
			billRat := parseRat(t, "25000")
			billAbs, _ := computeErrors(t, billRat, txResp.Bill.DecryptedRaw)
			if ok, tol := withinTol(billRat, billAbs); !ok {
				t.Errorf("%s bill abs_error = %g > tol (%g) (raw=%s)", profile, billAbs, tol, txResp.Bill.DecryptedRaw)
			}
			negRat := parseRat(t, "-15000")
			negAbs, _ := computeErrors(t, negRat, txResp.Balance.DecryptedRaw)
			if ok, tol := withinTol(negRat, negAbs); !ok {
				t.Errorf("%s overdraw balance abs_error = %g > tol (%g) (raw=%s)", profile, negAbs, tol, txResp.Balance.DecryptedRaw)
			}
			if !txResp.Balance.Negative {
				t.Errorf("%s expected negative=true after overdraw transact, got %+v", profile, txResp.Balance)
			}

			balResp := api.balance(t, userID)
			checkAbs, _ := computeErrors(t, negRat, balResp.Balance.DecryptedRaw)
			if ok, tol := withinTol(negRat, checkAbs); !ok {
				t.Errorf("%s CheckBalance abs_error = %g > tol (%g) (raw=%s)", profile, checkAbs, tol, balResp.Balance.DecryptedRaw)
			}
			if !balResp.Balance.Negative {
				t.Errorf("%s expected negative=true on CheckBalance, got %+v", profile, balResp.Balance)
			}

			recResp := api.topup(t, userID, "20000")
			recRat := parseRat(t, "5000")
			recAbs, _ := computeErrors(t, recRat, recResp.Balance.DecryptedRaw)
			if ok, tol := withinTol(recRat, recAbs); !ok {
				t.Errorf("%s recovery balance abs_error = %g > tol (%g) (raw=%s)", profile, recAbs, tol, recResp.Balance.DecryptedRaw)
			}
			if recResp.Balance.Negative {
				t.Errorf("%s expected negative=false after recovery topup, got %+v", profile, recResp.Balance)
			}

			hist := api.transactions(t, userID)
			if len(hist.Transactions) != 1 {
				t.Errorf("%s history len = %d, want 1", profile, len(hist.Transactions))
			}

			byProfile[profile] = map[string]any{
				"user_id":               userID,
				"bill_raw":              txResp.Bill.DecryptedRaw,
				"overdraw_balance_raw":  txResp.Balance.DecryptedRaw,
				"overdraw_negative":     txResp.Balance.Negative,
				"check_balance_raw":     balResp.Balance.DecryptedRaw,
				"check_negative":        balResp.Balance.Negative,
				"recovered_balance_raw": recResp.Balance.DecryptedRaw,
				"recovered_negative":    recResp.Balance.Negative,
				"history_count":         len(hist.Transactions),
			}

			if profile == "P1" {
				captures = append(captures,
					Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/transact",
						Status:  http.StatusCreated,
						Request: txResp.RequestJSON,
						Response: map[string]any{
							"transaction_id": txResp.TransactionID,
							"bill":           txResp.Bill.Ciphertext.Preview,
							"balance":        txResp.Balance.Ciphertext.Preview,
						},
					},
					Capture{
						Method: http.MethodGet,
						Path:   wire.APIPrefix + "/balance/" + userID,
						Status: http.StatusOK,
						Response: map[string]any{
							"user_id": balResp.UserID,
							"balance": balResp.Balance.Ciphertext.Preview,
						},
					},
				)
			}
		})
	}
}

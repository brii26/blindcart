//go:build e2e

package e2e

import (
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

func TestU01ActivateZeroBalance(t *testing.T) {
	result := Result{
		ID:       "U01",
		Category: "Activate zero balance",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs:   map[string]any{"initial_balance": "0"},
		Steps:    []string{"Create account", "Activate with encrypted 0", "CheckBalance and decrypt"},
		Expected: "Decrypted initial balance within AbsTol of 0 with undefined relative error",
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
			userID := "u01_" + strings.ToLower(profile)

			api.createAccount(t, userID, profile)
			act := api.activate(t, userID)
			bal := api.balance(t, userID)

			absErr, relErr := computeErrors(t, big.NewRat(0, 1), bal.Balance.DecryptedRaw)
			if absErr > AbsTol {
				t.Errorf("%s balance abs_error = %g > AbsTol (%g) (raw=%s)", profile, absErr, AbsTol, bal.Balance.DecryptedRaw)
			}
			if relErr != nil {
				t.Errorf("%s expected nil relative error for zero reference, got %v", profile, *relErr)
			}
			if bal.Balance.Negative {
				t.Errorf("%s initial balance unexpectedly flagged negative: %+v", profile, bal.Balance)
			}

			byProfile[profile] = map[string]any{
				"user_id":               userID,
				"activate_raw":          act.Balance.DecryptedRaw,
				"check_balance_raw":     bal.Balance.DecryptedRaw,
				"check_balance_display": bal.Balance.Display,
				"abs_error":             absErr,
				"rel_error":             relErr,
			}
			if profile == "P1" {
				captures = append(captures,
					Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/activate",
						Status:  http.StatusCreated,
						Request: act.RequestJSON,
						Response: map[string]any{
							"user_id": act.UserID,
							"status":  act.Status,
							"balance": act.Balance.Ciphertext.Preview,
						},
					},
					Capture{
						Method: http.MethodGet,
						Path:   wire.APIPrefix + "/balance/" + userID,
						Status: http.StatusOK,
						Response: map[string]any{
							"user_id": bal.UserID,
							"balance": bal.Balance.Ciphertext.Preview,
						},
					},
				)
			}
		})
	}
}

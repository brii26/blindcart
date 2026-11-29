//go:build e2e

package e2e

import (
	"encoding/json"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

type u04Dataset struct {
	Topups []string `json:"topups"`
}

func TestU04RepeatedTopups(t *testing.T) {
	raw, err := os.ReadFile("../../test/data/u04.json")
	if err != nil {
		t.Fatal(err)
	}
	var dataset u04Dataset
	if err := json.Unmarshal(raw, &dataset); err != nil {
		t.Fatal(err)
	}
	if len(dataset.Topups) != 10 {
		t.Fatalf("expected 10 topups in u04.json, got %d", len(dataset.Topups))
	}

	result := Result{
		ID:       "U04",
		Category: "Repeated topups",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs:   dataset,
		Steps:    []string{"Create and activate account", "Execute 10 sequential integer and decimal topups", "Compare each decrypted balance against exact big.Rat sum"},
		Expected: "Every topup balance matches exact rational reference within max(AbsTol, RelTol*|expected|) and requests omit plaintext amounts",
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
			userID := "u04_" + strings.ToLower(profile)

			api.createAccount(t, userID, profile)
			act := api.activate(t, userID)

			expected := big.NewRat(0, 1)
			steps := make([]map[string]any, 0, len(dataset.Topups))
			if profile == "P1" {
				captures = append(captures, Capture{
					Method:  http.MethodPost,
					Path:    wire.APIPrefix + "/activate",
					Status:  http.StatusCreated,
					Request: act.RequestJSON,
					Response: map[string]any{
						"user_id": act.UserID,
						"status":  act.Status,
						"balance": act.Balance.Ciphertext.Preview,
					},
				})
			}

			for i, amtStr := range dataset.Topups {
				expected.Add(expected, parseRat(t, amtStr))
				resp := api.topup(t, userID, amtStr)

				reqBytes, err := json.Marshal(resp.RequestJSON)
				if err != nil {
					t.Fatal(err)
				}
				if len(amtStr) >= 4 && strings.Contains(string(reqBytes), amtStr) {
					t.Errorf("%s step %d leaked plaintext topup amount %q in request JSON", profile, i+1, amtStr)
				}

				absErr, relErr := computeErrors(t, expected, resp.Balance.DecryptedRaw)
				if ok, tol := withinTol(expected, absErr); !ok {
					t.Errorf("%s step %d (%s): abs_error = %g > tol (%g) (expected=%s raw=%s)",
						profile, i+1, amtStr, absErr, tol, ratDecimal(expected), resp.Balance.DecryptedRaw)
				}
				steps = append(steps, map[string]any{
					"step":          i + 1,
					"amount":        amtStr,
					"expected":      ratDecimal(expected),
					"decrypted_raw": resp.Balance.DecryptedRaw,
					"display":       resp.Balance.Display,
					"abs_error":     absErr,
					"rel_error":     relErr,
				})
				if profile == "P1" && i < 2 {
					captures = append(captures, Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/topup",
						Status:  http.StatusOK,
						Request: resp.RequestJSON,
						Response: map[string]any{
							"user_id": resp.UserID,
							"balance": resp.Balance.Ciphertext.Preview,
						},
					})
				}
			}

			byProfile[profile] = map[string]any{
				"user_id":       userID,
				"final_balance": ratDecimal(expected),
				"steps":         steps,
			}
		})
	}
}

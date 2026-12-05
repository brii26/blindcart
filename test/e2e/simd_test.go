//go:build e2e

package e2e

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/client"
	"github.com/brii26/blindcart/internal/wire"
)

func TestSIMDBatchBills(t *testing.T) {
	cat, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	specItems := []struct {
		product, discount string
		qty               int
	}{
		{"P001", "COMBO", 2},
		{"P002", "HEMAT10", 3},
		{"P003", "POTONG500", 1},
		{"P004", "SETENGAH", 2},
		{"P001", "", 4},
		{"P002", "COMBO", 2},
		{"P003", "HEMAT10", 3},
		{"P004", "POTONG500", 1},
	}

	result := Result{
		ID:       "SIMD",
		Category: "Bonus SIMD batch bills",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Steps:    []string{"Activate account", "SnapshotDB", "Run n=2 and n=8 batch bills", "Verify slot correctness, zero padding, and unchanged DB"},
		Expected: "Every slot matches exact big.Rat within tolerance, padding slots are ~0, and DB snapshot stays unchanged",
	}
	dir := scenariosDir(t)
	byProfile := map[string]any{}
	var captures []Capture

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
			userID := "simd_" + strings.ToLower(profile)
			api.createAccount(t, userID, profile)
			api.activate(t, userID)

			before, err := SnapshotDB(env.DBPath)
			if err != nil {
				t.Fatal(err)
			}

			batchSummary := map[string]any{}
			for _, n := range []int{2, 8} {
				reqItems := make([]client.BatchBillLocalItemRequest, n)
				for i := range n {
					d := specItems[i].discount
					reqItems[i] = client.BatchBillLocalItemRequest{
						ProductCode:  specItems[i].product,
						DiscountCode: &d,
						Quantity:     json.Number(strconv.Itoa(specItems[i].qty)),
					}
				}
				resp := api.batchBills(t, userID, reqItems)
				if resp.N != n || len(resp.Slots) != n {
					t.Fatalf("%s n=%d got N=%d slots=%d", profile, n, resp.N, len(resp.Slots))
				}

				var maxAbs float64
				for i, slot := range resp.Slots {
					prod, _ := cat.Product(specItems[i].product)
					disc, _ := cat.Discount(specItems[i].discount)
					ref := calcBillRat(t, prod, specItems[i].qty, disc)
					absErr, _ := computeErrors(t, ref, slot.BillRaw)
					if ok, tol := withinTol(ref, absErr); !ok {
						t.Errorf("%s n=%d slot %d abs_error=%g > tol (%g)", profile, n, i, absErr, tol)
					}
					maxAbs = math.Max(maxAbs, absErr)
				}
				for _, pad := range resp.PaddingSlots {
					v, err := strconv.ParseFloat(pad.DecryptedRaw, 64)
					if err != nil || math.Abs(v) > AbsTol {
						t.Errorf("%s n=%d padding slot %d = %q (err=%v)", profile, n, pad.Slot, pad.DecryptedRaw, err)
					}
				}
				batchSummary[strconv.Itoa(n)] = map[string]any{"max_e_abs": maxAbs, "slots": n}

				if profile == "P1" && n == 2 {
					captures = append(captures, Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/bills/batch",
						Status:  http.StatusOK,
						Request: resp.RequestJSON,
						Response: map[string]any{
							"user_id": resp.UserID,
							"n":       resp.N,
							"bills":   resp.BillsCiphertext.Preview,
						},
					})
				}
			}

			after, err := SnapshotDB(env.DBPath)
			if err != nil {
				t.Fatal(err)
			}
			if before != after {
				t.Fatalf("%s database mutated by batch bills", profile)
			}
			byProfile[profile] = batchSummary
		})
	}
}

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

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/wire"
)

type u05Dataset struct {
	InitialTopup string `json:"initial_topup"`
	Transactions []struct {
		ProductCode  string `json:"product_code"`
		Quantity     int    `json:"quantity"`
		DiscountCode string `json:"discount_code"`
	} `json:"transactions"`
}

func TestU05TransactionsDiscountsHistory(t *testing.T) {
	raw, err := os.ReadFile("../../test/data/u05.json")
	if err != nil {
		t.Fatal(err)
	}
	var dataset u05Dataset
	if err := json.Unmarshal(raw, &dataset); err != nil {
		t.Fatal(err)
	}
	if len(dataset.Transactions) != 7 {
		t.Fatalf("expected 7 transactions in u05.json, got %d", len(dataset.Transactions))
	}
	cat, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}

	result := Result{
		ID:       "U05",
		Category: "Transactions, discounts, and history",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs:   dataset,
		Steps:    []string{"Activate and topup 1000000", "Execute 7 transactions across discount types", "Verify GetTransact order, ID recovery, and bills"},
		Expected: "Every bill, balance, and recovered history item matches exact big.Rat reference within max(AbsTol, RelTol*|expected|)",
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
			userID := "u05_" + strings.ToLower(profile)

			api.createAccount(t, userID, profile)
			api.activate(t, userID)
			api.topup(t, userID, dataset.InitialTopup)

			expectedBal := parseRat(t, dataset.InitialTopup)
			expectedBills := make([]*big.Rat, len(dataset.Transactions))
			rows := make([]map[string]any, 0, len(dataset.Transactions))

			for i, tx := range dataset.Transactions {
				prod, err := cat.Product(tx.ProductCode)
				if err != nil {
					t.Fatalf("tx %d product %s: %v", i+1, tx.ProductCode, err)
				}
				disc, err := cat.Discount(tx.DiscountCode)
				if err != nil {
					t.Fatalf("tx %d discount %s: %v", i+1, tx.DiscountCode, err)
				}
				expectedBill := calcBillRat(t, prod, tx.Quantity, disc)
				expectedBills[i] = expectedBill
				expectedBal = new(big.Rat).Sub(expectedBal, expectedBill)

				resp := api.transact(t, userID, tx.ProductCode, tx.DiscountCode, tx.Quantity)
				billAbs, billRel := computeErrors(t, expectedBill, resp.Bill.DecryptedRaw)
				balAbs, balRel := computeErrors(t, expectedBal, resp.Balance.DecryptedRaw)

				if ok, tol := withinTol(expectedBill, billAbs); !ok {
					t.Errorf("%s tx %d bill abs_error = %g > tol (%g) (expected=%s raw=%s)",
						profile, i+1, billAbs, tol, ratDecimal(expectedBill), resp.Bill.DecryptedRaw)
				}
				if ok, tol := withinTol(expectedBal, balAbs); !ok {
					t.Errorf("%s tx %d balance abs_error = %g > tol (%g) (expected=%s raw=%s)",
						profile, i+1, balAbs, tol, ratDecimal(expectedBal), resp.Balance.DecryptedRaw)
				}
				if expectedBal.Sign() < 0 && !resp.Balance.Negative {
					t.Errorf("%s tx %d expected negative balance flag for balance %s", profile, i+1, resp.Balance.DecryptedRaw)
				}

				rows = append(rows, map[string]any{
					"step":             i + 1,
					"product_code":     tx.ProductCode,
					"quantity":         tx.Quantity,
					"discount_code":    tx.DiscountCode,
					"expected_bill":    ratDecimal(expectedBill),
					"bill_raw":         resp.Bill.DecryptedRaw,
					"bill_abs_error":   billAbs,
					"bill_rel_error":   billRel,
					"expected_balance": ratDecimal(expectedBal),
					"balance_raw":      resp.Balance.DecryptedRaw,
					"balance_abs_err":  balAbs,
					"balance_rel_err":  balRel,
					"negative":         resp.Balance.Negative,
				})

				if profile == "P1" && tx.DiscountCode == "COMBO" && tx.ProductCode == "P001" {
					captures = append(captures, Capture{
						Method:  http.MethodPost,
						Path:    wire.APIPrefix + "/transact",
						Status:  http.StatusCreated,
						Request: resp.RequestJSON,
						Response: map[string]any{
							"transaction_id": resp.TransactionID,
							"bill":           resp.Bill.Ciphertext.Preview,
							"balance":        resp.Balance.Ciphertext.Preview,
						},
					})
				}
			}

			hist := api.transactions(t, userID)
			if len(hist.Transactions) != len(dataset.Transactions) {
				t.Fatalf("%s GetTransact len = %d, want %d", profile, len(hist.Transactions), len(dataset.Transactions))
			}
			for i, item := range hist.Transactions {
				tx := dataset.Transactions[i]
				if !item.ProductIDValid || !item.QuantityValid || !item.DiscountIDValid {
					t.Errorf("%s history %d failed ID recovery: prod=%v qty=%v disc=%v raw=%v",
						profile, i, item.ProductIDValid, item.QuantityValid, item.DiscountIDValid, item.MetadataRaw)
				}
				if item.ProductCode != tx.ProductCode || item.Quantity != tx.Quantity || item.DiscountCode != tx.DiscountCode {
					t.Errorf("%s history %d mismatch: got (%s,%d,%s), want (%s,%d,%s)",
						profile, i, item.ProductCode, item.Quantity, item.DiscountCode, tx.ProductCode, tx.Quantity, tx.DiscountCode)
				}
				histBillAbs, _ := computeErrors(t, expectedBills[i], item.Bill.DecryptedRaw)
				if ok, tol := withinTol(expectedBills[i], histBillAbs); !ok {
					t.Errorf("%s history %d bill abs_error = %g > tol (%g)", profile, i, histBillAbs, tol)
				}
			}

			if profile == "P1" {
				captures = append(captures, Capture{
					Method: http.MethodGet,
					Path:   wire.APIPrefix + "/transactions/" + userID,
					Status: http.StatusOK,
					Response: map[string]any{
						"user_id": hist.UserID,
						"count":   len(hist.Transactions),
						"sample": map[string]any{
							"transaction_id": hist.Transactions[0].TransactionID,
							"metadata":       hist.Transactions[0].MetadataPreview.Preview,
							"bill":           hist.Transactions[0].Bill.Ciphertext.Preview,
						},
					},
				})
			}

			byProfile[profile] = map[string]any{
				"user_id":       userID,
				"final_balance": ratDecimal(expectedBal),
				"history_count": len(hist.Transactions),
				"transactions":  rows,
			}
		})
	}
}

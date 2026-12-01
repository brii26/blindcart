package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func batchBills(accounts store.Store, crypto Crypto, products *catalog.Catalog, batchMax int) http.HandlerFunc {
	if batchMax <= 0 {
		batchMax = config.DefaultBatchMax
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			UserID string `json:"user_id"`
			Items  []struct {
				ProductCode  string  `json:"product_code"`
				DiscountCode *string `json:"discount_code"`
			} `json:"items"`
			Quantities string `json:"quantities"`
		}
		if !readJSON(w, r, &input, func() bool {
			if input.UserID == "" || input.Items == nil || input.Quantities == "" {
				return false
			}
			for _, item := range input.Items {
				if item.ProductCode == "" || item.DiscountCode == nil {
					return false
				}
			}
			return true
		}) {
			return
		}
		if !wire.ValidUserID(input.UserID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, input.UserID)
		if len(input.Items) == 0 {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Batch items must not be empty.")
			return
		}
		if len(input.Items) > batchMax {
			writeError(w, http.StatusBadRequest, wire.CodeBatchTooLarge, "The batch exceeds the configured item or slot capacity.")
			return
		}

		billInputs := make([]BillInput, len(input.Items))
		for i, item := range input.Items {
			product, err := products.Product(item.ProductCode)
			if err != nil {
				writeError(w, http.StatusBadRequest, wire.CodeUnknownProduct, "The product code is not in the catalog.")
				return
			}
			discount, err := products.Discount(*item.DiscountCode)
			if err != nil {
				writeError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount code is not in the catalog.")
				return
			}
			billing, err := products.BillInput(product, discount)
			if err != nil {
				writeError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount does not apply to this product.")
				return
			}
			billInputs[i] = billing
		}

		quantities, err := wire.DecodeB64Strict(input.Quantities)
		if err != nil {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidBase64, "A binary field is not valid standard Base64.")
			return
		}

		account, err := accounts.GetAccount(r.Context(), input.UserID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, wire.CodeAccountNotFound, "The account has not been activated.")
				return
			}
			writeInternalError(w)
			return
		}
		if crypto == nil {
			writeInternalError(w)
			return
		}
		keys := AccountKeys{
			Profile: account.Profile, Params: account.Params,
			PublicKey: account.PublicKey, RelinKey: account.RelinKey,
		}
		bills, err := crypto.BatchBills(keys, quantities, billInputs)
		if err != nil {
			writeCryptoError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(wire.BatchBillsResponse{
			UserID: input.UserID,
			N:      len(billInputs),
			Bills:  base64.StdEncoding.EncodeToString(bills),
		})
	}
}

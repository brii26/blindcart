package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

var errInvalidTransactionEncoding = errors.New("invalid Base64 transaction input")

func transact(accounts store.Store, crypto Crypto, products *catalog.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			wire.TransactRequest
			// An empty discount code is valid, but the field is required.
			DiscountCode *string `json:"discount_code"`
		}
		if !readJSON(w, r, &input, func() bool {
			return input.UserID != "" && input.ProductCode != "" && input.DiscountCode != nil &&
				input.Quantity != "" && input.Metadata != ""
		}) {
			return
		}
		if !wire.ValidUserID(input.UserID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, input.UserID)
		product, err := products.Product(input.ProductCode)
		if err != nil {
			writeError(w, http.StatusBadRequest, wire.CodeUnknownProduct, "The product code is not in the catalog.")
			return
		}
		discount, err := products.Discount(*input.DiscountCode)
		if err != nil {
			writeError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount code is not in the catalog.")
			return
		}
		billing, err := products.BillInput(product, discount)
		if err != nil {
			writeError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount does not apply to this product.")
			return
		}

		var transaction store.Transaction
		var newBalance []byte
		err = accounts.WithAccountLock(input.UserID, func() error {
			account, err := accounts.GetAccount(r.Context(), input.UserID)
			if err != nil {
				return err
			}
			quantity, err := wire.DecodeB64Strict(input.Quantity)
			if err != nil {
				return errInvalidTransactionEncoding
			}
			metadata, err := wire.DecodeB64Strict(input.Metadata)
			if err != nil {
				return errInvalidTransactionEncoding
			}
			if crypto == nil {
				return errors.New("crypto adapter unavailable")
			}
			keys := AccountKeys{
				Profile: account.Profile, Params: account.Params,
				PublicKey: account.PublicKey, RelinKey: account.RelinKey,
			}
			bill, balance, err := crypto.Transact(keys, account.Balance, quantity, metadata, billing)
			if err != nil {
				return err
			}
			id, err := uuid.NewRandom()
			if err != nil {
				return err
			}
			transaction = store.Transaction{
				ID: id.String(), UserID: input.UserID, ProductCode: product.Code,
				DiscountCode: discount.Code, Metadata: metadata, Bill: bill,
			}
			newBalance = balance
			return accounts.ApplyTransact(r.Context(), input.UserID, newBalance, transaction)
		})
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, wire.CodeAccountNotFound, "The account has not been activated.")
		case errors.Is(err, errInvalidTransactionEncoding):
			writeError(w, http.StatusBadRequest, wire.CodeInvalidBase64, "A binary field is not valid standard Base64.")
		case err != nil:
			writeCryptoError(w, err)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(wire.TransactResponse{
				TransactionID: transaction.ID,
				Bill:          base64.StdEncoding.EncodeToString(transaction.Bill),
				Balance:       base64.StdEncoding.EncodeToString(newBalance),
			})
		}
	}
}

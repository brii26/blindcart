package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

var errInvalidTopupAmount = errors.New("invalid Base64 topup amount")

func topup(accounts store.Store, crypto Crypto) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input wire.TopupRequest
		if !readJSON(w, r, &input, func() bool { return input.UserID != "" && input.Amount != "" }) {
			return
		}
		if !wire.ValidUserID(input.UserID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, input.UserID)

		var updated []byte
		err := accounts.WithAccountLock(input.UserID, func() error {
			account, err := accounts.GetAccount(r.Context(), input.UserID)
			if err != nil {
				return err
			}
			amount, err := wire.DecodeB64Strict(input.Amount)
			if err != nil {
				return errInvalidTopupAmount
			}
			if crypto == nil {
				return errors.New("crypto adapter unavailable")
			}
			keys := AccountKeys{
				Profile: account.Profile, Params: account.Params,
				PublicKey: account.PublicKey, RelinKey: account.RelinKey,
			}
			updated, err = crypto.Topup(keys, account.Balance, amount)
			if err != nil {
				return err
			}
			return accounts.UpdateBalance(r.Context(), input.UserID, updated)
		})
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, wire.CodeAccountNotFound, "The account has not been activated.")
		case errors.Is(err, errInvalidTopupAmount):
			writeError(w, http.StatusBadRequest, wire.CodeInvalidBase64, "A binary field is not valid standard Base64.")
		case err != nil:
			writeCryptoError(w, err)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(wire.BalanceResponse{
				UserID: input.UserID, Balance: base64.StdEncoding.EncodeToString(updated),
			})
		}
	}
}

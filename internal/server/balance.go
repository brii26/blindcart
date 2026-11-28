package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func checkBalance(accounts store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := r.PathValue("user_id")
		if !wire.ValidUserID(userID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, userID)
		account, err := accounts.GetAccount(r.Context(), userID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, wire.CodeAccountNotFound, "The account has not been activated.")
			return
		}
		if err != nil {
			writeInternalError(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(wire.BalanceResponse{
			UserID: userID, Balance: base64.StdEncoding.EncodeToString(account.Balance),
		})
	}
}

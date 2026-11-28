package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func getTransact(accounts store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := r.PathValue("user_id")
		if !wire.ValidUserID(userID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, userID)
		ctx := r.Context()
		if _, err := accounts.GetAccount(ctx, userID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, wire.CodeAccountNotFound, "The account has not been activated.")
				return
			}
			writeInternalError(w)
			return
		}
		rows, err := accounts.ListTransactions(ctx, userID)
		if err != nil {
			writeInternalError(w)
			return
		}
		transactions := make([]wire.Transaction, 0, len(rows))
		for _, row := range rows {
			transactions = append(transactions, wire.Transaction{
				TransactionID: row.ID,
				CreatedAt:     row.CreatedAt,
				Metadata:      base64.StdEncoding.EncodeToString(row.Metadata),
				Bill:          base64.StdEncoding.EncodeToString(row.Bill),
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(wire.TransactionsResponse{UserID: userID, Transactions: transactions})
	}
}

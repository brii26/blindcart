package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func activate(accounts store.Store, crypto Crypto) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			wire.ActivateRequest
			// Distinguish a missing or null version from an unsupported version of zero.
			FormatVersion *int `json:"format_version"`
		}
		if !readJSON(w, r, &input, func() bool {
			return input.FormatVersion != nil && input.UserID != "" && input.Params != "" &&
				input.PublicKey != "" && input.RelinKey != "" && input.Balance != ""
		}) {
			return
		}
		if !wire.ValidUserID(input.UserID) {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
			return
		}
		recordUserID(r, input.UserID)
		if *input.FormatVersion != wire.FormatVersion {
			writeError(w, http.StatusBadRequest, wire.CodeUnsupportedFormatVersion, "The format version is not supported.")
			return
		}

		account := store.Account{UserID: input.UserID, FormatVersion: *input.FormatVersion}
		for _, artifact := range []struct {
			value string
			field *[]byte
		}{
			{input.Params, &account.Params},
			{input.PublicKey, &account.PublicKey},
			{input.RelinKey, &account.RelinKey},
			{input.Balance, &account.Balance},
		} {
			decoded, err := wire.DecodeB64Strict(artifact.value)
			if err != nil {
				writeError(w, http.StatusBadRequest, wire.CodeInvalidBase64, "A binary field is not valid standard Base64.")
				return
			}
			*artifact.field = decoded
		}

		if crypto == nil {
			writeInternalError(w)
			return
		}
		profile, err := crypto.ValidateActivation(account.Params, account.PublicKey, account.RelinKey, account.Balance)
		if err != nil {
			writeCryptoError(w, err)
			return
		}
		account.Profile = profile

		if err := accounts.CreateAccount(r.Context(), account); err != nil {
			if errors.Is(err, store.ErrExists) {
				writeError(w, http.StatusConflict, wire.CodeAccountExists, "The user ID is already active.")
				return
			}
			writeInternalError(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(wire.ActivateResponse{
			UserID:  account.UserID,
			Status:  wire.StatusActive,
			Balance: input.Balance,
		})
	}
}

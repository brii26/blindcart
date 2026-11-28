package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

func TestCheckBalanceAfterActivation(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	input := activationFixture("alice", "P1")
	activation := activateRequest(t, handler, input)
	if activation.Code != http.StatusCreated || activation.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("activation response = %d %v", activation.Code, activation.Header())
	}

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, wire.APIPrefix+"/balance/alice", nil))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("balance response = %d %v", w.Code, w.Header())
	}
	var response wire.BalanceResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	stored, err := db.GetAccount(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(response.Balance)
	if err != nil || response.UserID != "alice" || response.Balance != input.Balance || !bytes.Equal(stored.Balance, ciphertext) {
		t.Fatalf("unexpected balance response %+v, error = %v", response, err)
	}
}

func TestCheckBalanceRejectsInvalidAndUnknownUsers(t *testing.T) {
	handler := NewHandler(activationStore(t), nil)
	for _, tc := range []struct {
		user string
		code wire.ErrorCode
	}{
		{"A!", wire.CodeInvalidField},
		{"missing", wire.CodeAccountNotFound},
	} {
		t.Run(tc.user, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, wire.APIPrefix+"/balance/"+tc.user, nil))
			assertError(t, w, tc.code.Status(), tc.code)
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("API error omitted no-store")
			}
		})
	}
}

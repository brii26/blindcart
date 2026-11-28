package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

func postTopup(t *testing.T, handler http.Handler, userID, amount string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(wire.TopupRequest{UserID: userID, Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/topup", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestTopupAccumulatesAndDoesNotLogCiphertext(t *testing.T) {
	db := activationStore(t)
	if w := activateRequest(t, NewHandler(db, fakeCrypto{}), activationFixture("alice", "P1")); w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}
	var logs bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+wire.APIPrefix+"/topup", topup(db, fakeCrypto{}))
	handler := requestMiddleware(slog.New(slog.NewJSONHandler(&logs, nil)), mux)
	for _, operation := range []struct{ amount, balance float64 }{{50000, 50000}, {25000.75, 75000.75}} {
		amount := base64.StdEncoding.EncodeToString(fakeCiphertext(operation.amount))
		w := postTopup(t, handler, "alice", amount)
		var got wire.BalanceResponse
		want := wire.BalanceResponse{UserID: "alice", Balance: base64.StdEncoding.EncodeToString(fakeCiphertext(operation.balance))}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || got != want {
			t.Fatalf("topup = %d %s, want %+v, decode error = %v", w.Code, w.Body, want, err)
		}
		if strings.Contains(logs.String(), amount) {
			t.Fatal("log contains the topup ciphertext")
		}
	}
	stored, err := db.GetAccount(t.Context(), "alice")
	if err != nil || !bytes.Equal(stored.Balance, fakeCiphertext(75000.75)) {
		t.Fatalf("stored balance = %v, error = %v", stored.Balance, err)
	}
}

func TestTopupErrorsPreserveBalance(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	if w := activateRequest(t, handler, activationFixture("alice", "P1")); w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}
	for _, tc := range []struct {
		user, amount string
		code         wire.ErrorCode
	}{
		{"A!", "YQ==", wire.CodeInvalidField},
		{"missing", "YQ==", wire.CodeAccountNotFound},
		{"alice", "YR==", wire.CodeInvalidBase64},
		{"alice", "YQ==", wire.CodeInvalidCiphertext},
	} {
		t.Run(string(tc.code), func(t *testing.T) {
			assertError(t, postTopup(t, handler, tc.user, tc.amount), tc.code.Status(), tc.code)
			stored, err := db.GetAccount(t.Context(), "alice")
			if err != nil || !bytes.Equal(stored.Balance, fakeCiphertext(0)) {
				t.Fatalf("stored balance = %v, error = %v", stored.Balance, err)
			}
		})
	}
}

func TestConcurrentTopups(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	if w := activateRequest(t, handler, activationFixture("alice", "P1")); w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}
	amount := base64.StdEncoding.EncodeToString(fakeCiphertext(1.25))
	t.Run("requests", func(t *testing.T) {
		for i := range 20 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				if w := postTopup(t, handler, "alice", amount); w.Code != http.StatusOK {
					t.Fatalf("topup = %d %s", w.Code, w.Body)
				}
			})
		}
	})
	stored, err := db.GetAccount(t.Context(), "alice")
	if err != nil || !bytes.Equal(stored.Balance, fakeCiphertext(25)) {
		t.Fatalf("stored balance = %v, error = %v", stored.Balance, err)
	}
}

package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

func fetchHistory(handler http.Handler, userID string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, wire.APIPrefix+"/transactions/"+userID, nil))
	return w
}

func readHistory(t *testing.T, w *httptest.ResponseRecorder, userID string) []wire.Transaction {
	t.Helper()
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("history = %d %v %s", w.Code, w.Header(), w.Body)
	}
	var response wire.TransactionsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.UserID != userID || response.Transactions == nil {
		t.Fatalf("unexpected history: %+v", response)
	}
	return response.Transactions
}

func TestGetTransactReturnsOrderedCiphertextsForRequestedAccount(t *testing.T) {
	db := activationStore(t)
	handler := NewHandlerWithCatalog(db, fakeCrypto{}, transactCatalog(t))
	for _, userID := range []string{"alice", "bob"} {
		if w := activateRequest(t, handler, activationFixture(userID, "P1")); w.Code != http.StatusCreated {
			t.Fatalf("activate %s = %d %s", userID, w.Code, w.Body)
		}
	}
	var want []wire.TransactResponse
	var metadata []string
	for i, discount := range []string{"COMBO", "", "HEMAT10"} {
		input := transactFixture()
		input.DiscountCode = discount
		input.Metadata = base64.StdEncoding.EncodeToString(fakeCiphertext(float64(i + 1)))
		w := postTransact(t, handler, input)
		var result wire.TransactResponse
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusCreated {
			t.Fatalf("transact = %d %s, error = %v", w.Code, w.Body, err)
		}
		want = append(want, result)
		metadata = append(metadata, input.Metadata)
	}

	w := fetchHistory(handler, "alice")
	history := readHistory(t, w, "alice")
	if len(history) != len(want) {
		t.Fatalf("history length = %d, want %d", len(history), len(want))
	}
	for i, item := range history {
		if item.TransactionID != want[i].TransactionID || item.Bill != want[i].Bill ||
			item.Metadata != metadata[i] || item.CreatedAt.IsZero() ||
			(i > 0 && item.CreatedAt.Before(history[i-1].CreatedAt)) {
			t.Fatalf("unexpected history item %d: %+v", i, item)
		}
	}
	if strings.Contains(w.Body.String(), "product_code") || strings.Contains(w.Body.String(), "discount_code") {
		t.Fatal("history contains open product or discount codes")
	}
	if records := readHistory(t, fetchHistory(handler, "bob"), "bob"); len(records) != 0 {
		t.Fatalf("bob's history contains %d records", len(records))
	}
}

func TestGetTransactInvalidOrInactiveAccount(t *testing.T) {
	handler := NewHandler(activationStore(t), nil)
	assertError(t, fetchHistory(handler, "A!"), http.StatusBadRequest, wire.CodeInvalidField)
	assertError(t, fetchHistory(handler, "missing"), http.StatusNotFound, wire.CodeAccountNotFound)
}

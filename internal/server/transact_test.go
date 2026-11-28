package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func transactFixture() wire.TransactRequest {
	return wire.TransactRequest{
		UserID: "alice", ProductCode: "P001", DiscountCode: "COMBO",
		Quantity: base64.StdEncoding.EncodeToString(fakeCiphertext(2)),
		Metadata: base64.StdEncoding.EncodeToString(fakeCiphertext(1)),
	}
}

func postTransact(t *testing.T, handler http.Handler, input any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/transact", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func transactCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	products, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	return products
}

func activateWithBalance(t *testing.T, accounts store.Store, balance float64) {
	t.Helper()
	input := activationFixture("alice", "P1")
	input.Balance = base64.StdEncoding.EncodeToString(fakeCiphertext(balance))
	if w := activateRequest(t, NewHandler(accounts, fakeCrypto{}), input); w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}
}

func TestTransactPersistsBillAndBalance(t *testing.T) {
	for _, tc := range []struct {
		name, discount         string
		opening, bill, closing float64
	}{
		{"reference", "COMBO", 100000, 22000, 78000},
		{"negative balance", "COMBO", 1000, 22000, -21000},
		{"no discount", "", 100000, 25000, 75000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := activationStore(t)
			activateWithBalance(t, db, tc.opening)
			input := transactFixture()
			input.DiscountCode = tc.discount
			w := postTransact(t, NewHandlerWithCatalog(db, fakeCrypto{}, transactCatalog(t)), input)
			var response wire.TransactResponse
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != http.StatusCreated {
				t.Fatalf("transact = %d %s, decode error = %v", w.Code, w.Body, err)
			}
			id, err := uuid.Parse(response.TransactionID)
			if err != nil || id.Version() != 4 {
				t.Fatalf("transaction ID %q is not a UUID v4", response.TransactionID)
			}
			if response.Bill != base64.StdEncoding.EncodeToString(fakeCiphertext(tc.bill)) ||
				response.Balance != base64.StdEncoding.EncodeToString(fakeCiphertext(tc.closing)) {
				t.Fatalf("unexpected ciphertext response %+v", response)
			}

			history := assertTransactionState(t, db, tc.closing, 1)
			row := history[0]
			if row.ID != response.TransactionID || row.ProductCode != input.ProductCode || row.DiscountCode != input.DiscountCode ||
				!bytes.Equal(row.Bill, fakeCiphertext(tc.bill)) || row.CreatedAt.IsZero() ||
				base64.StdEncoding.EncodeToString(row.Metadata) != input.Metadata {
				t.Fatalf("unexpected stored transaction %+v", row)
			}
		})
	}
}

func TestTransactRejectsInvalidRequests(t *testing.T) {
	db := activationStore(t)
	activateWithBalance(t, db, 100000)
	handler := NewHandlerWithCatalog(db, fakeCrypto{}, transactCatalog(t))
	for _, tc := range []struct {
		field string
		value any
		code  wire.ErrorCode
	}{
		{"user_id", "A!", wire.CodeInvalidField},
		{"user_id", "missing", wire.CodeAccountNotFound},
		{"product_code", "missing", wire.CodeUnknownProduct},
		{"discount_code", "missing", wire.CodeUnknownDiscount},
		{"discount_code", nil, wire.CodeInvalidJSON},
		{"quantity", "YR==", wire.CodeInvalidBase64},
		{"quantity", "YQ==", wire.CodeInvalidCiphertext},
		{"metadata", "YR==", wire.CodeInvalidBase64},
		{"metadata", "YQ==", wire.CodeInvalidCiphertext},
	} {
		t.Run(tc.field+"/"+string(tc.code), func(t *testing.T) {
			input := transactFixture()
			fields := map[string]any{"user_id": input.UserID, "product_code": input.ProductCode, "discount_code": input.DiscountCode,
				"quantity": input.Quantity, "metadata": input.Metadata}
			if tc.value == nil {
				delete(fields, tc.field)
			} else {
				fields[tc.field] = tc.value
			}
			assertError(t, postTransact(t, handler, fields), tc.code.Status(), tc.code)
			assertTransactionState(t, db, 100000, 0)
		})
	}
}

func TestTransactRollsBackWhenHistoryInsertFails(t *testing.T) {
	db := activationStore(t)
	activateWithBalance(t, db, 100000)
	existing := store.Transaction{ID: "existing", ProductCode: "P001", Metadata: fakeCiphertext(1), Bill: fakeCiphertext(10)}
	if err := db.ApplyTransact(t.Context(), "alice", fakeCiphertext(100000), existing); err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithCatalog(duplicateTransactionID{Store: db, id: existing.ID}, fakeCrypto{}, transactCatalog(t))
	assertError(t, postTransact(t, handler, transactFixture()), http.StatusInternalServerError, wire.CodeInternal)
	history := assertTransactionState(t, db, 100000, 1)
	if history[0].ID != existing.ID || !bytes.Equal(history[0].Bill, existing.Bill) {
		t.Fatalf("existing history changed: %+v", history)
	}
}

type duplicateTransactionID struct {
	store.Store
	id string
}

func (s duplicateTransactionID) ApplyTransact(ctx context.Context, userID string, balance []byte, transaction store.Transaction) error {
	transaction.ID = s.id
	return s.Store.ApplyTransact(ctx, userID, balance, transaction)
}

func assertTransactionState(t *testing.T, db store.Store, balance float64, transactions int) []store.Transaction {
	t.Helper()
	account, err := db.GetAccount(t.Context(), "alice")
	if err != nil || !bytes.Equal(account.Balance, fakeCiphertext(balance)) {
		t.Fatalf("stored balance = %v, error = %v", account.Balance, err)
	}
	history, err := db.ListTransactions(t.Context(), "alice")
	if err != nil || len(history) != transactions {
		t.Fatalf("stored history length = %d, want %d, error = %v", len(history), transactions, err)
	}
	return history
}

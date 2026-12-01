package server_test

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func TestBatchBillsEndpointWithRealCKKS(t *testing.T) {
	profiles, _, err := config.LoadProfiles("../../config/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	products, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	const batchMax = 8
	handler := server.NewHandlerWithBatchMax(db, fhe.NewServerCrypto(profiles), products, batchMax)
	params, err := profiles["P1"].Params()
	if err != nil {
		t.Fatal(err)
	}
	ks, err := fhe.GenerateKeys(params)
	if err != nil {
		t.Fatal(err)
	}
	pub := ks.Public()
	enc := fhe.NewEncryptor(pub)
	dec := fhe.NewDecryptor(ks)

	paramsB, _ := fhe.MarshalParams(params)
	pkB, _ := fhe.MarshalPK(ks.PK)
	rlkB, _ := fhe.MarshalRLK(ks.RLK)
	zeroCT, _ := enc.EncryptScalar(0)
	zeroB, _ := fhe.MarshalCT(zeroCT)

	doJSON := func(path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	if w := doJSON("/activate", wire.ActivateRequest{
		FormatVersion: wire.FormatVersion, UserID: "alice",
		Params: wire.EncodeB64(paramsB), PublicKey: wire.EncodeB64(pkB),
		RelinKey: wire.EncodeB64(rlkB), Balance: wire.EncodeB64(zeroB),
	}); w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}

	beforeAcc, err := db.GetAccount(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}

	qtyVec, _ := enc.EncryptVector([]float64{2, 1})
	qtyB, _ := fhe.MarshalCT(qtyVec)
	w := doJSON("/bills/batch", wire.BatchBillsRequest{
		UserID: "alice",
		Items: []wire.BatchBillItem{
			{ProductCode: "P001", DiscountCode: "COMBO"},
			{ProductCode: "P002", DiscountCode: ""},
		},
		Quantities: wire.EncodeB64(qtyB),
	})
	if w.Code != http.StatusOK {
		t.Fatalf("batch = %d %s", w.Code, w.Body)
	}
	var resp wire.BatchBillsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.UserID != "alice" || resp.N != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	billsCT, err := fhe.UnmarshalCT(params, mustB64(t, resp.Bills), fhe.CTCheck{Degree: 1})
	if err != nil {
		t.Fatal(err)
	}
	got, err := dec.DecryptVector(billsCT, 4)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := products.Product("P002")
	if math.Abs(got[0]-22000) > 0.01 || math.Abs(got[1]-p2.Price) > 0.01 {
		t.Fatalf("batch bills = %v, want [22000, %v]", got[:2], p2.Price)
	}
	if math.Abs(got[2]) > 0.01 || math.Abs(got[3]) > 0.01 {
		t.Fatalf("padding slots = %v, want ~0", got[2:4])
	}

	// Verify DB balance and history remain completely unchanged.
	afterAcc, err := db.GetAccount(t.Context(), "alice")
	if err != nil || !bytes.Equal(beforeAcc.Balance, afterAcc.Balance) {
		t.Fatalf("balance changed after batch bills: err=%v", err)
	}
	hist, err := db.ListTransactions(t.Context(), "alice")
	if err != nil || len(hist) != 0 {
		t.Fatalf("history mutated after batch bills: len=%d err=%v", len(hist), err)
	}

	// Empty items and > batchMax must return 400.
	if w := doJSON("/bills/batch", wire.BatchBillsRequest{
		UserID: "alice", Items: []wire.BatchBillItem{}, Quantities: wire.EncodeB64(qtyB),
	}); w.Code != http.StatusBadRequest {
		t.Fatalf("n=0 status = %d, want 400", w.Code)
	}

	tooMany := make([]wire.BatchBillItem, batchMax+1)
	for i := range tooMany {
		tooMany[i] = wire.BatchBillItem{ProductCode: "P001", DiscountCode: ""}
	}
	w = doJSON("/bills/batch", wire.BatchBillsRequest{
		UserID: "alice", Items: tooMany, Quantities: wire.EncodeB64(qtyB),
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("n>max status = %d %s, want 400", w.Code, w.Body)
	}
	var errResp wire.ErrorResponse
	_ = json.Unmarshal(w.Body.Bytes(), &errResp)
	if errResp.Error.Code != wire.CodeBatchTooLarge {
		t.Fatalf("error code = %s, want %s", errResp.Error.Code, wire.CodeBatchTooLarge)
	}

	// Inactive account returns 404.
	if w := doJSON("/bills/batch", wire.BatchBillsRequest{
		UserID: "missing", Items: []wire.BatchBillItem{{ProductCode: "P001", DiscountCode: ""}}, Quantities: wire.EncodeB64(qtyB),
	}); w.Code != http.StatusNotFound {
		t.Fatalf("inactive user status = %d, want 404", w.Code)
	}
}

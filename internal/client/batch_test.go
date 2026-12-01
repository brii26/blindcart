package client

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
)

func startRealBatchEnv(t *testing.T, batchMax int) (*Service, *spyServer) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	products, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	profiles, defaultProfile, err := config.LoadProfiles("../../config/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}

	spy := &spyServer{}
	h := server.NewHandlerWithBatchMax(db, fhe.NewServerCrypto(profiles), products, batchMax)
	spy.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		spy.requestCount.Add(1)
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(spy.server.Close)

	svc := NewService(ServiceConfig{
		KeysDir:        filepath.Join(t.TempDir(), "keys"),
		Server:         NewServerClient(spy.server.URL, spy.server.Client()),
		Crypto:         NewFHECrypto(profiles),
		Profiles:       profiles,
		DefaultProfile: defaultProfile,
		BatchMax:       batchMax,
	})
	return svc, spy
}

func TestBatchBillsRealFHE(t *testing.T) {
	svc, _ := startRealBatchEnv(t, 16)
	h := svc.Handler()

	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", rec.Code, rec.Body.String())
	}
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/topup", map[string]any{"amount": 100000})
	if rec.Code != http.StatusOK {
		t.Fatalf("topup = %d %s", rec.Code, rec.Body.String())
	}

	// 2-item batch.
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{
		"items": []map[string]any{
			{"product_code": "P001", "discount_code": "COMBO", "quantity": 2},
			{"product_code": "P002", "discount_code": "HEMAT10", "quantity": 3},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("2-item batch = %d %s", rec.Code, rec.Body.String())
	}
	var twoResp BatchBillsLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &twoResp); err != nil {
		t.Fatal(err)
	}
	if twoResp.N != 2 || len(twoResp.Slots) != 2 || len(twoResp.PaddingSlots) != 4 {
		t.Fatalf("unexpected 2-item batch counts: N=%d slots=%d padding=%d", twoResp.N, len(twoResp.Slots), len(twoResp.PaddingSlots))
	}

	// 8-item batch across mixed products and discounts.
	eightItems := []map[string]any{
		{"product_code": "P001", "discount_code": "", "quantity": 2},
		{"product_code": "P001", "discount_code": "HEMAT10", "quantity": 2},
		{"product_code": "P001", "discount_code": "POTONG500", "quantity": 2},
		{"product_code": "P001", "discount_code": "COMBO", "quantity": 2},
		{"product_code": "P002", "discount_code": "HEMAT10", "quantity": 3},
		{"product_code": "P003", "discount_code": "HEMAT10", "quantity": 3},
		{"product_code": "P004", "discount_code": "SETENGAH", "quantity": 1},
		{"product_code": "P005", "discount_code": "COMBO", "quantity": 1},
	}
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{
		"items": eightItems,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("8-item batch = %d %s", rec.Code, rec.Body.String())
	}
	var eightResp BatchBillsLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &eightResp); err != nil {
		t.Fatal(err)
	}
	if eightResp.N != 8 || len(eightResp.Slots) != 8 || len(eightResp.PaddingSlots) != 4 {
		t.Fatalf("unexpected 8-item batch counts: N=%d slots=%d padding=%d", eightResp.N, len(eightResp.Slots), len(eightResp.PaddingSlots))
	}
	for _, s := range eightResp.Slots {
		tol := math.Max(0.01, 1e-6*math.Abs(s.ReferenceBill))
		if s.AbsError > tol {
			t.Errorf("slot %d (%s/%s): abs_error = %g > tol (%g) (raw=%s ref=%g)",
				s.Slot, s.ProductCode, s.DiscountCode, s.AbsError, tol, s.BillRaw, s.ReferenceBill)
		}
	}
	for _, p := range eightResp.PaddingSlots {
		v, err := strconv.ParseFloat(p.DecryptedRaw, 64)
		if err != nil || math.Abs(v) > 0.01 {
			t.Errorf("padding slot %d = %q (err=%v), want near 0", p.Slot, p.DecryptedRaw, err)
		}
	}
	reqMap, ok := eightResp.RequestJSON.(map[string]any)
	if !ok {
		t.Fatalf("expected request_json object, got %T", eightResp.RequestJSON)
	}
	if _, hasQty := reqMap["quantities"]; !hasQty || len(reqMap) != 3 {
		t.Fatalf("expected request_json with user_id, items, and single quantities ciphertext, got %+v", reqMap)
	}

	// Verify batch evaluation did not mutate account balance (still ~100000).
	rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/alice/balance", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("balance = %d %s", rec.Code, rec.Body.String())
	}
	var balResp BalanceLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &balResp); err != nil {
		t.Fatal(err)
	}
	if balResp.Balance.Display != "Rp100.000,00" {
		t.Fatalf("batch mutated balance: got %s, want Rp100.000,00", balResp.Balance.Display)
	}
}

func TestBatchBillsValidation(t *testing.T) {
	svc, spy := startRealBatchEnv(t, 2)
	h := svc.Handler()

	doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)

	before := spy.requestCount.Load()

	// Empty items.
	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{"items": []any{}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty items = %d, want 400", rec.Code)
	}

	// Quantity 0.
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{
		"items": []map[string]any{{"product_code": "P001", "discount_code": "", "quantity": 0}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("qty 0 = %d, want 400", rec.Code)
	}

	// Exceeds BatchMax (2).
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{
		"items": []map[string]any{
			{"product_code": "P001", "discount_code": "", "quantity": 1},
			{"product_code": "P002", "discount_code": "", "quantity": 1},
			{"product_code": "P003", "discount_code": "", "quantity": 1},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("exceeds batch max = %d, want 400", rec.Code)
	}

	if got := spy.requestCount.Load(); got != before {
		t.Fatalf("server received %d requests during pre-catalog rejected validations, want 0", got-before)
	}

	// Unknown product (fetches catalog once, then rejects before /bills/batch).
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/bills/batch", map[string]any{
		"items": []map[string]any{{"product_code": "NOPE", "discount_code": "", "quantity": 1}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown product = %d, want 400", rec.Code)
	}
	_ = io.Discard
}

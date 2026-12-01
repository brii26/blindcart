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

func TestServerHandlersWithRealCKKS(t *testing.T) {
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

	handler := server.NewHandlerWithCatalog(db, fhe.NewServerCrypto(profiles), products)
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

	doJSON := func(method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body *bytes.Reader
		if payload != nil {
			b, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(b)
		} else {
			body = bytes.NewReader(nil)
		}
		r := httptest.NewRequest(method, wire.APIPrefix+path, body)
		if payload != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	// #13 Activate
	w := doJSON(http.MethodPost, "/activate", wire.ActivateRequest{
		FormatVersion: wire.FormatVersion,
		UserID:        "alice",
		Params:        wire.EncodeB64(paramsB),
		PublicKey:     wire.EncodeB64(pkB),
		RelinKey:      wire.EncodeB64(rlkB),
		Balance:       wire.EncodeB64(zeroB),
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", w.Code, w.Body)
	}

	// #14 CheckBalance
	w = doJSON(http.MethodGet, "/balance/alice", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("balance = %d %s", w.Code, w.Body)
	}
	var balResp wire.BalanceResponse
	_ = json.Unmarshal(w.Body.Bytes(), &balResp)
	gotBalCT, err := fhe.UnmarshalCT(params, mustB64(t, balResp.Balance), fhe.CTCheck{Degree: 1})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := dec.DecryptScalar(gotBalCT); err != nil || math.Abs(v) > 0.01 {
		t.Fatalf("initial balance = %v, err = %v", v, err)
	}

	// #15 Topup (+100000)
	topupCT, _ := enc.EncryptScalar(100000)
	topupB, _ := fhe.MarshalCT(topupCT)
	w = doJSON(http.MethodPost, "/topup", wire.TopupRequest{UserID: "alice", Amount: wire.EncodeB64(topupB)})
	if w.Code != http.StatusOK {
		t.Fatalf("topup = %d %s", w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &balResp)
	gotBalCT, _ = fhe.UnmarshalCT(params, mustB64(t, balResp.Balance), fhe.CTCheck{Degree: 1})
	if v, err := dec.DecryptScalar(gotBalCT); err != nil || math.Abs(v-100000) > 0.01 {
		t.Fatalf("post-topup balance = %v, err = %v", v, err)
	}

	// #16 Transact (P001 price=12500, qty=2, COMBO => bill=22000, balance=78000)
	qtyCT, _ := enc.EncryptScalar(2)
	qtyB, _ := fhe.MarshalCT(qtyCT)
	metaCT, _ := enc.EncryptVector([]float64{1, 2, 3})
	metaB, _ := fhe.MarshalCT(metaCT)
	w = doJSON(http.MethodPost, "/transact", wire.TransactRequest{
		UserID: "alice", ProductCode: "P001", DiscountCode: "COMBO",
		Quantity: wire.EncodeB64(qtyB), Metadata: wire.EncodeB64(metaB),
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("transact = %d %s", w.Code, w.Body)
	}
	var txResp wire.TransactResponse
	_ = json.Unmarshal(w.Body.Bytes(), &txResp)
	billCT, _ := fhe.UnmarshalCT(params, mustB64(t, txResp.Bill), fhe.CTCheck{Degree: 1})
	newBalCT, _ := fhe.UnmarshalCT(params, mustB64(t, txResp.Balance), fhe.CTCheck{Degree: 1})
	billV, _ := dec.DecryptScalar(billCT)
	balV, _ := dec.DecryptScalar(newBalCT)
	if math.Abs(billV-22000) > 0.01 || math.Abs(balV-78000) > 0.01 {
		t.Fatalf("transact bill=%v bal=%v, want 22000 / 78000", billV, balV)
	}

	// #17 GetTransact
	w = doJSON(http.MethodGet, "/transactions/alice", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("history = %d %s", w.Code, w.Body)
	}
	var hist wire.TransactionsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &hist)
	if len(hist.Transactions) != 1 || hist.Transactions[0].TransactionID != txResp.TransactionID {
		t.Fatalf("unexpected history: %+v", hist)
	}
	histMetaCT, _ := fhe.UnmarshalCT(params, mustB64(t, hist.Transactions[0].Metadata), fhe.CTCheck{Degree: 1})
	metaVec, _ := dec.DecryptVector(histMetaCT, 3)
	if math.Abs(metaVec[0]-1) > 0.01 || math.Abs(metaVec[1]-2) > 0.01 || math.Abs(metaVec[2]-3) > 0.01 {
		t.Fatalf("history metadata = %v", metaVec)
	}

	// Negative trust-boundary checks with real CKKS adapter.
	eval := fhe.NewEvaluator(pub)
	lowLevelB, _ := fhe.MarshalCT(eval.AlignLevel(zeroCT, 0))
	p2Params, _ := profiles["P2"].Params()
	p2KS, _ := fhe.GenerateKeys(p2Params)
	p2PKB, _ := fhe.MarshalPK(p2KS.PK)

	badCases := []struct {
		name    string
		method  string
		path    string
		payload any
		code    wire.ErrorCode
	}{
		{
			name:   "unsupported params on activate",
			method: http.MethodPost,
			path:   "/activate",
			payload: wire.ActivateRequest{
				FormatVersion: wire.FormatVersion, UserID: "mallory",
				Params: wire.EncodeB64([]byte(`{"LogN":13}`)), PublicKey: wire.EncodeB64(pkB),
				RelinKey: wire.EncodeB64(rlkB), Balance: wire.EncodeB64(zeroB),
			},
			code: wire.CodeUnsupportedParams,
		},
		{
			name:   "cross-profile pk on activate",
			method: http.MethodPost,
			path:   "/activate",
			payload: wire.ActivateRequest{
				FormatVersion: wire.FormatVersion, UserID: "mallory",
				Params: wire.EncodeB64(paramsB), PublicKey: wire.EncodeB64(p2PKB),
				RelinKey: wire.EncodeB64(rlkB), Balance: wire.EncodeB64(zeroB),
			},
			code: wire.CodeInvalidKey,
		},
		{
			name:   "level-0 balance on activate",
			method: http.MethodPost,
			path:   "/activate",
			payload: wire.ActivateRequest{
				FormatVersion: wire.FormatVersion, UserID: "mallory",
				Params: wire.EncodeB64(paramsB), PublicKey: wire.EncodeB64(pkB),
				RelinKey: wire.EncodeB64(rlkB), Balance: wire.EncodeB64(lowLevelB),
			},
			code: wire.CodeInvalidCiphertext,
		},
		{
			name:   "level-0 topup rejected",
			method: http.MethodPost,
			path:   "/topup",
			payload: wire.TopupRequest{
				UserID: "alice", Amount: wire.EncodeB64(lowLevelB),
			},
			code: wire.CodeInvalidCiphertext,
		},
		{
			name:   "corrupt metadata ciphertext on transact rejected",
			method: http.MethodPost,
			path:   "/transact",
			payload: wire.TransactRequest{
				UserID: "alice", ProductCode: "P001", DiscountCode: "COMBO",
				Quantity: wire.EncodeB64(qtyB), Metadata: wire.EncodeB64(lowLevelB[:len(lowLevelB)/2]),
			},
			code: wire.CodeInvalidCiphertext,
		},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doJSON(tc.method, tc.path, tc.payload)
			if resp.Code != tc.code.Status() {
				t.Fatalf("status = %d %s, want %d (%s)", resp.Code, resp.Body, tc.code.Status(), tc.code)
			}
			var errBody wire.ErrorResponse
			if err := json.Unmarshal(resp.Body.Bytes(), &errBody); err != nil || errBody.Error.Code != tc.code {
				t.Fatalf("error = %+v (decode=%v), want %s", errBody, err, tc.code)
			}
		})
	}
}

func mustB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := wire.DecodeB64Strict(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

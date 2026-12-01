package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

type spyServer struct {
	server       *httptest.Server
	requestCount atomic.Int32
	captured     []capturedReq
}

type capturedReq struct {
	method string
	path   string
	body   string
}

func startTestEnv(t *testing.T) (*Service, *spyServer, string) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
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
	h := server.NewHandlerWithCatalog(db, fakePairCrypto{}, products)
	spy.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		spy.requestCount.Add(1)
		raw, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(raw))
		spy.captured = append(spy.captured, capturedReq{method: r.Method, path: r.URL.Path, body: string(raw)})
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(spy.server.Close)

	keysDir := filepath.Join(t.TempDir(), "keys")
	svc := NewService(ServiceConfig{
		KeysDir:        keysDir,
		Server:         NewServerClient(spy.server.URL, spy.server.Client()),
		Crypto:         fakePairCrypto{},
		Profiles:       profiles,
		DefaultProfile: defaultProfile,
	})
	return svc, spy, keysDir
}

func doLocalJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestFullFlowWithRealServer(t *testing.T) {
	svc, _, _ := startTestEnv(t)
	h := svc.Handler()

	// Create account.
	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{
		"user_id": "alice",
		"profile": "P1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}

	// Activate account.
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate = %d %s", rec.Code, rec.Body.String())
	}
	var actResp ActivateLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &actResp); err != nil {
		t.Fatal(err)
	}
	if actResp.Status != wire.StatusActive || actResp.Balance.Display != "Rp0,00" || actResp.Balance.Negative {
		t.Fatalf("unexpected activate response: %+v", actResp)
	}

	// Catalog.
	rec = doLocalJSON(t, h, http.MethodGet, "/local/catalog", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog = %d %s", rec.Code, rec.Body.String())
	}

	// Topup 100000.
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/topup", map[string]any{"amount": 100000})
	if rec.Code != http.StatusOK {
		t.Fatalf("topup = %d %s", rec.Code, rec.Body.String())
	}
	var topResp TopupLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &topResp); err != nil {
		t.Fatal(err)
	}
	if topResp.Balance.Display != "Rp100.000,00" || topResp.Balance.Negative {
		t.Fatalf("unexpected topup response: %+v", topResp)
	}

	// Transact P001 (12500) x 2 with COMBO (10% + 500) => bill 22000, balance 78000.
	rec = doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/transact", map[string]any{
		"product_code":  "P001",
		"discount_code": "COMBO",
		"quantity":      2,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("transact = %d %s", rec.Code, rec.Body.String())
	}
	var txResp TransactLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &txResp); err != nil {
		t.Fatal(err)
	}
	if txResp.Bill.Display != "Rp22.000,00" || txResp.Balance.Display != "Rp78.000,00" || txResp.ReferenceBill != 22000 {
		t.Fatalf("unexpected transact response: %+v", txResp)
	}

	// Transactions history.
	rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/alice/transactions", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("transactions = %d %s", rec.Code, rec.Body.String())
	}
	var histResp TransactionsLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &histResp); err != nil {
		t.Fatal(err)
	}
	if len(histResp.Transactions) != 1 {
		t.Fatalf("transactions count = %d, want 1", len(histResp.Transactions))
	}
	item := histResp.Transactions[0]
	if item.ProductCode != "P001" || item.DiscountCode != "COMBO" || item.Quantity != 2 ||
		!item.ProductIDValid || !item.QuantityValid || !item.DiscountIDValid || item.Bill.Display != "Rp22.000,00" {
		t.Fatalf("unexpected history item: %+v", item)
	}

	// Balance check.
	rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/alice/balance", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("balance = %d %s", rec.Code, rec.Body.String())
	}
	var balResp BalanceLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &balResp); err != nil {
		t.Fatal(err)
	}
	if balResp.Balance.Display != "Rp78.000,00" || balResp.Balance.Negative {
		t.Fatalf("unexpected balance response: %+v", balResp)
	}
}

func TestNegativeBalanceFlag(t *testing.T) {
	svc, _, _ := startTestEnv(t)
	h := svc.Handler()

	doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)

	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/transact", map[string]any{
		"product_code":  "P001",
		"discount_code": "",
		"quantity":      1,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("transact = %d %s", rec.Code, rec.Body.String())
	}
	var txResp TransactLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &txResp); err != nil {
		t.Fatal(err)
	}
	if !txResp.Balance.Negative || txResp.Balance.Display != "-Rp12.500,00" {
		t.Fatalf("expected negative balance after overdraw, got %+v", txResp.Balance)
	}

	rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/alice/balance", nil)
	var balResp BalanceLocalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &balResp); err != nil {
		t.Fatal(err)
	}
	if !balResp.Balance.Negative {
		t.Fatalf("expected balance endpoint negative=true, got %+v", balResp.Balance)
	}
}

func TestClientValidationBlocksBadInputs(t *testing.T) {
	svc, spy, _ := startTestEnv(t)
	h := svc.Handler()

	doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)
	before := spy.requestCount.Load()

	for _, badAmt := range []any{-5, 0, 1.234, "abc"} {
		rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/topup", map[string]any{"amount": badAmt})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("topup(%v) status = %d, want 400: %s", badAmt, rec.Code, rec.Body.String())
		}
	}
	for _, badQty := range []any{0, -1, 1.5, 1001} {
		rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/transact", map[string]any{
			"product_code":  "P001",
			"discount_code": "",
			"quantity":      badQty,
		})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("transact(qty=%v) status = %d, want 400: %s", badQty, rec.Code, rec.Body.String())
		}
	}

	if got := spy.requestCount.Load(); got != before {
		t.Fatalf("server received %d requests during rejected client validations, want 0", got-before)
	}
}

func TestServerErrorForwarding(t *testing.T) {
	svc, _, _ := startTestEnv(t)
	h := svc.Handler()

	// Create local keys without calling Activate on the server.
	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "unact", "profile": "P1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/unact/balance", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("balance on unactivated server account = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	var errResp wire.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error.Code != wire.CodeAccountNotFound {
		t.Fatalf("forwarded code = %s, want %s", errResp.Error.Code, wire.CodeAccountNotFound)
	}
}

func TestExportAndImportEndpoints(t *testing.T) {
	svc, _, _ := startTestEnv(t)
	h := svc.Handler()

	rec := doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body.String())
	}

	exported := map[string][]byte{}
	for _, kind := range []string{"params", "secret", "public", "relin"} {
		rec = doLocalJSON(t, h, http.MethodGet, "/local/accounts/alice/export/"+kind, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("export %s = %d %s", kind, rec.Code, rec.Body.String())
		}
		if disp := rec.Header().Get("Content-Disposition"); !strings.Contains(disp, "attachment") {
			t.Fatalf("export %s missing attachment header: %q", kind, disp)
		}
		exported[kind] = rec.Body.Bytes()
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("user_id", "alice_copy")
	for kind, data := range exported {
		fw, err := mw.CreateFormFile(kind, kind+".bin")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(data)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/local/accounts/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
	}

	// Mismatched secret key rejected with 400.
	buf.Reset()
	mw = multipart.NewWriter(&buf)
	_ = mw.WriteField("user_id", "bad_user")
	exported["secret"] = []byte("P1:secret:wrong_tag")
	for kind, data := range exported {
		fw, _ := mw.CreateFormFile(kind, kind)
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	req = httptest.NewRequest(http.MethodPost, "/local/accounts/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad import = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestNoPlaintextOrSecretKeyOnWire(t *testing.T) {
	svc, spy, keysDir := startTestEnv(t)
	h := svc.Handler()

	doLocalJSON(t, h, http.MethodPost, "/local/accounts", map[string]string{"user_id": "alice", "profile": "P1"})
	_, mat, err := keystore.Load(keysDir, "alice")
	if err != nil {
		t.Fatal(err)
	}
	skString := string(mat.SecretKey)

	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/activate", nil)
	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/topup", map[string]any{"amount": 98765.43})
	doLocalJSON(t, h, http.MethodPost, "/local/accounts/alice/transact", map[string]any{
		"product_code":  "P001",
		"discount_code": "COMBO",
		"quantity":      2,
	})

	for _, req := range spy.captured {
		if strings.Contains(req.body, skString) {
			t.Fatalf("secret key leaked in server request %s %s", req.method, req.path)
		}
		if req.path == wire.APIPrefix+"/topup" && strings.Contains(req.body, "98765") {
			t.Fatalf("plaintext topup amount leaked in %s", req.path)
		}
	}
}

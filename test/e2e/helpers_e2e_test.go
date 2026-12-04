//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/client"
	"github.com/brii26/blindcart/internal/wire"
)

type localAPI struct {
	baseURL string
	http    *http.Client
}

func newLocalAPI(baseURL string) *localAPI {
	return &localAPI{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (a *localAPI) doJSON(t *testing.T, method, path string, reqBody []byte, wantStatus int, dst any) {
	t.Helper()
	var body io.Reader
	if reqBody != nil {
		body = bytes.NewReader(reqBody)
	}
	req, err := http.NewRequest(method, a.baseURL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s read body: %v", method, path, err)
	}
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, res.StatusCode, wantStatus, string(data))
	}
	if dst != nil {
		if err := json.Unmarshal(data, dst); err != nil {
			t.Fatalf("%s %s decode: %v (%s)", method, path, err, string(data))
		}
	}
}

func (a *localAPI) createAccount(t *testing.T, userID, profile string) client.AccountItem {
	t.Helper()
	raw, err := json.Marshal(client.CreateAccountRequest{UserID: userID, Profile: profile})
	if err != nil {
		t.Fatal(err)
	}
	var out client.AccountItem
	a.doJSON(t, http.MethodPost, "/local/accounts", raw, http.StatusCreated, &out)
	return out
}

func (a *localAPI) activate(t *testing.T, userID string) client.ActivateLocalResponse {
	t.Helper()
	var out client.ActivateLocalResponse
	a.doJSON(t, http.MethodPost, "/local/accounts/"+userID+"/activate", nil, http.StatusCreated, &out)
	return out
}

func (a *localAPI) balance(t *testing.T, userID string) client.BalanceLocalResponse {
	t.Helper()
	var out client.BalanceLocalResponse
	a.doJSON(t, http.MethodGet, "/local/accounts/"+userID+"/balance", nil, http.StatusOK, &out)
	return out
}

func (a *localAPI) topup(t *testing.T, userID, amountStr string) client.TopupLocalResponse {
	t.Helper()
	raw := []byte(fmt.Sprintf(`{"amount":%s}`, amountStr))
	var out client.TopupLocalResponse
	a.doJSON(t, http.MethodPost, "/local/accounts/"+userID+"/topup", raw, http.StatusOK, &out)
	return out
}

func (a *localAPI) transact(t *testing.T, userID, productCode, discountCode string, qty int) client.TransactLocalResponse {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"product_code":  productCode,
		"discount_code": discountCode,
		"quantity":      qty,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out client.TransactLocalResponse
	a.doJSON(t, http.MethodPost, "/local/accounts/"+userID+"/transact", raw, http.StatusCreated, &out)
	return out
}

func (a *localAPI) transactions(t *testing.T, userID string) client.TransactionsLocalResponse {
	t.Helper()
	var out client.TransactionsLocalResponse
	a.doJSON(t, http.MethodGet, "/local/accounts/"+userID+"/transactions", nil, http.StatusOK, &out)
	return out
}

func (a *localAPI) batchBills(t *testing.T, userID string, items []client.BatchBillLocalItemRequest) client.BatchBillsLocalResponse {
	t.Helper()
	raw, err := json.Marshal(client.BatchBillsLocalRequest{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	var out client.BatchBillsLocalResponse
	a.doJSON(t, http.MethodPost, "/local/accounts/"+userID+"/bills/batch", raw, http.StatusOK, &out)
	return out
}

func (a *localAPI) exportFile(t *testing.T, userID, kind string) ([]byte, string) {
	t.Helper()
	res, err := a.http.Get(a.baseURL + "/local/accounts/" + userID + "/export/" + kind)
	if err != nil {
		t.Fatalf("export %s: %v", kind, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("export %s = %d: %s", kind, res.StatusCode, string(data))
	}
	filename := kind
	if disp := res.Header.Get("Content-Disposition"); disp != "" {
		if _, params, err := mime.ParseMediaType(disp); err == nil && params["filename"] != "" {
			filename = params["filename"]
		}
	}
	return data, filename
}

func (a *localAPI) importAccount(t *testing.T, userID string, files map[string][]byte, overwrite bool) client.ImportLocalResponse {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("user_id", userID); err != nil {
		t.Fatal(err)
	}
	if overwrite {
		if err := mw.WriteField("overwrite", "true"); err != nil {
			t.Fatal(err)
		}
	}
	for field, data := range files {
		fw, err := mw.CreateFormFile(field, field)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, a.baseURL+"/local/accounts/import", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := a.http.Do(req)
	if err != nil {
		t.Fatalf("import %s: %v", userID, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("import %s = %d: %s", userID, res.StatusCode, string(body))
	}
	var out client.ImportLocalResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func scenariosDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../results/scenarios")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func parseRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(strings.TrimSpace(s))
	if !ok {
		t.Fatalf("invalid decimal rational %q", s)
	}
	return r
}

func floatToRat(t *testing.T, f float64) *big.Rat {
	t.Helper()
	return parseRat(t, strconv.FormatFloat(f, 'f', -1, 64))
}

func calcBillRat(t *testing.T, p wire.Product, qty int, d wire.Discount) *big.Rat {
	t.Helper()
	price := floatToRat(t, p.Price)
	qtyRat := big.NewRat(int64(qty), 1)
	factor := new(big.Rat).Sub(big.NewRat(1, 1), floatToRat(t, d.Percent))
	fixed := floatToRat(t, d.Fixed)

	bill := new(big.Rat).Mul(price, qtyRat)
	bill.Mul(bill, factor)
	bill.Sub(bill, fixed)
	return bill
}

func parseDecryptedRat(t *testing.T, rawStr string) *big.Rat {
	t.Helper()
	s := strings.TrimSpace(rawStr)
	if r, ok := new(big.Rat).SetString(s); ok {
		return r
	}
	f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		t.Fatalf("invalid decrypted_raw %q: %v", rawStr, err)
	}
	r, _ := f.Rat(nil)
	if r == nil {
		t.Fatalf("non-finite decrypted_raw %q", rawStr)
	}
	return r
}

func computeErrors(t *testing.T, expected *big.Rat, rawStr string) (absErr float64, relErr *float64) {
	t.Helper()
	actual := parseDecryptedRat(t, rawStr)
	diff := new(big.Rat).Sub(actual, expected)
	diff.Abs(diff)
	absErr, _ = diff.Float64()

	if expected.Sign() == 0 {
		return absErr, nil
	}
	denom := new(big.Rat).Abs(expected)
	relRat := new(big.Rat).Quo(diff, denom)
	relVal, _ := relRat.Float64()
	return absErr, &relVal
}

func ratDecimal(r *big.Rat) string {
	if r.Sign() == 0 {
		return "0"
	}
	s := r.FloatString(6)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func withinTol(expected *big.Rat, absErr float64) (bool, float64) {
	expF, _ := expected.Float64()
	tol := ToleranceFor(expF)
	return absErr <= tol, tol
}

func TestRatHelpers(t *testing.T) {
	p1 := wire.Product{ID: 1, Code: "P001", Price: 12500}
	p3 := wire.Product{ID: 3, Code: "P003", Price: 23750.5}
	p5 := wire.Product{ID: 5, Code: "P005", Price: 4500000}
	combo := wire.Discount{ID: 3, Code: "COMBO", Percent: 0.1, Fixed: 500}
	hemat10 := wire.Discount{ID: 1, Code: "HEMAT10", Percent: 0.1, Fixed: 0}

	if got := ratDecimal(calcBillRat(t, p1, 2, combo)); got != "22000" {
		t.Fatalf("P001x2 COMBO = %s, want 22000", got)
	}
	if got := ratDecimal(calcBillRat(t, p3, 3, hemat10)); got != "64126.35" {
		t.Fatalf("P003x3 HEMAT10 = %s, want 64126.35", got)
	}
	if got := ratDecimal(calcBillRat(t, p5, 1, combo)); got != "4049500" {
		t.Fatalf("P005x1 COMBO = %s, want 4049500", got)
	}

	absZero, relZero := computeErrors(t, big.NewRat(0, 1), "1.25e-06")
	if math.Abs(absZero-1.25e-6) > 1e-12 || relZero != nil {
		t.Fatalf("zero expected errors = (%v, %v), want (1.25e-6, nil)", absZero, relZero)
	}

	absNonZero, relNonZero := computeErrors(t, parseRat(t, "100"), "100.005")
	if relNonZero == nil || math.Abs(absNonZero-0.005) > 1e-9 || math.Abs(*relNonZero-0.00005) > 1e-11 {
		t.Fatalf("non-zero expected errors = (%v, %v)", absNonZero, relNonZero)
	}

	if got := ToleranceFor(0); got != 0.01 {
		t.Fatalf("ToleranceFor(0) = %v, want 0.01", got)
	}
	if got := ToleranceFor(1000); got != 0.01 {
		t.Fatalf("ToleranceFor(1000) = %v, want 0.01", got)
	}
	if got := ToleranceFor(4049500); math.Abs(got-4.0495) > 1e-12 {
		t.Fatalf("ToleranceFor(4049500) = %v, want 4.0495", got)
	}
}

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

func dummyTopup(crypto Crypto) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input wire.TopupRequest
		if !readJSON(w, r, &input, func() bool { return input.UserID != "" && input.Amount != "" }) {
			return
		}
		recordUserID(r, input.UserID)
		amount, err := base64.StdEncoding.DecodeString(input.Amount)
		if err != nil {
			writeError(w, http.StatusBadRequest, wire.CodeInvalidBase64, "Invalid Base64.")
			return
		}
		balance, err := crypto.Topup(AccountKeys{}, fakeCiphertext(10), amount)
		if err != nil {
			writeCryptoError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(wire.BalanceResponse{
			UserID:  input.UserID,
			Balance: base64.StdEncoding.EncodeToString(balance),
		})
	}
}

func TestStrictJSON(t *testing.T) {
	tests := map[string]string{
		"malformed":        `{"user_id":}`,
		"unknown field":    `{"user_id":"alice","amount":"encoded","extra":true}`,
		"missing field":    `{"user_id":"alice"}`,
		"empty field":      `{"user_id":"alice","amount":""}`,
		"wrong field type": `{"user_id":123,"amount":"encoded"}`,
		"null field":       `{"user_id":"alice","amount":null}`,
		"empty body":       "",
		"null body":        "null",
		"array":            "[]",
		"trailing garbage": `{"user_id":"alice","amount":"encoded"}garbage`,
		"trailing object":  `{"user_id":"alice","amount":"encoded"} {}`,
	}
	handler := dummyTopup(fakeCrypto{})
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/topup", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			assertError(t, w, http.StatusBadRequest, wire.CodeInvalidJSON)
		})
	}
}

func TestContentType(t *testing.T) {
	for _, contentType := range []string{"", "text/plain", "application/json; broken"} {
		t.Run(contentType, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/topup", strings.NewReader(`{}`))
			r.Header.Set("Content-Type", contentType)
			w := httptest.NewRecorder()
			dummyTopup(fakeCrypto{}).ServeHTTP(w, r)
			assertError(t, w, http.StatusBadRequest, wire.CodeInvalidJSON)
		})
	}
}

func TestBodyLimits(t *testing.T) {
	handler := dummyTopup(fakeCrypto{})
	for _, tc := range []struct {
		path string
		size int64
		want int
		code wire.ErrorCode
	}{
		{"/topup", defaultBodyLimit, 400, wire.CodeInvalidJSON},
		{"/topup", defaultBodyLimit + 1, 413, wire.CodePayloadTooLarge},
		{"/activate", activateBodyLimit, 400, wire.CodeInvalidJSON},
		{"/activate", activateBodyLimit + 1, 413, wire.CodePayloadTooLarge},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.path, tc.size), func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+tc.path, strings.NewReader("{}"))
			r.Header.Set("Content-Type", "application/json")
			r.ContentLength = tc.size
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			assertError(t, w, tc.want, tc.code)
		})
	}

	// Hide the length and put malformed JSON first to exercise MaxBytesReader.
	body := io.NopCloser(strings.NewReader("!" + strings.Repeat(" ", defaultBodyLimit)))
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/topup", body)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	assertError(t, w, 413, wire.CodePayloadTooLarge)
}

func TestRequestLogOmitsPayloads(t *testing.T) {
	amount := base64.StdEncoding.EncodeToString(fakeCiphertext(123.45))
	balance := base64.StdEncoding.EncodeToString(fakeCiphertext(133.45))
	body := fmt.Sprintf(`{"user_id":"alice","amount":%q}`, amount)
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+wire.APIPrefix+"/topup", dummyTopup(fakeCrypto{}))
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/topup?leak=private-query", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	requestMiddleware(logger, mux).ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), balance) {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body)
	}
	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]any{
		"method": "POST", "path": wire.APIPrefix + "/topup", "user_id": "alice",
		"status": float64(200), "request_bytes": float64(len(body)), "response_bytes": float64(w.Body.Len()),
	} {
		if entry[field] != want {
			t.Errorf("log %s = %v, want %v", field, entry[field], want)
		}
	}
	if _, ok := entry["duration"]; !ok {
		t.Error("log omitted duration")
	}
	for _, value := range []string{amount[:8], balance[:8], "private-query"} {
		if strings.Contains(output.String(), value) {
			t.Errorf("log contains payload or query fragment %q", value)
		}
	}
}

func TestPanicReturnsCleanJSON(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := requestMiddleware(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Private", "private-header")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("private-body"))
		panic("private-panic")
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/private-path", nil))
	assertError(t, w, 500, wire.CodeInternal)
	if w.Header().Get("X-Private") != "" || strings.Contains(w.Body.String()+output.String(), "private-") {
		t.Fatal("panic leaked request, response, or panic details")
	}
}

func TestCryptoErrorMapping(t *testing.T) {
	for err, code := range map[error]wire.ErrorCode{
		ErrInvalidCiphertext:        wire.CodeInvalidCiphertext,
		ErrInvalidKey:               wire.CodeInvalidKey,
		ErrUnsupportedParams:        wire.CodeUnsupportedParams,
		fmt.Errorf("other failure"): wire.CodeInternal,
	} {
		w := httptest.NewRecorder()
		writeCryptoError(w, fmt.Errorf("details: %w", err))
		assertError(t, w, code.Status(), code)
		if strings.Contains(w.Body.String(), "details:") {
			t.Error("response contains internal error details")
		}
	}
}

func TestServerHasNoDecryptionDependency(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imported := range source.Imports {
			if strings.Contains(strings.ToLower(imported.Path.Value), "/lattigo") {
				t.Errorf("%s imports %s", name, imported.Path.Value)
			}
		}
		ast.Inspect(source, func(node ast.Node) bool {
			if id, ok := node.(*ast.Ident); ok && (id.Name == "NewDecryptor" || id.Name == "SecretKey") {
				t.Errorf("%s refers to %s", name, id.Name)
			}
			return true
		})
	}
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code wire.ErrorCode) {
	t.Helper()
	var response wire.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid error response %d %q: %v", w.Code, w.Body, err)
	}
	if w.Code != status || response.Error.Code != code || response.Error.Message == "" {
		t.Fatalf("got status %d and error %+v, want %d with code %s", w.Code, response.Error, status, code)
	}
}

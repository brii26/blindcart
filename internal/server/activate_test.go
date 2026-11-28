package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

func activationFixture(user, profile string) wire.ActivateRequest {
	encode := base64.StdEncoding.EncodeToString
	return wire.ActivateRequest{
		FormatVersion: wire.FormatVersion,
		UserID:        user,
		Params:        encode([]byte(profile)),
		PublicKey:     encode([]byte(profile + ":public:" + user)),
		RelinKey:      encode([]byte(profile + ":relin:" + user)),
		Balance:       encode(fakeCiphertext(0)),
	}
}

func activateRequest(t *testing.T, handler http.Handler, input any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/activate", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func activationStore(t *testing.T) *store.SQLite {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestActivateStoresSeparateAccounts(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	for _, fixture := range []struct{ user, profile string }{{"alice", "P1"}, {"bob", "P2"}} {
		t.Run(fixture.user, func(t *testing.T) {
			t.Parallel()
			input := activationFixture(fixture.user, fixture.profile)
			w := activateRequest(t, handler, input)
			if w.Code != http.StatusCreated || w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("response %d: %s", w.Code, w.Body)
			}
			var response wire.ActivateResponse
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			want := wire.ActivateResponse{UserID: fixture.user, Status: wire.StatusActive, Balance: input.Balance}
			if response != want {
				t.Fatalf("response = %+v, want %+v", response, want)
			}
			stored, err := db.GetAccount(t.Context(), fixture.user)
			if err != nil {
				t.Fatal(err)
			}
			if stored.UserID != fixture.user || stored.Profile != fixture.profile || stored.FormatVersion != wire.FormatVersion ||
				!bytes.Equal(stored.Params, []byte(fixture.profile)) ||
				!bytes.Equal(stored.PublicKey, []byte(fixture.profile+":public:"+fixture.user)) ||
				!bytes.Equal(stored.RelinKey, []byte(fixture.profile+":relin:"+fixture.user)) ||
				!bytes.Equal(stored.Balance, fakeCiphertext(0)) {
				t.Fatalf("unexpected stored account: %+v", stored)
			}
		})
	}
}

func TestActivateRejectsReplacement(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	if w := activateRequest(t, handler, activationFixture("alice", "P1")); w.Code != http.StatusCreated {
		t.Fatalf("initial activation: %d %s", w.Code, w.Body)
	}
	original, err := db.GetAccount(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	w := activateRequest(t, handler, activationFixture("alice", "P2"))
	assertError(t, w, http.StatusConflict, wire.CodeAccountExists)
	after, err := db.GetAccount(t.Context(), "alice")
	if err != nil || !reflect.DeepEqual(after, original) {
		t.Fatalf("account changed after duplicate activation: %+v, error = %v", after, err)
	}
}

func TestActivateRejectsInvalidRequests(t *testing.T) {
	db := activationStore(t)
	handler := NewHandler(db, fakeCrypto{})
	for _, tc := range []struct {
		name  string
		field string
		value any
		code  wire.ErrorCode
	}{
		{"secret key", "secret_key", "ignored", wire.CodeInvalidJSON},
		{"required version", "format_version", nil, wire.CodeInvalidJSON},
		{"required public key", "public_key", nil, wire.CodeInvalidJSON},
		{"invalid user ID", "user_id", "Alice!", wire.CodeInvalidField},
		{"unsupported version", "format_version", 0, wire.CodeUnsupportedFormatVersion},
		{"invalid params encoding", "params", "bad!", wire.CodeInvalidBase64},
		{"invalid public key encoding", "public_key", "YR==", wire.CodeInvalidBase64},
		{"invalid relin key encoding", "relin_key", "YQ==\n", wire.CodeInvalidBase64},
		{"invalid ciphertext encoding", "balance", "YQ", wire.CodeInvalidBase64},
		{"modified params", "params", base64.StdEncoding.EncodeToString([]byte("P1:log_n=13")), wire.CodeUnsupportedParams},
		{"P2 key in P1 profile", "public_key", activationFixture("alice", "P2").PublicKey, wire.CodeInvalidKey},
		{"unloadable ciphertext", "balance", "YQ==", wire.CodeInvalidCiphertext},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(activationFixture("alice", "P1"))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if tc.value == nil {
				delete(fields, tc.field)
			} else {
				fields[tc.field] = tc.value
			}
			assertError(t, activateRequest(t, handler, fields), http.StatusBadRequest, tc.code)
			for _, user := range []string{"alice", "Alice!"} {
				if _, err := db.GetAccount(t.Context(), user); !errors.Is(err, store.ErrNotFound) {
					t.Fatalf("user %q lookup returned %v after rejected request", user, err)
				}
			}
		})
	}
}

func TestActivateRequiresCryptoAdapter(t *testing.T) {
	db := activationStore(t)
	w := activateRequest(t, NewHandler(db, nil), activationFixture("alice", "P1"))
	assertError(t, w, http.StatusInternalServerError, wire.CodeInternal)
	if _, err := db.GetAccount(t.Context(), "alice"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("lookup returned %v after rejected request", err)
	}
}

func TestActivateRejectsOversizedBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, wire.APIPrefix+"/activate", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.ContentLength = activateBodyLimit + 1
	w := httptest.NewRecorder()
	NewHandler(nil, fakeCrypto{}).ServeHTTP(w, r)
	assertError(t, w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge)
}

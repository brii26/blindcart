package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/brii26/blindcart/internal/wire"
)

func TestSPAHandler(t *testing.T) {
	webFS := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><html><body><div id=\"root\"></div></body></html>")},
		"assets/app.js": {Data: []byte("console.log('blindcart');")},
		".gitkeep":      {Data: []byte("keep")},
	}
	h := NewService(ServiceConfig{WebFS: webFS}).Handler()

	// Root serves index.html.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("GET / = %d %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET / Content-Type = %q", ct)
	}

	// React route refresh falls back to index.html.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/riwayat", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("GET /riwayat = %d %q", rec.Code, rec.Body.String())
	}

	// Static asset served directly.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log('blindcart')") {
		t.Fatalf("GET /assets/app.js = %d %q", rec.Code, rec.Body.String())
	}

	// Missing asset returns 404, not index.html.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /assets/missing.js = %d, want 404", rec.Code)
	}

	// Dotfile like .gitkeep is never served.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.gitkeep", nil))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "keep") {
		t.Fatalf("GET /.gitkeep = %d %q, want 404 without content", rec.Code, rec.Body.String())
	}

	// Unknown /local route returns JSON 404, not SPA HTML.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/local/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /local/unknown = %d, want 404", rec.Code)
	}
	var errResp wire.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil || errResp.Error.Code == "" {
		t.Fatalf("GET /local/unknown did not return JSON error: %q (%v)", rec.Body.String(), err)
	}

	// /healthz remains untouched.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("GET /healthz = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSPAHandlerUnbuiltReturns503(t *testing.T) {
	emptyFS := fstest.MapFS{".gitkeep": {Data: []byte("")}}
	h := NewSPAHandler(emptyFS)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unbuilt GET / = %d, want 503", rec.Code)
	}
}

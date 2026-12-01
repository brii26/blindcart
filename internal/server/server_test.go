package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/wire"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Body.String(), `{"status":"ok"}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func TestGetCatalog(t *testing.T) {
	products, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	NewHandlerWithCatalog(nil, nil, products).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, wire.APIPrefix+"/catalog", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var got wire.CatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Products) == 0 || len(got.Discounts) == 0 {
		t.Fatalf("expected products and discounts, got %+v", got)
	}
}

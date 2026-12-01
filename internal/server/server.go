package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

// NewHandler returns the HTTP handler of the server.
func NewHandler(accounts store.Store, crypto Crypto) http.Handler {
	return NewHandlerWithCatalog(accounts, crypto, nil)
}

// NewHandlerWithCatalog adds transaction handling when the catalog is available.
func NewHandlerWithCatalog(accounts store.Store, crypto Crypto, products *catalog.Catalog) http.Handler {
	return NewHandlerWithBatchMax(accounts, crypto, products, config.DefaultBatchMax)
}

// NewHandlerWithBatchMax configures the server handler with an explicit SIMD batch cap.
func NewHandlerWithBatchMax(accounts store.Store, crypto Crypto, products *catalog.Catalog, batchMax int) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+wire.APIPrefix+"/balance/{user_id}", checkBalance(accounts))
	mux.HandleFunc("GET "+wire.APIPrefix+"/transactions/{user_id}", getTransact(accounts))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	if products != nil {
		mux.HandleFunc("GET "+wire.APIPrefix+"/catalog", getCatalog(products))
		mux.HandleFunc("POST "+wire.APIPrefix+"/transact", transact(accounts, crypto, products))
		mux.HandleFunc("POST "+wire.APIPrefix+"/bills/batch", batchBills(accounts, crypto, products, batchMax))
	}
	mux.HandleFunc("POST "+wire.APIPrefix+"/activate", activate(accounts, crypto))
	mux.HandleFunc("POST "+wire.APIPrefix+"/topup", topup(accounts, crypto))
	return requestMiddleware(slog.Default(), mux)
}

func getCatalog(products *catalog.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(products.Response())
	}
}

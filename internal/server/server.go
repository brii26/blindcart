package server

import (
	"log/slog"
	"net/http"

	"github.com/brii26/blindcart/internal/store"
	"github.com/brii26/blindcart/internal/wire"
)

// NewHandler returns the HTTP handler of the server.
func NewHandler(accounts store.Store, crypto Crypto) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+wire.APIPrefix+"/balance/{user_id}", checkBalance(accounts))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST "+wire.APIPrefix+"/activate", activate(accounts, crypto))
	mux.HandleFunc("POST "+wire.APIPrefix+"/topup", topup(accounts, crypto))
	return requestMiddleware(slog.Default(), mux)
}

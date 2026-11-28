// Package client is the local service that holds keys and serves the GUI.
package client

import "net/http"

// DefaultAddr is the listen address used when none is configured.
const DefaultAddr = "127.0.0.1:8081"

// NewHandler returns the HTTP handler of the client.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	return mux
}

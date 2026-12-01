// Package client is the local service that holds keys and serves the GUI.
package client

import (
	"io/fs"
	"maps"
	"net/http"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/wire"
)

type ServiceConfig struct {
	KeysDir        string
	Server         *ServerClient
	Crypto         Crypto
	Profiles       map[string]config.Profile
	DefaultProfile string
	WebFS          fs.FS
	BatchMax       int
}

type Service struct {
	keysDir        string
	server         *ServerClient
	crypto         Crypto
	profiles       map[string]config.Profile
	defaultProfile string
	webFS          fs.FS
	batchMax       int
}

// NewService constructs a configured local client service.
func NewService(cfg ServiceConfig) *Service {
	profiles := map[string]config.Profile{}
	maps.Copy(profiles, cfg.Profiles)
	webFS := cfg.WebFS
	if webFS == nil {
		webFS = EmbeddedWebFS()
	}
	batchMax := cfg.BatchMax
	if batchMax <= 0 {
		batchMax = config.DefaultBatchMax
	}
	return &Service{
		keysDir:        cfg.KeysDir,
		server:         cfg.Server,
		crypto:         cfg.Crypto,
		profiles:       profiles,
		defaultProfile: cfg.DefaultProfile,
		webFS:          webFS,
		batchMax:       batchMax,
	}
}

// NewHandler returns the minimal health-only HTTP handler of the client.
func NewHandler() http.Handler {
	return NewService(ServiceConfig{}).Handler()
}

// Handler returns the HTTP handler exposing /healthz, /local/* APIs, and the embedded SPA.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /local/health", s.handleLocalHealth)
	mux.HandleFunc("GET /local/accounts", s.handleListAccounts)
	mux.HandleFunc("POST /local/accounts", s.handleCreateAccount)
	mux.HandleFunc("POST /local/accounts/import", s.handleImportAccount)
	mux.HandleFunc("POST /local/accounts/{id}/activate", s.handleActivate)
	mux.HandleFunc("GET /local/accounts/{id}/export/{kind}", s.handleExport)
	mux.HandleFunc("GET /local/accounts/{id}/balance", s.handleBalance)
	mux.HandleFunc("POST /local/accounts/{id}/topup", s.handleTopup)
	mux.HandleFunc("GET /local/catalog", s.handleCatalog)
	mux.HandleFunc("POST /local/accounts/{id}/transact", s.handleTransact)
	mux.HandleFunc("POST /local/accounts/{id}/bills/batch", s.handleBatchBills)
	mux.HandleFunc("GET /local/accounts/{id}/transactions", s.handleTransactions)
	mux.HandleFunc("/local/", func(w http.ResponseWriter, _ *http.Request) {
		writeLocalError(w, http.StatusNotFound, wire.CodeInvalidField, "Unknown local API endpoint.")
	})
	mux.Handle("/", NewSPAHandler(s.webFS))
	return mux
}

func (s *Service) serverURL() string {
	if s.server == nil {
		return ""
	}
	return s.server.BaseURL()
}

func (s *Service) maxAbsForProfile(name string) float64 {
	if p, ok := s.profiles[name]; ok {
		return p.MaxAbsValue
	}
	return 0
}

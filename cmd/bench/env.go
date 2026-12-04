package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/client"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
)

// benchEnv runs real loopback server and client HTTP services backed by SQLite and keystore.
type benchEnv struct {
	dir       string
	serverURL string
	clientURL string
	db        *store.SQLite
	srv       *http.Server
	cli       *http.Server
	http      *http.Client
	catalog   *catalog.Catalog
	profiles  map[string]config.Profile
}

func startBenchEnv(profiles map[string]config.Profile, defaultProfile string, cat *catalog.Catalog, batchMax int) (*benchEnv, error) {
	dir, err := os.MkdirTemp("", "blindcart-bench-*")
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dir)
		}
	}()

	db, err := store.Open(context.Background(), filepath.Join(dir, "accounts.db"))
	if err != nil {
		return nil, err
	}

	srvLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	srv := &http.Server{
		Handler:           server.NewHandlerWithBatchMax(db, fhe.NewServerCrypto(profiles), cat, batchMax),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = srv.Serve(srvLn) }()
	serverURL := "http://" + srvLn.Addr().String()

	keysDir := filepath.Join(dir, "keys")
	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		_ = srv.Close()
		_ = db.Close()
		return nil, err
	}
	cliLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = srv.Close()
		_ = db.Close()
		return nil, err
	}
	svc := client.NewService(client.ServiceConfig{
		KeysDir:        keysDir,
		Server:         client.NewServerClient(serverURL, nil),
		Crypto:         client.NewFHECrypto(profiles),
		Profiles:       profiles,
		DefaultProfile: defaultProfile,
		BatchMax:       batchMax,
	})
	cli := &http.Server{
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = cli.Serve(cliLn) }()

	cleanup = false
	return &benchEnv{
		dir:       dir,
		serverURL: serverURL,
		clientURL: "http://" + cliLn.Addr().String(),
		db:        db,
		srv:       srv,
		cli:       cli,
		http:      &http.Client{Timeout: 60 * time.Second},
		catalog:   cat,
		profiles:  profiles,
	}, nil
}

func (e *benchEnv) Close() {
	if e.cli != nil {
		_ = e.cli.Close()
	}
	if e.srv != nil {
		_ = e.srv.Close()
	}
	if e.db != nil {
		_ = e.db.Close()
	}
	if e.dir != "" {
		_ = os.RemoveAll(e.dir)
	}
}

func (e *benchEnv) doJSON(method, path string, reqBody []byte, wantStatus int, dst any) error {
	var body io.Reader
	if reqBody != nil {
		body = bytes.NewReader(reqBody)
	}
	req, err := http.NewRequest(method, strings.TrimRight(e.clientURL, "/")+path, body)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := e.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != wantStatus {
		return fmt.Errorf("%s %s = %d, want %d: %s", method, path, res.StatusCode, wantStatus, string(data))
	}
	if dst != nil {
		return json.Unmarshal(data, dst)
	}
	return nil
}

func (e *benchEnv) createAndActivate(userID, profile string) error {
	raw, err := json.Marshal(client.CreateAccountRequest{UserID: userID, Profile: profile})
	if err != nil {
		return err
	}
	if err := e.doJSON(http.MethodPost, "/local/accounts", raw, http.StatusCreated, nil); err != nil {
		return err
	}
	return e.doJSON(http.MethodPost, "/local/accounts/"+userID+"/activate", nil, http.StatusCreated, nil)
}

func (e *benchEnv) topup(userID, amountStr string) (client.TopupLocalResponse, error) {
	var out client.TopupLocalResponse
	err := e.doJSON(http.MethodPost, "/local/accounts/"+userID+"/topup", []byte(fmt.Sprintf(`{"amount":%s}`, amountStr)), http.StatusOK, &out)
	return out, err
}

func (e *benchEnv) transact(userID, productCode, discountCode string, qty int) (client.TransactLocalResponse, error) {
	raw, err := json.Marshal(map[string]any{
		"product_code":  productCode,
		"discount_code": discountCode,
		"quantity":      qty,
	})
	if err != nil {
		return client.TransactLocalResponse{}, err
	}
	var out client.TransactLocalResponse
	err = e.doJSON(http.MethodPost, "/local/accounts/"+userID+"/transact", raw, http.StatusCreated, &out)
	return out, err
}

func (e *benchEnv) batchBills(userID string, items []client.BatchBillLocalItemRequest) (client.BatchBillsLocalResponse, error) {
	raw, err := json.Marshal(client.BatchBillsLocalRequest{Items: items})
	if err != nil {
		return client.BatchBillsLocalResponse{}, err
	}
	var out client.BatchBillsLocalResponse
	err = e.doJSON(http.MethodPost, "/local/accounts/"+userID+"/bills/batch", raw, http.StatusOK, &out)
	return out, err
}

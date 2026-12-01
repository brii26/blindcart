package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

const (
	defaultHTTPTimeout = 60 * time.Second
	maxServerRespBytes = 64 << 20
)

// ServerError represents a structured error response returned by the remote server.
type ServerError struct {
	Status  int
	Code    wire.ErrorCode
	Message string
}

func (e *ServerError) Error() string {
	return fmt.Sprintf("server returned %d (%s): %s", e.Status, e.Code, e.Message)
}

type ServerClient struct {
	baseURL string
	http    *http.Client
}

func NewServerClient(baseURL string, hc *http.Client) *ServerClient {
	if hc == nil {
		hc = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &ServerClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    hc,
	}
}

func (c *ServerClient) BaseURL() string {
	return c.baseURL
}

func (c *ServerClient) Health(ctx context.Context) (wire.HealthResponse, error) {
	var resp wire.HealthResponse
	err := c.doJSON(ctx, http.MethodGet, "/healthz", nil, &resp)
	return resp, err
}

func (c *ServerClient) Catalog(ctx context.Context) (wire.CatalogResponse, error) {
	var resp wire.CatalogResponse
	err := c.doJSON(ctx, http.MethodGet, wire.APIPrefix+"/catalog", nil, &resp)
	return resp, err
}

func (c *ServerClient) Activate(ctx context.Context, req wire.ActivateRequest) (wire.ActivateResponse, error) {
	var resp wire.ActivateResponse
	err := c.doJSON(ctx, http.MethodPost, wire.APIPrefix+"/activate", req, &resp)
	return resp, err
}

func (c *ServerClient) CheckBalance(ctx context.Context, userID string) (wire.BalanceResponse, error) {
	var resp wire.BalanceResponse
	err := c.doJSON(ctx, http.MethodGet, wire.APIPrefix+"/balance/"+url.PathEscape(userID), nil, &resp)
	return resp, err
}

func (c *ServerClient) Topup(ctx context.Context, req wire.TopupRequest) (wire.BalanceResponse, error) {
	var resp wire.BalanceResponse
	err := c.doJSON(ctx, http.MethodPost, wire.APIPrefix+"/topup", req, &resp)
	return resp, err
}

func (c *ServerClient) Transact(ctx context.Context, req wire.TransactRequest) (wire.TransactResponse, error) {
	var resp wire.TransactResponse
	err := c.doJSON(ctx, http.MethodPost, wire.APIPrefix+"/transact", req, &resp)
	return resp, err
}

func (c *ServerClient) BatchBills(ctx context.Context, req wire.BatchBillsRequest) (wire.BatchBillsResponse, error) {
	var resp wire.BatchBillsResponse
	err := c.doJSON(ctx, http.MethodPost, wire.APIPrefix+"/bills/batch", req, &resp)
	return resp, err
}

func (c *ServerClient) GetTransact(ctx context.Context, userID string) (wire.TransactionsResponse, error) {
	var resp wire.TransactionsResponse
	err := c.doJSON(ctx, http.MethodGet, wire.APIPrefix+"/transactions/"+url.PathEscape(userID), nil, &resp)
	return resp, err
}

func (c *ServerClient) doJSON(ctx context.Context, method, path string, reqBody, dst any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal server request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build server request: %w", err)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxServerRespBytes))
	if err != nil {
		return fmt.Errorf("read server response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp wire.ErrorResponse
		if json.Unmarshal(data, &errResp) == nil && errResp.Error.Code != "" {
			return &ServerError{
				Status:  resp.StatusCode,
				Code:    errResp.Error.Code,
				Message: errResp.Error.Message,
			}
		}
		return &ServerError{
			Status:  resp.StatusCode,
			Code:    wire.CodeInternal,
			Message: strings.TrimSpace(string(data)),
		}
	}
	if dst != nil {
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("decode server response: %w", err)
		}
	}
	return nil
}

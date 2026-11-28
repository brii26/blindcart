package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

type requestLogKey struct{}

type requestLog struct {
	userID string
}

func recordUserID(r *http.Request, id string) {
	if details, ok := r.Context().Value(requestLogKey{}).(*requestLog); ok && wire.ValidUserID(id) {
		details.userID = id
	}
}

func requestMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		details := &requestLog{}
		r = r.WithContext(context.WithValue(r.Context(), requestLogKey{}, details))
		body := &countedBody{ReadCloser: r.Body}
		if r.Body != nil {
			r.Body = body
		}

		response := serveBuffered(next, r)
		for name, values := range response.header {
			w.Header()[name] = values
		}
		if r.URL.Path == wire.APIPrefix || strings.HasPrefix(r.URL.Path, wire.APIPrefix+"/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.WriteHeader(response.status)
		n, _ := w.Write(response.body.Bytes())
		if r.Method == http.MethodHead {
			n = 0
		}

		// ServeMux patterns are application-defined. Raw paths and queries may contain arbitrary input.
		_, path, hasMethod := strings.Cut(r.Pattern, " ")
		if !hasMethod {
			path = r.Pattern
		}
		if path == "" {
			path = "(unmatched)"
		}
		logger.Info("http request",
			"method", logMethod(r.Method), "path", path, "status", response.status,
			"duration", time.Since(start), "user_id", details.userID,
			"request_bytes", body.bytesRead, "response_bytes", n)
	})
}

func logMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "(unknown)"
	}
}

type countedBody struct {
	io.ReadCloser
	bytesRead int64
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.bytesRead += int64(n)
	return n, err
}

// Buffer the JSON response so a panic can replace a partially written response.
type bufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *bufferedResponse) Header() http.Header { return w.header }

func (w *bufferedResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *bufferedResponse) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(p)
}

func serveBuffered(next http.Handler, r *http.Request) (response *bufferedResponse) {
	response = &bufferedResponse{header: make(http.Header)}
	defer func() {
		if recover() != nil {
			clear(response.header)
			response.body.Reset()
			response.status = 0
			writeInternalError(response)
		}
		response.WriteHeader(http.StatusOK)
	}()
	next.ServeHTTP(response, r)
	return response
}

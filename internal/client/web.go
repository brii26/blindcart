package client

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:webdist
var embeddedWebFS embed.FS

// EmbeddedWebFS returns the embedded web GUI distribution filesystem.
func EmbeddedWebFS() fs.FS {
	sub, err := fs.Sub(embeddedWebFS, "webdist")
	if err != nil {
		return embeddedWebFS
	}
	return sub
}

// NewSPAHandler serves static GUI files from webFS and falls back to index.html for client-side routes.
func NewSPAHandler(webFS fs.FS) http.Handler {
	var fileServer http.Handler
	if webFS != nil {
		fileServer = http.FileServer(http.FS(webFS))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "local" || strings.HasPrefix(clean, "local/") ||
			clean == "api" || strings.HasPrefix(clean, "api/") {
			http.NotFound(w, r)
			return
		}
		if hasDotfileSegment(clean) {
			http.NotFound(w, r)
			return
		}
		if webFS == nil {
			http.Error(w, "GUI assets not built; run make web", http.StatusServiceUnavailable)
			return
		}

		if clean != "" && clean != "index.html" {
			if info, err := fs.Stat(webFS, clean); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
			if clean == "assets" || strings.HasPrefix(clean, "assets/") {
				http.NotFound(w, r)
				return
			}
		}

		indexHTML, err := fs.ReadFile(webFS, "index.html")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "GUI assets not built; run make web", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "failed to load GUI index", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(indexHTML)
		}
	})
}

func hasDotfileSegment(clean string) bool {
	if clean == "" {
		return false
	}
	for _, seg := range strings.Split(clean, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

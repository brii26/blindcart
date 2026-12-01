// Command docs builds the static API documentation site and optionally serves it.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var files = []string{
	"docs/site/index.html",
	"docs/site/api.html",
	"docs/site/style.css",
	"docs/openapi.yaml",
	"docs/openapi-client.yaml",
}

func main() {
	out := flag.String("out", "dist/docs", "output directory")
	serve := flag.String("serve", "", "address to serve the built site on")
	flag.Parse()

	if err := build(".", *out); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("documentation built in %s\n", *out)
	if *serve == "" {
		return
	}
	fmt.Printf("documentation on http://%s\n", *serve)
	server := &http.Server{
		Addr:              *serve,
		Handler:           http.FileServer(http.Dir(*out)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func build(root, out string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, filepath.Base(name)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

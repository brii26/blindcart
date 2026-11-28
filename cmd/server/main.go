// Command server runs the blindcart server.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/brii26/blindcart/internal/server"
)

func main() {
	addr := os.Getenv("BLINDCART_SERVER_ADDR")
	if addr == "" {
		addr = server.DefaultAddr
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           server.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("server listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

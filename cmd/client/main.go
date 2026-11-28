// Command client runs the blindcart client.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/brii26/blindcart/internal/client"
)

func main() {
	addr := os.Getenv("BLINDCART_CLIENT_ADDR")
	if addr == "" {
		addr = client.DefaultAddr
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           client.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("client listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

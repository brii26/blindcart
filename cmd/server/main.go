// Command server runs the blindcart server.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
)

func main() {
	addr := os.Getenv("BLINDCART_SERVER_ADDR")
	if addr == "" {
		addr = server.DefaultAddr
	}
	db, err := store.Open(context.Background(), store.PathFromEnv())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("server listening on %s", addr)
	log.Print(srv.ListenAndServe())
}

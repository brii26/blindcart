// Command client runs the blindcart client.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/brii26/blindcart/internal/client"
	"github.com/brii26/blindcart/internal/config"
)

func main() {
	if err := config.LoadEnvFile(config.EnvFile); err != nil {
		log.Fatal(err)
	}
	cfg, err := config.LoadClient()
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           client.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("client listening on %s", cfg.Addr)
	log.Fatal(srv.ListenAndServe())
}

// Command server runs the blindcart server.
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/store"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := config.LoadEnvFile(config.EnvFile); err != nil {
		return err
	}
	cfg, err := config.LoadServer()
	if err != nil {
		return err
	}
	if _, err := catalog.Load(cfg.CatalogPath, cfg.DiscountsPath); err != nil {
		return err
	}
	db, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("server listening on %s", cfg.Addr)
	return srv.ListenAndServe()
}

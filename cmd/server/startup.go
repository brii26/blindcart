package main

import (
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
)

func validateStartupData(cfg config.Server) error {
	profiles, selected, err := config.LoadConfiguredProfiles()
	if err != nil {
		return err
	}
	products, err := catalog.Load(cfg.CatalogPath, cfg.DiscountsPath)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		if err := products.CheckLimit(profiles[name].MaxAbsValue); err != nil {
			return fmt.Errorf("CKKS profile %s: %w", name, err)
		}
	}
	log.Printf("default CKKS profile: %s", selected)
	return nil
}

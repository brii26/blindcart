package main

import (
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
)

func loadStartupCatalog(cfg config.Server) (map[string]config.Profile, *catalog.Catalog, error) {
	profiles, selected, err := config.LoadConfiguredProfiles()
	if err != nil {
		return nil, nil, err
	}
	products, err := catalog.Load(cfg.CatalogPath, cfg.DiscountsPath)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		if err := products.CheckLimit(profiles[name].MaxAbsValue); err != nil {
			return nil, nil, fmt.Errorf("CKKS profile %s: %w", name, err)
		}
	}
	log.Printf("default CKKS profile: %s", selected)
	return profiles, products, nil
}

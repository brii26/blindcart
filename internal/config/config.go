package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/joho/godotenv"
)

// EnvFile is read from the working directory.
const EnvFile = ".env"

type Server struct {
	Addr          string
	DBPath        string
	CatalogPath   string
	DiscountsPath string
}

type Client struct {
	Addr string
}

// LoadEnvFile applies the variables in path that are not already set. A missing file is allowed.
func LoadEnvFile(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: %s: %w", path, err)
	}
	return nil
}

func LoadServer() (Server, error) {
	var c Server
	err := require(map[string]*string{
		"BLINDCART_SERVER_ADDR": &c.Addr,
		"BLINDCART_DB":          &c.DBPath,
		"BLINDCART_CATALOG":     &c.CatalogPath,
		"BLINDCART_DISCOUNTS":   &c.DiscountsPath,
	})
	return c, err
}

func LoadClient() (Client, error) {
	var c Client
	err := require(map[string]*string{"BLINDCART_CLIENT_ADDR": &c.Addr})
	return c, err
}

func require(vars map[string]*string) error {
	var missing []string
	for name, dst := range vars {
		if *dst = os.Getenv(name); *dst == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("config: missing %s (copy .env.example to %s)", strings.Join(missing, ", "), EnvFile)
	}
	return nil
}

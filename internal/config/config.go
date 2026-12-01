package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// EnvFile is read from the working directory.
const EnvFile = ".env"

const DefaultBatchMax = 1024

type Server struct {
	Addr          string
	DBPath        string
	CatalogPath   string
	DiscountsPath string
	BatchMax      int
}

type Client struct {
	Addr      string
	ServerURL string
	KeysDir   string
}

// LoadEnvFile applies the variables in path that are not already set. A missing file is allowed.
func LoadEnvFile(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: %s: %w", path, err)
	}
	return nil
}

func LoadServer() (Server, error) {
	c := Server{Addr: os.Getenv("BLINDCART_SERVER_ADDR"), BatchMax: DefaultBatchMax}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:8080"
	}
	if raw := os.Getenv("BLINDCART_BATCH_MAX"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return Server{}, fmt.Errorf("config: BLINDCART_BATCH_MAX must be a positive integer, got %q", raw)
		}
		c.BatchMax = n
	}
	err := require(map[string]*string{
		"BLINDCART_DB":        &c.DBPath,
		"BLINDCART_CATALOG":   &c.CatalogPath,
		"BLINDCART_DISCOUNTS": &c.DiscountsPath,
	})
	return c, err
}

func LoadClient() (Client, error) {
	c := Client{
		Addr:      os.Getenv("BLINDCART_CLIENT_ADDR"),
		ServerURL: os.Getenv("BLINDCART_SERVER_URL"),
		KeysDir:   os.Getenv("BLINDCART_KEYS_DIR"),
	}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:8081"
	}
	if c.ServerURL == "" {
		c.ServerURL = "http://127.0.0.1:8080"
	}
	if c.KeysDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Client{}, fmt.Errorf("config: resolve home directory for BLINDCART_KEYS_DIR: %w", err)
		}
		c.KeysDir = filepath.Join(home, ".blindcart", "keys")
	}
	return c, nil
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

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var names = []string{
	"BLINDCART_SERVER_ADDR", "BLINDCART_DB", "BLINDCART_CATALOG",
	"BLINDCART_DISCOUNTS", "BLINDCART_CLIENT_ADDR",
}

// clearEnv unsets every variable and restores the previous values after the test.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range names {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExampleFileIsComplete(t *testing.T) {
	clearEnv(t)
	if err := LoadEnvFile("../../.env.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadServer(); err != nil {
		t.Error(err)
	}
	if _, err := LoadClient(); err != nil {
		t.Error(err)
	}
}

func TestShellWinsOverFile(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), EnvFile)
	if err := os.WriteFile(path, []byte("BLINDCART_CLIENT_ADDR=file:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BLINDCART_CLIENT_ADDR", "shell:2")
	if err := LoadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if c, err := LoadClient(); err != nil || c.Addr != "shell:2" {
		t.Fatalf("client = %+v, %v", c, err)
	}
}

func TestMissingVariablesAreNamed(t *testing.T) {
	clearEnv(t)
	if err := LoadEnvFile(filepath.Join(t.TempDir(), "absent")); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	_, err := LoadServer()
	if err == nil {
		t.Fatal("empty environment accepted")
	}
	for _, name := range names[1:4] {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

func TestServerAddress(t *testing.T) {
	clearEnv(t)
	t.Setenv("BLINDCART_DB", "test.db")
	t.Setenv("BLINDCART_CATALOG", "products.json")
	t.Setenv("BLINDCART_DISCOUNTS", "discounts.json")

	if c, err := LoadServer(); err != nil || c.Addr != "127.0.0.1:8080" {
		t.Fatalf("server = %+v, %v", c, err)
	}
	t.Setenv("BLINDCART_SERVER_ADDR", "0.0.0.0:8080")
	if c, err := LoadServer(); err != nil || c.Addr != "0.0.0.0:8080" {
		t.Fatalf("server = %+v, %v", c, err)
	}
}

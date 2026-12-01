// Command fhelab generates test key fixtures and runs isolated FHE diagnostics.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
)

type fixtureAccount struct {
	UserID         string `json:"user_id"`
	Profile        string `json:"profile"`
	ServerURL      string `json:"server_url"`
	Activated      bool   `json:"activated"`
	FormatVersion  int    `json:"format_version"`
	LattigoVersion string `json:"lattigo_version"`
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: fhelab <gen-fixtures|depth|wrong-rlk>")
	}
	switch os.Args[1] {
	case "gen-fixtures":
		if err := runGenFixtures(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "depth":
		if err := runDepth(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "wrong-rlk":
		if err := runWrongRLK(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown subcommand %q (expected: gen-fixtures, depth, wrong-rlk)", os.Args[1])
	}
}

func runGenFixtures(args []string) error {
	fsFlags := flag.NewFlagSet("gen-fixtures", flag.ContinueOnError)
	profilesPath := fsFlags.String("profiles", "config/profiles.yaml", "path to CKKS profiles YAML")
	outDir := fsFlags.String("out", filepath.Join("test", "fixtures", "keys"), "output directory for key fixtures")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	profiles, _, err := config.LoadProfiles(*profilesPath)
	if err != nil {
		return err
	}
	p1, ok := profiles["P1"]
	if !ok {
		return fmt.Errorf("profile P1 missing in %s", *profilesPath)
	}
	params, err := p1.Params()
	if err != nil {
		return err
	}
	paramsBytes, err := fhe.MarshalParams(params)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	for _, userID := range []string{"fixture_alice", "fixture_bob"} {
		ks, err := fhe.GenerateKeys(params)
		if err != nil {
			return err
		}
		skBytes, err := fhe.MarshalSK(ks.SK)
		if err != nil {
			return err
		}
		pkBytes, err := fhe.MarshalPK(ks.PK)
		if err != nil {
			return err
		}
		rlkBytes, err := fhe.MarshalRLK(ks.RLK)
		if err != nil {
			return err
		}
		accBytes, err := json.MarshalIndent(fixtureAccount{
			UserID:         userID,
			Profile:        "P1",
			FormatVersion:  fhe.FormatVersion,
			LattigoVersion: fhe.LattigoVersion(),
		}, "", "  ")
		if err != nil {
			return err
		}
		accBytes = append(accBytes, '\n')

		userDir := filepath.Join(*outDir, userID)
		if err := os.MkdirAll(userDir, 0o755); err != nil {
			return err
		}
		files := []struct {
			name string
			data []byte
			perm fs.FileMode
		}{
			{"account.json", accBytes, 0o644},
			{"params.bin", paramsBytes, 0o644},
			{"secret.key", skBytes, 0o600},
			{"public.key", pkBytes, 0o644},
			{"relin.key", rlkBytes, 0o644},
		}
		for _, item := range files {
			if err := os.WriteFile(filepath.Join(userDir, item.name), item.data, item.perm); err != nil {
				return err
			}
		}
	}

	readme := "# Test Key Fixtures\n\nKeys in this directory (`fixture_alice`, `fixture_bob`, profile `P1`) are strictly for automated tests.\nNever use them for real accounts or production deployments.\n"
	return os.WriteFile(filepath.Join(*outDir, "README.md"), []byte(readme), 0o644)
}

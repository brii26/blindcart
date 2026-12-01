package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
)

func runWrongRLK(args []string) error {
	fsFlags := flag.NewFlagSet("wrong-rlk", flag.ContinueOnError)
	profilesPath := fsFlags.String("profiles", "config/profiles.yaml", "path to CKKS profiles YAML")
	profileFlag := fsFlags.String("profile", "all", "profile name (P1, P2, or all)")
	outDir := fsFlags.String("out", filepath.Join("results", "scenarios"), "output directory")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	profiles, _, err := config.LoadProfiles(*profilesPath)
	if err != nil {
		return err
	}
	var pairs [][2]string
	switch *profileFlag {
	case "all":
		pairs = [][2]string{{"P1", "P2"}, {"P2", "P1"}}
	case "P1":
		pairs = [][2]string{{"P1", "P2"}}
	case "P2":
		pairs = [][2]string{{"P2", "P1"}}
	default:
		return fmt.Errorf("profile %q not supported", *profileFlag)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	reports := make([]*fhe.WrongRLKReport, 0, len(pairs))
	for _, pair := range pairs {
		curP, err := profiles[pair[0]].Params()
		if err != nil {
			return err
		}
		otherP, err := profiles[pair[1]].Params()
		if err != nil {
			return err
		}
		rep, err := fhe.RunWrongRLKExperiment(pair[0], curP, otherP)
		if err != nil {
			return err
		}
		reports = append(reports, rep)
	}

	outBytes, err := json.MarshalIndent(map[string]any{
		"scenario": "U09",
		"profiles": reports,
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*outDir, "U09.json"), append(outBytes, '\n'), 0o644)
}

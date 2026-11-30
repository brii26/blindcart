package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
)

func runDepth(args []string) error {
	fsFlags := flag.NewFlagSet("depth", flag.ContinueOnError)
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
	var names []string
	if *profileFlag == "all" {
		names = []string{"P1", "P2"}
	} else {
		if _, ok := profiles[*profileFlag]; !ok {
			return fmt.Errorf("profile %q not found in %s", *profileFlag, *profilesPath)
		}
		names = []string{*profileFlag}
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	reports := make([]*fhe.DepthReport, 0, len(names))
	for _, name := range names {
		params, err := profiles[name].Params()
		if err != nil {
			return err
		}
		rep, err := fhe.RunDepthExperiment(name, params)
		if err != nil {
			return err
		}
		reports = append(reports, rep)
		if err := writeDepthCSV(filepath.Join(*outDir, "U07-"+name+".csv"), rep); err != nil {
			return err
		}
	}

	summaryBytes, err := json.MarshalIndent(map[string]any{
		"scenario": "U07",
		"profiles": reports,
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*outDir, "U07.json"), append(summaryBytes, '\n'), 0o644)
}

func writeDepthCSV(path string, rep *fhe.DepthReport) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	w := csv.NewWriter(f)
	header := []string{"variation", "step", "level_before", "level_after", "log2_scale_before", "log2_scale_after", "decoded", "ref", "e_abs", "e_rel", "error"}
	if err := w.Write(header); err != nil {
		return err
	}
	all := append(append([]fhe.DepthStep{}, rep.Rescaled...), rep.Unrescaled...)
	all = append(all, rep.BillPlusExtra...)
	for _, s := range all {
		row := []string{
			s.Variation,
			strconv.Itoa(s.Step),
			strconv.Itoa(s.LevelBefore),
			strconv.Itoa(s.LevelAfter),
			fmt.Sprintf("%.4f", s.ScaleBefore),
			fmt.Sprintf("%.4f", s.ScaleAfter),
			fmt.Sprintf("%.10g", s.Decoded),
			fmt.Sprintf("%.10g", s.Ref),
			fmt.Sprintf("%.6e", s.AbsErr),
			fmt.Sprintf("%.6e", s.RelErr),
			s.Err,
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

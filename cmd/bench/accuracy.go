package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
)

const accuracyAbsTol = 0.01

type accuracyOp struct {
	Op           string `json:"op"`
	Amount       string `json:"amount,omitempty"`
	ProductCode  string `json:"product_code,omitempty"`
	DiscountCode string `json:"discount_code,omitempty"`
	Quantity     int    `json:"quantity,omitempty"`
}

type accuracySeries struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Ops         []accuracyOp `json:"ops"`
}

type accuracySummaryRow struct {
	Profile      string
	Series       string
	NOps         int
	MaxAbsErr    float64
	MeanAbsErr   float64
	MaxRelErr    string
	ExceedAbsTol int
}

func runAccuracy(args []string) error {
	fs := flag.NewFlagSet("accuracy", flag.ContinueOnError)
	profilesPath := fs.String("profiles", "config/profiles.yaml", "path to CKKS profiles YAML")
	profileFlag := fs.String("profile", "all", "profile name (P1, P2, or all)")
	catalogPath := fs.String("catalog", "data/catalog.json", "path to catalog JSON")
	discountsPath := fs.String("discounts", "data/discounts.json", "path to discounts JSON")
	dataDir := fs.String("data", filepath.Join("test", "data", "accuracy"), "directory with S1..S5 JSON series")
	outDir := fs.String("out", filepath.Join("results", "accuracy"), "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	profiles, _, err := config.LoadProfiles(*profilesPath)
	if err != nil {
		return err
	}
	profileNames, err := resolveProfiles(profiles, *profileFlag)
	if err != nil {
		return err
	}
	cat, err := catalog.Load(*catalogPath, *discountsPath)
	if err != nil {
		return err
	}
	seriesList, err := loadAccuracySeries(*dataDir)
	if err != nil {
		return err
	}

	var summaryRows []accuracySummaryRow
	for _, profName := range profileNames {
		env, err := startBenchEnv(profiles, profName, cat, config.DefaultBatchMax)
		if err != nil {
			return err
		}
		profDir := filepath.Join(*outDir, profName)
		if err := os.MkdirAll(profDir, 0o755); err != nil {
			env.Close()
			return err
		}
		for _, series := range seriesList {
			sum, err := evalAccuracySeries(env, profName, series, filepath.Join(profDir, strings.ToLower(series.Name)+".csv"))
			if err != nil {
				env.Close()
				return err
			}
			summaryRows = append(summaryRows, sum)
		}
		env.Close()
	}

	return writeAccuracySummary(filepath.Join(*outDir, "summary.csv"), summaryRows)
}

func resolveProfiles(profiles map[string]config.Profile, flagVal string) ([]string, error) {
	if flagVal == "all" {
		names := make([]string, 0, len(profiles))
		for k := range profiles {
			names = append(names, k)
		}
		sort.Strings(names)
		return names, nil
	}
	if _, ok := profiles[flagVal]; !ok {
		return nil, fmt.Errorf("profile %q not found", flagVal)
	}
	return []string{flagVal}, nil
}

func loadAccuracySeries(dir string) ([]accuracySeries, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no series JSON files in %s", dir)
	}
	out := make([]accuracySeries, 0, len(files))
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var s accuracySeries
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func evalAccuracySeries(env *benchEnv, profName string, s accuracySeries, csvPath string) (accuracySummaryRow, error) {
	userID := strings.ToLower("acc_" + profName + "_" + s.Name)
	if err := env.createAndActivate(userID, profName); err != nil {
		return accuracySummaryRow{}, err
	}

	f, err := os.Create(csvPath)
	if err != nil {
		return accuracySummaryRow{}, err
	}
	defer func() { _ = f.Close() }()

	w := csv.NewWriter(f)
	header := []string{
		"step", "op", "input",
		"ref_bill", "dec_bill_raw", "bill_e_abs", "bill_e_rel",
		"ref_balance", "dec_balance_raw", "bal_e_abs", "bal_e_rel",
		"balance_level", "balance_log_scale",
	}
	if err := w.Write(header); err != nil {
		return accuracySummaryRow{}, err
	}

	refBal := big.NewRat(0, 1)
	var maxAbs, sumAbs, maxRel float64
	hasRel := false
	exceed := 0

	for i, op := range s.Ops {
		stepStr := strconv.Itoa(i + 1)
		switch op.Op {
		case "topup":
			amt, err := parseRat(op.Amount)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			refBal = new(big.Rat).Add(refBal, amt)
			resp, err := env.topup(userID, op.Amount)
			if err != nil {
				return accuracySummaryRow{}, fmt.Errorf("%s %s step %d: %w", profName, s.Name, i+1, err)
			}
			balAbs, balRelStr, balRel, balHasRel, err := computeRatErrors(refBal, resp.Balance.DecryptedRaw)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			maxAbs = max(maxAbs, balAbs)
			sumAbs += balAbs
			if balHasRel && (!hasRel || balRel > maxRel) {
				maxRel, hasRel = balRel, true
			}
			if balAbs > accuracyAbsTol {
				exceed++
			}
			row := []string{
				stepStr, "topup", op.Amount,
				"", "", "", "",
				ratDecimal(refBal), resp.Balance.DecryptedRaw, fmt.Sprintf("%.10e", balAbs), balRelStr,
				strconv.Itoa(resp.Balance.Ciphertext.Level), fmt.Sprintf("%.6f", resp.Balance.Ciphertext.LogScale),
			}
			if err := w.Write(row); err != nil {
				return accuracySummaryRow{}, err
			}

		case "transact":
			prod, err := env.catalog.Product(op.ProductCode)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			disc, err := env.catalog.Discount(op.DiscountCode)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			refBill, err := calcBillRat(prod, op.Quantity, disc)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			refBal = new(big.Rat).Sub(refBal, refBill)

			resp, err := env.transact(userID, op.ProductCode, op.DiscountCode, op.Quantity)
			if err != nil {
				return accuracySummaryRow{}, fmt.Errorf("%s %s step %d: %w", profName, s.Name, i+1, err)
			}
			billAbs, billRelStr, billRel, billHasRel, err := computeRatErrors(refBill, resp.Bill.DecryptedRaw)
			if err != nil {
				return accuracySummaryRow{}, err
			}
			balAbs, balRelStr, balRel, balHasRel, err := computeRatErrors(refBal, resp.Balance.DecryptedRaw)
			if err != nil {
				return accuracySummaryRow{}, err
			}

			maxAbs = max(maxAbs, max(billAbs, balAbs))
			sumAbs += balAbs
			if billHasRel && (!hasRel || billRel > maxRel) {
				maxRel, hasRel = billRel, true
			}
			if balHasRel && (!hasRel || balRel > maxRel) {
				maxRel, hasRel = balRel, true
			}
			if balAbs > accuracyAbsTol {
				exceed++
			}
			inputDesc := fmt.Sprintf("%s*%d(%s)", op.ProductCode, op.Quantity, op.DiscountCode)
			row := []string{
				stepStr, "transact", inputDesc,
				ratDecimal(refBill), resp.Bill.DecryptedRaw, fmt.Sprintf("%.10e", billAbs), billRelStr,
				ratDecimal(refBal), resp.Balance.DecryptedRaw, fmt.Sprintf("%.10e", balAbs), balRelStr,
				strconv.Itoa(resp.Balance.Ciphertext.Level), fmt.Sprintf("%.6f", resp.Balance.Ciphertext.LogScale),
			}
			if err := w.Write(row); err != nil {
				return accuracySummaryRow{}, err
			}

		default:
			return accuracySummaryRow{}, fmt.Errorf("unknown op %q", op.Op)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return accuracySummaryRow{}, err
	}

	meanAbs := 0.0
	if len(s.Ops) > 0 {
		meanAbs = sumAbs / float64(len(s.Ops))
	}
	maxRelStr := "undefined"
	if hasRel {
		maxRelStr = fmt.Sprintf("%.10e", maxRel)
	}
	return accuracySummaryRow{
		Profile:      profName,
		Series:       s.Name,
		NOps:         len(s.Ops),
		MaxAbsErr:    maxAbs,
		MeanAbsErr:   meanAbs,
		MaxRelErr:    maxRelStr,
		ExceedAbsTol: exceed,
	}, nil
}

func writeAccuracySummary(path string, rows []accuracySummaryRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"profile", "series", "n_ops", "max_e_abs", "mean_e_abs", "max_e_rel", "exceed_abs_tol"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			r.Profile,
			r.Series,
			strconv.Itoa(r.NOps),
			fmt.Sprintf("%.10e", r.MaxAbsErr),
			fmt.Sprintf("%.10e", r.MeanAbsErr),
			r.MaxRelErr,
			strconv.Itoa(r.ExceedAbsTol),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tuneinsight/lattigo/v6/core/rlwe"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/stats"
	"github.com/brii26/blindcart/internal/wire"
)

type perfSummaryRow struct {
	Profile string
	Metric  string
	N       int
	Median  float64
	P95     float64
}

type sizeRow struct {
	Profile   string
	Artifact  string
	Binary    int
	Base64    int
	BinaryKiB float64
	Base64KiB float64
	Ratio     float64
}

type benchEnvironment struct {
	CPUModel         string `json:"cpu_model"`
	CPUCores         int    `json:"cpu_cores"`
	RAMBytes         uint64 `json:"ram_bytes"`
	OS               string `json:"os"`
	Kernel           string `json:"kernel"`
	GoVersion        string `json:"go_version"`
	LattigoVersion   string `json:"lattigo_version"`
	GOMAXPROCS       int    `json:"gomaxprocs"`
	PercentileMethod string `json:"percentile_method"`
	TimestampUTC     string `json:"timestamp_utc"`
}

func runPerf(args []string) error {
	fs := flag.NewFlagSet("perf", flag.ContinueOnError)
	profilesPath := fs.String("profiles", "config/profiles.yaml", "path to CKKS profiles YAML")
	profileFlag := fs.String("profile", "all", "profile name (P1, P2, or all)")
	catalogPath := fs.String("catalog", "data/catalog.json", "path to catalog JSON")
	discountsPath := fs.String("discounts", "data/discounts.json", "path to discounts JSON")
	runs := fs.Int("runs", 30, "measured runs after warm-up")
	warmup := fs.Int("warmup", 5, "warm-up runs excluded from stats")
	outDir := fs.String("out", filepath.Join("results", "bench"), "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runs < 1 || *warmup < 0 {
		return fmt.Errorf("runs must be >= 1 and warmup >= 0")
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
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	if err := writeEnvJSON(filepath.Join(*outDir, "env.json")); err != nil {
		return err
	}

	var summaryRows []perfSummaryRow
	var sizeRows []sizeRow

	for _, profName := range profileNames {
		prof := profiles[profName]
		profDir := filepath.Join(*outDir, profName)
		if err := os.MkdirAll(profDir, 0o755); err != nil {
			return err
		}

		metrics, sizes, err := benchProfile(profName, prof, profiles, cat, *runs, *warmup)
		if err != nil {
			return err
		}
		for _, m := range metrics {
			if err := writeSamplesCSV(filepath.Join(profDir, m.name+".csv"), m.samples); err != nil {
				return err
			}
			med, p95, err := stats.Summary(m.samples)
			if err != nil {
				return err
			}
			summaryRows = append(summaryRows, perfSummaryRow{
				Profile: profName,
				Metric:  m.name,
				N:       len(m.samples),
				Median:  med,
				P95:     p95,
			})
		}
		sizeRows = append(sizeRows, sizes...)
	}

	if err := writePerfSummaryCSV(filepath.Join(*outDir, "summary.csv"), summaryRows); err != nil {
		return err
	}
	return writeSizeCSV(filepath.Join(*outDir, "sizes.csv"), sizeRows)
}

type metricSamples struct {
	name    string
	samples []float64
}

func measureLoop(runs, warmup int, fn func() error) ([]float64, error) {
	samples := make([]float64, 0, runs)
	for i := range warmup + runs {
		t0 := time.Now()
		if err := fn(); err != nil {
			return nil, err
		}
		dt := float64(time.Since(t0).Nanoseconds())
		if i >= warmup {
			samples = append(samples, dt)
		}
	}
	return samples, nil
}

func benchProfile(profName string, prof config.Profile, profiles map[string]config.Profile, cat *catalog.Catalog, runs, warmup int) ([]metricSamples, []sizeRow, error) {
	var out []metricSamples
	record := func(name string, s []float64) {
		out = append(out, metricSamples{name: name, samples: s})
	}

	// 1. Keygen (params, sk+pk, rlk, and total)
	pSamples := make([]float64, 0, runs)
	skpkSamples := make([]float64, 0, runs)
	rlkSamples := make([]float64, 0, runs)
	totalKG := make([]float64, 0, runs)
	for i := range warmup + runs {
		tAll := time.Now()
		t0 := time.Now()
		params, err := prof.Params()
		if err != nil {
			return nil, nil, err
		}
		dParams := float64(time.Since(t0).Nanoseconds())

		t1 := time.Now()
		kgen := rlwe.NewKeyGenerator(params)
		sk, _ := kgen.GenKeyPairNew()
		dSKPK := float64(time.Since(t1).Nanoseconds())

		t2 := time.Now()
		_ = kgen.GenRelinearizationKeyNew(sk)
		dRLK := float64(time.Since(t2).Nanoseconds())
		dAll := float64(time.Since(tAll).Nanoseconds())

		if i >= warmup {
			pSamples = append(pSamples, dParams)
			skpkSamples = append(skpkSamples, dSKPK)
			rlkSamples = append(rlkSamples, dRLK)
			totalKG = append(totalKG, dAll)
		}
	}
	record("keygen_params", pSamples)
	record("keygen_sk_pk", skpkSamples)
	record("keygen_rlk", rlkSamples)
	record("keygen_total", totalKG)

	// Shared fixed context for client crypto, server eval, and artifact sizes.
	params, err := prof.Params()
	if err != nil {
		return nil, nil, err
	}
	ks, err := fhe.GenerateKeys(params)
	if err != nil {
		return nil, nil, err
	}
	pub := ks.Public()
	enc := fhe.NewEncryptorWithLimit(pub, prof.MaxAbsValue)
	dec := fhe.NewDecryptor(ks)
	eval := fhe.NewEvaluator(pub)

	balCT, _ := enc.EncryptScalar(100000)
	amtCT, _ := enc.EncryptScalar(50000)
	qtyCT, _ := enc.EncryptScalar(2)
	metaCT, _ := enc.EncryptVector([]float64{1, 2, 3})
	billInput := fhe.BillInput{Price: 12500, DiscountFactor: 0.9, FixedDiscount: 500}
	txRes, err := fhe.EvalTransact(pub, balCT, qtyCT, billInput)
	if err != nil {
		return nil, nil, err
	}

	// 2. Client crypto
	if s, err := measureLoop(runs, warmup, func() error { _, e := enc.EncryptScalar(50000); return e }); err != nil {
		return nil, nil, err
	} else {
		record("client_enc_amount", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := enc.EncryptScalar(2); return e }); err != nil {
		return nil, nil, err
	} else {
		record("client_enc_quantity", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := enc.EncryptVector([]float64{1, 2, 3}); return e }); err != nil {
		return nil, nil, err
	} else {
		record("client_enc_metadata", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := dec.DecryptScalar(txRes.NewBalance); return e }); err != nil {
		return nil, nil, err
	} else {
		record("client_dec_balance", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := dec.DecryptScalar(txRes.Bill); return e }); err != nil {
		return nil, nil, err
	} else {
		record("client_dec_bill", s)
	}

	// 3. Server primitive & service evaluations (no HTTP/DB)
	maxLvl := params.MaxLevel()
	cpCT, _ := enc.EncryptAt([]float64{12500}, maxLvl, eval.ScaleForExactRescale(maxLvl))
	cdCT, _ := enc.EncryptAt([]float64{0.9}, maxLvl-1, eval.ScaleForExactRescale(maxLvl-1))
	mulCT, _ := eval.Mul(cpCT, qtyCT)
	relinCT, _ := eval.Relinearize(mulCT)
	balAtL2 := eval.AlignLevel(balCT, maxLvl-2)

	if s, err := measureLoop(runs, warmup, func() error {
		_, e := enc.EncryptAt([]float64{12500}, maxLvl, eval.ScaleForExactRescale(maxLvl))
		return e
	}); err != nil {
		return nil, nil, err
	} else {
		record("eval_enc_price", s)
	}
	if s, err := measureLoop(runs, warmup, func() error {
		_, e := enc.EncryptAt([]float64{0.9}, maxLvl-1, eval.ScaleForExactRescale(maxLvl-1))
		return e
	}); err != nil {
		return nil, nil, err
	} else {
		record("eval_enc_discount", s)
	}
	if s, err := measureLoop(runs, warmup, func() error {
		_, e := enc.EncryptAt([]float64{500}, maxLvl-2, params.DefaultScale())
		return e
	}); err != nil {
		return nil, nil, err
	} else {
		record("eval_enc_fixed", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := eval.Mul(cpCT, qtyCT); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_mul", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := eval.Relinearize(mulCT); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_relinearize", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := eval.Rescale(relinCT); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_rescale", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _ = eval.AlignLevel(balCT, maxLvl-2); return nil }); err != nil {
		return nil, nil, err
	} else {
		record("eval_droplevel", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := eval.Add(balAtL2, amtCT); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_add", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := eval.Sub(balAtL2, txRes.Bill); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_sub", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := fhe.EvalTopup(pub, balAtL2, amtCT); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_topup", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := fhe.EvalTransact(pub, balAtL2, qtyCT, billInput); return e }); err != nil {
		return nil, nil, err
	} else {
		record("eval_transact", s)
	}
	_ = cdCT

	// 4. End-to-end via real local client HTTP API -> server HTTP API -> SQLite
	env, err := startBenchEnv(profiles, profName, cat, config.DefaultBatchMax)
	if err != nil {
		return nil, nil, err
	}
	defer env.Close()
	userID := strings.ToLower("perf_" + profName)
	if err := env.createAndActivate(userID, profName); err != nil {
		return nil, nil, err
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := env.topup(userID, "10000"); return e }); err != nil {
		return nil, nil, err
	} else {
		record("e2e_topup", s)
	}
	if s, err := measureLoop(runs, warmup, func() error { _, e := env.transact(userID, "P001", "COMBO", 2); return e }); err != nil {
		return nil, nil, err
	} else {
		record("e2e_transact", s)
	}

	// 5. Artifact and JSON body sizes
	var sizes []sizeRow
	addSize := func(name string, obj any) error {
		binLen, b64Len, err := fhe.SizeOf(obj)
		if err != nil {
			return err
		}
		sizes = append(sizes, makeSizeRow(profName, name, binLen, b64Len))
		return nil
	}
	for _, item := range []struct {
		name string
		obj  any
	}{
		{"params", params},
		{"sk", ks.SK},
		{"pk", ks.PK},
		{"rlk", ks.RLK},
		{"ct_balance_max", balCT},
		{"ct_balance_post_tx", txRes.NewBalance},
		{"ct_quantity", qtyCT},
		{"ct_metadata", metaCT},
		{"ct_bill", txRes.Bill},
	} {
		if err := addSize(item.name, item.obj); err != nil {
			return nil, nil, err
		}
	}

	amtB, _ := fhe.MarshalCT(amtCT)
	postBalB, _ := fhe.MarshalCT(txRes.NewBalance)
	qtyB, _ := fhe.MarshalCT(qtyCT)
	metaB, _ := fhe.MarshalCT(metaCT)
	billB, _ := fhe.MarshalCT(txRes.Bill)

	topReqJSON, _ := json.Marshal(wire.TopupRequest{UserID: userID, Amount: wire.EncodeB64(amtB)})
	topRespJSON, _ := json.Marshal(wire.BalanceResponse{UserID: userID, Balance: wire.EncodeB64(postBalB)})
	txReqJSON, _ := json.Marshal(wire.TransactRequest{
		UserID: userID, ProductCode: "P001", DiscountCode: "COMBO",
		Quantity: wire.EncodeB64(qtyB), Metadata: wire.EncodeB64(metaB),
	})
	txRespJSON, _ := json.Marshal(wire.TransactResponse{
		TransactionID: "00000000-0000-4000-8000-000000000000",
		Bill:          wire.EncodeB64(billB),
		Balance:       wire.EncodeB64(postBalB),
	})
	sizes = append(sizes,
		makeSizeRow(profName, "json_topup_req", len(topReqJSON), len(topReqJSON)),
		makeSizeRow(profName, "json_topup_resp", len(topRespJSON), len(topRespJSON)),
		makeSizeRow(profName, "json_transact_req", len(txReqJSON), len(txReqJSON)),
		makeSizeRow(profName, "json_transact_resp", len(txRespJSON), len(txRespJSON)),
	)

	return out, sizes, nil
}

func makeSizeRow(profile, name string, binLen, b64Len int) sizeRow {
	ratio := 1.0
	if binLen > 0 {
		ratio = float64(b64Len) / float64(binLen)
	}
	return sizeRow{
		Profile:   profile,
		Artifact:  name,
		Binary:    binLen,
		Base64:    b64Len,
		BinaryKiB: float64(binLen) / 1024,
		Base64KiB: float64(b64Len) / 1024,
		Ratio:     ratio,
	}
}

func writeSamplesCSV(path string, samples []float64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"run", "ns"}); err != nil {
		return err
	}
	for i, ns := range samples {
		if err := w.Write([]string{strconv.Itoa(i + 1), fmt.Sprintf("%.0f", ns)}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func writePerfSummaryCSV(path string, rows []perfSummaryRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"profile", "metric", "n", "median_ns", "p95_ns", "median_ms", "p95_ms", "unit"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			r.Profile,
			r.Metric,
			strconv.Itoa(r.N),
			fmt.Sprintf("%.2f", r.Median),
			fmt.Sprintf("%.2f", r.P95),
			fmt.Sprintf("%.6f", r.Median/1e6),
			fmt.Sprintf("%.6f", r.P95/1e6),
			"ms",
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func writeSizeCSV(path string, rows []sizeRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"profile", "artifact", "binary_bytes", "base64_bytes", "binary_kib", "base64_kib", "b64_overhead_ratio"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			r.Profile,
			r.Artifact,
			strconv.Itoa(r.Binary),
			strconv.Itoa(r.Base64),
			fmt.Sprintf("%.3f", r.BinaryKiB),
			fmt.Sprintf("%.3f", r.Base64KiB),
			fmt.Sprintf("%.4f", r.Ratio),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func writeEnvJSON(path string) error {
	env := benchEnvironment{
		CPUModel:         readCPUModel(),
		CPUCores:         runtime.NumCPU(),
		RAMBytes:         readMemTotalBytes(),
		OS:               runtime.GOOS + "/" + runtime.GOARCH,
		Kernel:           readKernelVersion(),
		GoVersion:        runtime.Version(),
		LattigoVersion:   fhe.LattigoVersion(),
		GOMAXPROCS:       runtime.GOMAXPROCS(0),
		PercentileMethod: "nearest-rank: ceil(0.95*n) 1-based; median: midpoint average for even n",
		TimestampUTC:     time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func readCPUModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.HasPrefix(line, "model name") {
				if _, val, ok := strings.Cut(line, ":"); ok {
					return strings.TrimSpace(val)
				}
			}
		}
	}
	return runtime.GOARCH
}

func readMemTotalBytes() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.ParseUint(fields[1], 10, 64)
				if err == nil {
					return kb * 1024
				}
			}
		}
	}
	return 0
}

func readKernelVersion() string {
	if out, err := exec.Command("uname", "-srm").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return runtime.GOOS
}

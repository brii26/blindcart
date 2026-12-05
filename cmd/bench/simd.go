package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/client"
	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/stats"
	"github.com/brii26/blindcart/internal/wire"
)

type simdSpecItem struct {
	ProductCode  string
	DiscountCode string
	Quantity     int
}

var simdTestCatalog = []simdSpecItem{
	{ProductCode: "P001", DiscountCode: "COMBO", Quantity: 2},
	{ProductCode: "P002", DiscountCode: "HEMAT10", Quantity: 3},
	{ProductCode: "P003", DiscountCode: "POTONG500", Quantity: 1},
	{ProductCode: "P004", DiscountCode: "SETENGAH", Quantity: 2},
	{ProductCode: "P001", DiscountCode: "", Quantity: 4},
	{ProductCode: "P002", DiscountCode: "COMBO", Quantity: 2},
	{ProductCode: "P003", DiscountCode: "HEMAT10", Quantity: 3},
	{ProductCode: "P004", DiscountCode: "POTONG500", Quantity: 1},
}

type simdSummaryRow struct {
	Profile        string
	N              int
	Mode           string
	Metric         string
	Runs           int
	MedianMS       float64
	P95MS          float64
	SpeedupMedian  float64
	QtyBinBytes    int
	BillsBinBytes  int
	TotalJSONBytes int
	SizeRatio      float64
}

func runSIMD(args []string) error {
	fs := flag.NewFlagSet("simd", flag.ContinueOnError)
	profilesPath := fs.String("profiles", "config/profiles.yaml", "path to CKKS profiles YAML")
	profileFlag := fs.String("profile", "all", "profile name (P1, P2, or all)")
	catalogPath := fs.String("catalog", "data/catalog.json", "path to catalog JSON")
	discountsPath := fs.String("discounts", "data/discounts.json", "path to discounts JSON")
	nsFlag := fs.String("ns", "2,8", "comma-separated batch sizes")
	runs := fs.Int("runs", 30, "measured runs after warm-up")
	warmup := fs.Int("warmup", 5, "warm-up runs excluded from stats")
	outDir := fs.String("out", filepath.Join("results", "simd"), "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ns, err := parseBatchSizes(*nsFlag)
	if err != nil {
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
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	var correctnessRows [][]string
	var summaryRows []simdSummaryRow

	for _, profName := range profileNames {
		prof := profiles[profName]
		params, err := prof.Params()
		if err != nil {
			return err
		}
		ks, err := fhe.GenerateKeys(params)
		if err != nil {
			return err
		}
		pub := ks.Public()
		enc := fhe.NewEncryptorWithLimit(pub, prof.MaxAbsValue)
		dec := fhe.NewDecryptor(ks)

		profDir := filepath.Join(*outDir, profName)
		if err := os.MkdirAll(profDir, 0o755); err != nil {
			return err
		}

		env, err := startBenchEnv(profiles, profName, cat, config.DefaultBatchMax)
		if err != nil {
			return err
		}
		userID := strings.ToLower("simd_" + profName)
		if err := env.createAndActivate(userID, profName); err != nil {
			env.Close()
			return err
		}

		for _, n := range ns {
			items, batchInputs, wireItems, localItems, qtys, refs, err := buildSIMDInputs(cat, n)
			if err != nil {
				env.Close()
				return err
			}

			// Correctness check for n = 2 and n = 8 (or any n <= 8).
			qtyVecCT, err := enc.EncryptVector(qtys)
			if err != nil {
				env.Close()
				return err
			}
			billsCT, _, err := fhe.EvalBatchBills(pub, qtyVecCT, batchInputs)
			if err != nil {
				env.Close()
				return err
			}
			batchDec, err := dec.DecryptVector(billsCT, n)
			if err != nil {
				env.Close()
				return err
			}
			balCT, _ := enc.EncryptScalar(1000000)
			for i := range n {
				qSingleCT, _ := enc.EncryptScalar(qtys[i])
				singleRes, err := fhe.EvalTransact(pub, balCT, qSingleCT, fhe.BillInput(batchInputs[i]))
				if err != nil {
					env.Close()
					return err
				}
				singleVal, _ := dec.DecryptScalar(singleRes.Bill)
				refF, _ := refs[i].Float64()
				correctnessRows = append(correctnessRows, []string{
					profName,
					strconv.Itoa(n),
					strconv.Itoa(i),
					items[i].ProductCode,
					items[i].DiscountCode,
					strconv.Itoa(items[i].Quantity),
					ratDecimal(refs[i]),
					strconv.FormatFloat(batchDec[i], 'g', 17, 64),
					fmt.Sprintf("%.10e", math.Abs(refF-batchDec[i])),
					strconv.FormatFloat(singleVal, 'g', 17, 64),
					fmt.Sprintf("%.10e", math.Abs(refF-singleVal)),
				})
			}

			// Sizes (1 batch CT pair vs n single CT pairs)
			qtySingleCT, _ := enc.EncryptScalar(qtys[0])
			singleRes, _ := fhe.EvalTransact(pub, balCT, qtySingleCT, fhe.BillInput(batchInputs[0]))
			qtyBatchBin, _, _ := fhe.SizeOf(qtyVecCT)
			billsBatchBin, _, _ := fhe.SizeOf(billsCT)
			qtySingleBin, _, _ := fhe.SizeOf(qtySingleCT)
			billSingleBin, _, _ := fhe.SizeOf(singleRes.Bill)

			qtyVecB, _ := fhe.MarshalCT(qtyVecCT)
			billsBatchB, _ := fhe.MarshalCT(billsCT)
			batchReqJSON, _ := json.Marshal(wire.BatchBillsRequest{UserID: userID, Items: wireItems, Quantities: wire.EncodeB64(qtyVecB)})
			batchRespJSON, _ := json.Marshal(wire.BatchBillsResponse{UserID: userID, N: n, Bills: wire.EncodeB64(billsBatchB)})
			batchJSONBytes := len(batchReqJSON) + len(batchRespJSON)

			qtySingleB, _ := fhe.MarshalCT(qtySingleCT)
			billSingleB, _ := fhe.MarshalCT(singleRes.Bill)
			singleReqJSON, _ := json.Marshal(wire.TransactRequest{
				UserID: userID, ProductCode: items[0].ProductCode, DiscountCode: items[0].DiscountCode,
				Quantity: wire.EncodeB64(qtySingleB), Metadata: wire.EncodeB64(qtySingleB),
			})
			singleRespJSON, _ := json.Marshal(wire.TransactResponse{
				TransactionID: "00000000-0000-4000-8000-000000000000",
				Bill:          wire.EncodeB64(billSingleB),
				Balance:       wire.EncodeB64(billSingleB),
			})
			singleJSONBytes := n * (len(singleReqJSON) + len(singleRespJSON))

			// Server evaluation samples: 1 batch vs n sequential single bill evaluations.
			batchEvalSamples, err := measureLoop(*runs, *warmup, func() error {
				_, _, e := fhe.EvalBatchBills(pub, qtyVecCT, batchInputs)
				return e
			})
			if err != nil {
				env.Close()
				return err
			}
			singleEvalSamples, err := measureLoop(*runs, *warmup, func() error {
				for i := range n {
					if _, e := fhe.EvalTransact(pub, balCT, qtySingleCT, fhe.BillInput(batchInputs[i])); e != nil {
						return e
					}
				}
				return nil
			})
			if err != nil {
				env.Close()
				return err
			}

			// End-to-end samples: 1 local batch call vs n single transact calls.
			batchE2ESamples, err := measureLoop(*runs, *warmup, func() error {
				_, e := env.batchBills(userID, localItems)
				return e
			})
			if err != nil {
				env.Close()
				return err
			}
			singleE2ESamples, err := measureLoop(*runs, *warmup, func() error {
				for i := range n {
					if _, e := env.transact(userID, items[i].ProductCode, items[i].DiscountCode, items[i].Quantity); e != nil {
						return e
					}
				}
				return nil
			})
			if err != nil {
				env.Close()
				return err
			}

			for _, entry := range []struct {
				name    string
				samples []float64
			}{
				{fmt.Sprintf("n%d_batch_eval", n), batchEvalSamples},
				{fmt.Sprintf("n%d_single_eval", n), singleEvalSamples},
				{fmt.Sprintf("n%d_batch_e2e", n), batchE2ESamples},
				{fmt.Sprintf("n%d_single_e2e", n), singleE2ESamples},
			} {
				if err := writeSamplesCSV(filepath.Join(profDir, entry.name+".csv"), entry.samples); err != nil {
					env.Close()
					return err
				}
			}

			bEvalMed, bEvalP95, _ := stats.Summary(batchEvalSamples)
			sEvalMed, sEvalP95, _ := stats.Summary(singleEvalSamples)
			bE2EMed, bE2EP95, _ := stats.Summary(batchE2ESamples)
			sE2EMed, sE2EP95, _ := stats.Summary(singleE2ESamples)

			sizeRatio := float64(singleJSONBytes) / float64(batchJSONBytes)
			summaryRows = append(summaryRows,
				simdSummaryRow{profName, n, "batch", "server_eval", *runs, bEvalMed / 1e6, bEvalP95 / 1e6, sEvalMed / bEvalMed, qtyBatchBin, billsBatchBin, batchJSONBytes, sizeRatio},
				simdSummaryRow{profName, n, "single", "server_eval", *runs, sEvalMed / 1e6, sEvalP95 / 1e6, 1.0, n * qtySingleBin, n * billSingleBin, singleJSONBytes, 1.0},
				simdSummaryRow{profName, n, "batch", "e2e", *runs, bE2EMed / 1e6, bE2EP95 / 1e6, sE2EMed / bE2EMed, qtyBatchBin, billsBatchBin, batchJSONBytes, sizeRatio},
				simdSummaryRow{profName, n, "single", "e2e", *runs, sE2EMed / 1e6, sE2EP95 / 1e6, 1.0, n * qtySingleBin, n * billSingleBin, singleJSONBytes, 1.0},
			)
		}
		env.Close()
	}

	if err := writeSIMDCorrectness(filepath.Join(*outDir, "correctness.csv"), correctnessRows); err != nil {
		return err
	}
	return writeSIMDSummary(filepath.Join(*outDir, "summary.csv"), summaryRows)
}

func parseBatchSizes(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid batch size %q", p)
		}
		out = append(out, n)
	}
	return out, nil
}

func buildSIMDInputs(cat *catalog.Catalog, n int) (
	[]simdSpecItem, []fhe.BatchItem, []wire.BatchBillItem, []client.BatchBillLocalItemRequest, []float64, []*big.Rat, error,
) {
	items := make([]simdSpecItem, n)
	batchInputs := make([]fhe.BatchItem, n)
	wireItems := make([]wire.BatchBillItem, n)
	localItems := make([]client.BatchBillLocalItemRequest, n)
	qtys := make([]float64, n)
	refs := make([]*big.Rat, n)

	for i := range n {
		spec := simdTestCatalog[i%len(simdTestCatalog)]
		items[i] = spec
		prod, err := cat.Product(spec.ProductCode)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		disc, err := cat.Discount(spec.DiscountCode)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		bi, err := cat.BillInput(prod, disc)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		batchInputs[i] = fhe.BatchItem(bi)
		wireItems[i] = wire.BatchBillItem{ProductCode: spec.ProductCode, DiscountCode: spec.DiscountCode}
		dCode := spec.DiscountCode
		localItems[i] = client.BatchBillLocalItemRequest{
			ProductCode:  spec.ProductCode,
			DiscountCode: &dCode,
			Quantity:     json.Number(strconv.Itoa(spec.Quantity)),
		}
		qtys[i] = float64(spec.Quantity)
		ref, err := calcBillRat(prod, spec.Quantity, disc)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		refs[i] = ref
	}
	return items, batchInputs, wireItems, localItems, qtys, refs, nil
}

func writeSIMDCorrectness(path string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"profile", "n", "slot", "product_code", "discount_code", "quantity", "ref_bill", "batch_bill_raw", "batch_e_abs", "single_bill_raw", "single_e_abs"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write(r); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func writeSIMDSummary(path string, rows []simdSummaryRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"profile", "n", "mode", "metric", "runs", "median_ms", "p95_ms", "speedup_median", "qty_bin_bytes", "bills_bin_bytes", "total_json_bytes", "size_ratio"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			r.Profile,
			strconv.Itoa(r.N),
			r.Mode,
			r.Metric,
			strconv.Itoa(r.Runs),
			fmt.Sprintf("%.6f", r.MedianMS),
			fmt.Sprintf("%.6f", r.P95MS),
			fmt.Sprintf("%.3f", r.SpeedupMedian),
			strconv.Itoa(r.QtyBinBytes),
			strconv.Itoa(r.BillsBinBytes),
			strconv.Itoa(r.TotalJSONBytes),
			fmt.Sprintf("%.3f", r.SizeRatio),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

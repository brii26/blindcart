"""Generate summary tables and PNG charts from results/{accuracy,bench,simd}."""

from __future__ import annotations

from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
import pandas as pd

RESULTS_DIR = Path("results")
OUT_DIR = RESULTS_DIR / "analysis"


def write_markdown_table(df: pd.DataFrame, path: Path, title: str) -> None:
    headers = list(df.columns)
    lines = [
        f"# {title}",
        "",
        "| " + " | ".join(headers) + " |",
        "| " + " | ".join("---" for _ in headers) + " |",
    ]
    for _, row in df.iterrows():
        lines.append("| " + " | ".join(str(row[c]) for c in headers) + " |")
    lines.append("")
    path.write_text("\n".join(lines), encoding="utf-8")


def build_perf_tables() -> pd.DataFrame:
    summary_path = RESULTS_DIR / "bench" / "summary.csv"
    df = pd.read_csv(summary_path)
    df["median_us"] = (df["median_ns"] / 1e3).map(lambda v: f"{v:.2f}")
    df["p95_us"] = (df["p95_ns"] / 1e3).map(lambda v: f"{v:.2f}")
    out_df = df[["profile", "metric", "n", "median_ms", "p95_ms", "median_us", "p95_us", "unit"]].copy()
    out_df["median_ms"] = out_df["median_ms"].map(lambda v: f"{v:.4f}")
    out_df["p95_ms"] = out_df["p95_ms"].map(lambda v: f"{v:.4f}")
    out_df.to_csv(OUT_DIR / "perf_table.csv", index=False)
    write_markdown_table(out_df, OUT_DIR / "perf_table.md", "Benchmark Latency Summary (ms / us)")
    return df


def build_size_table() -> pd.DataFrame:
    df = pd.read_csv(RESULTS_DIR / "bench" / "sizes.csv")
    fmt_df = df.copy()
    fmt_df["binary_kib"] = fmt_df["binary_kib"].map(lambda v: f"{v:.3f}")
    fmt_df["base64_kib"] = fmt_df["base64_kib"].map(lambda v: f"{v:.3f}")
    fmt_df["b64_overhead_ratio"] = fmt_df["b64_overhead_ratio"].map(lambda v: f"{v:.4f}")
    write_markdown_table(fmt_df, OUT_DIR / "size_table.md", "Artifact and Payload Sizes (bytes & KiB)")
    return df


def build_accuracy_table() -> pd.DataFrame:
    df = pd.read_csv(RESULTS_DIR / "accuracy" / "summary.csv")
    fmt_df = df.copy()
    fmt_df["max_e_abs"] = fmt_df["max_e_abs"].map(lambda v: f"{float(v):.6e}")
    fmt_df["mean_e_abs"] = fmt_df["mean_e_abs"].map(lambda v: f"{float(v):.6e}")
    write_markdown_table(fmt_df, OUT_DIR / "accuracy_table.md", "Accuracy Summary (S1-S5, P1 vs P2)")
    return df


def build_simd_table() -> pd.DataFrame | None:
    simd_path = RESULTS_DIR / "simd" / "summary.csv"
    if not simd_path.exists():
        return None
    df = pd.read_csv(simd_path)
    fmt_df = df.copy()
    fmt_df["median_ms"] = fmt_df["median_ms"].map(lambda v: f"{float(v):.3f}")
    fmt_df["p95_ms"] = fmt_df["p95_ms"].map(lambda v: f"{float(v):.3f}")
    fmt_df["speedup_median"] = fmt_df["speedup_median"].map(lambda v: f"{float(v):.3f}x")
    fmt_df["size_ratio"] = fmt_df["size_ratio"].map(lambda v: f"{float(v):.3f}x")
    write_markdown_table(fmt_df, OUT_DIR / "simd_table.md", "SIMD Batch vs Single Comparison")
    return df


def plot_s5_accuracy() -> None:
    fig, ax = plt.subplots(figsize=(9, 4.8))
    for profile, color in [("P1", "#1f77b4"), ("P2", "#d62728")]:
        p = RESULTS_DIR / "accuracy" / profile / "s5.csv"
        if not p.exists():
            continue
        df = pd.read_csv(p)
        ax.plot(df["step"], df["bal_e_abs"], label=f"{profile} balance e_abs", linewidth=1.6, color=color)
    ax.axhline(0.01, color="#555555", linestyle="--", linewidth=1.1, label="AbsTol = 0.01 IDR")
    ax.set_yscale("log")
    ax.set_title("Balance Absolute Error Over 100-Step Series S5 (P1 vs P2)")
    ax.set_xlabel("Operation Step")
    ax.set_ylabel("Balance |e_abs| (IDR, log scale)")
    ax.grid(True, which="both", linestyle=":", alpha=0.5)
    ax.legend()
    fig.tight_layout()
    fig.savefig(OUT_DIR / "accuracy_s5_e_abs.png", dpi=200)
    plt.close(fig)


def plot_server_eval_boxplot() -> None:
    ops = [
        ("eval_mul", "Mul"),
        ("eval_relinearize", "Relin"),
        ("eval_rescale", "Rescale"),
        ("eval_add", "Add"),
        ("eval_sub", "Sub"),
        ("eval_topup", "Topup"),
        ("eval_transact", "Transact"),
    ]
    fig, axes = plt.subplots(1, 2, figsize=(12, 4.8), sharey=False)
    for ax, profile in zip(axes, ["P1", "P2"]):
        data = []
        labels = []
        for metric, label in ops:
            p = RESULTS_DIR / "bench" / profile / f"{metric}.csv"
            if p.exists():
                s = pd.read_csv(p)["ns"] / 1e6
                data.append(s.values)
                labels.append(label)
        ax.boxplot(data, tick_labels=labels, showfliers=True)
        ax.set_title(f"{profile} Server Evaluation Latency")
        ax.set_xlabel("Operation")
        ax.set_ylabel("Latency (ms)")
        ax.grid(True, axis="y", linestyle=":", alpha=0.5)
    fig.suptitle("Server Homomorphic Evaluation Latency Distribution (n = 30)")
    fig.tight_layout()
    fig.savefig(OUT_DIR / "server_eval_boxplot.png", dpi=200)
    plt.close(fig)


def plot_artifact_sizes(sizes_df: pd.DataFrame) -> None:
    keep = ["sk", "pk", "rlk", "ct_balance_max", "ct_balance_post_tx", "ct_bill"]
    sub = sizes_df[sizes_df["artifact"].isin(keep)].copy()
    fig, axes = plt.subplots(1, 2, figsize=(12, 4.8), sharey=True)
    for ax, profile in zip(axes, ["P1", "P2"]):
        p_df = sub[sub["profile"] == profile].set_index("artifact").loc[keep]
        x = range(len(keep))
        width = 0.38
        ax.bar([i - width / 2 for i in x], p_df["binary_kib"], width=width, label="Binary (KiB)")
        ax.bar([i + width / 2 for i in x], p_df["base64_kib"], width=width, label="Base64 (KiB)")
        ax.set_xticks(list(x), keep, rotation=25, ha="right")
        ax.set_title(f"{profile} Artifact Sizes")
        ax.set_xlabel("Artifact")
        ax.set_ylabel("Size (KiB)")
        ax.grid(True, axis="y", linestyle=":", alpha=0.5)
        ax.legend()
    fig.suptitle("Serialized Binary vs Base64 Artifact Sizes (P1 vs P2)")
    fig.tight_layout()
    fig.savefig(OUT_DIR / "artifact_sizes.png", dpi=200)
    plt.close(fig)


def plot_e2e_latency(perf_df: pd.DataFrame) -> None:
    sub = perf_df[perf_df["metric"].isin(["e2e_topup", "e2e_transact"])].copy()
    categories = ["P1 e2e_topup", "P2 e2e_topup", "P1 e2e_transact", "P2 e2e_transact"]
    meds, p95s = [], []
    for profile, metric in [("P1", "e2e_topup"), ("P2", "e2e_topup"), ("P1", "e2e_transact"), ("P2", "e2e_transact")]:
        row = sub[(sub["profile"] == profile) & (sub["metric"] == metric)].iloc[0]
        meds.append(float(row["median_ms"]))
        p95s.append(float(row["p95_ms"]))

    fig, ax = plt.subplots(figsize=(8.5, 4.8))
    x = range(len(categories))
    width = 0.36
    ax.bar([i - width / 2 for i in x], meds, width=width, label="Median (ms)")
    ax.bar([i + width / 2 for i in x], p95s, width=width, label="P95 (ms)")
    ax.set_xticks(list(x), categories)
    ax.set_title("End-to-End Service Latency (Client + HTTP + Server + SQLite, n = 30)")
    ax.set_xlabel("Profile and Operation")
    ax.set_ylabel("Latency (ms)")
    ax.grid(True, axis="y", linestyle=":", alpha=0.5)
    ax.legend()
    fig.tight_layout()
    fig.savefig(OUT_DIR / "e2e_latency_p1_vs_p2.png", dpi=200)
    plt.close(fig)


def plot_simd_speedup(simd_df: pd.DataFrame | None) -> None:
    if simd_df is None:
        return
    batch = simd_df[simd_df["mode"] == "batch"].copy()
    if batch.empty:
        return
    fig, ax = plt.subplots(figsize=(8.5, 4.8))
    for (profile, metric), grp in batch.groupby(["profile", "metric"]):
        grp = grp.sort_values("n")
        ax.plot(grp["n"], grp["speedup_median"], marker="o", linewidth=1.8, label=f"{profile} {metric}")
    ax.set_title("SIMD Batch Speedup vs Single Processing (Median Latency Ratio)")
    ax.set_xlabel("Batch Size (n items)")
    ax.set_ylabel("Speedup (x faster than n sequential calls)")
    ax.set_xticks(sorted(batch["n"].unique()))
    ax.grid(True, linestyle=":", alpha=0.5)
    ax.legend()
    fig.tight_layout()
    fig.savefig(OUT_DIR / "simd_speedup.png", dpi=200)
    plt.close(fig)


def main() -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    perf_df = build_perf_tables()
    sizes_df = build_size_table()
    build_accuracy_table()
    simd_df = build_simd_table()

    plot_s5_accuracy()
    plot_server_eval_boxplot()
    plot_artifact_sizes(sizes_df)
    plot_e2e_latency(perf_df)
    plot_simd_speedup(simd_df)
    print(f"Wrote analysis tables and charts to {OUT_DIR}")


if __name__ == "__main__":
    main()

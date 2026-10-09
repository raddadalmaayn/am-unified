#!/usr/bin/env python3
"""
rev_tables.py — aggregate the revision benchmark session into the numbers used
by the manuscript (invariance check and three-arrangement comparison).

Inputs: the analysis.json written by client-tests/analyze.js for each arm's
results root (analyze.js reads only txs.jsonl). Output: bench_tables.json and
bench_tables.md, each value carrying the files it was computed from.

Usage: rev_tables.py <results_root>/bench
"""
import json
import statistics as st
import sys
from pathlib import Path

ARMS = {
    "v10_unified_W1": ("v1.0 unified (submitted binary)", "C", 1),
    "v11_unified_W1": ("v1.1 unified", "C", 1),
    "v11_unified_W1_K": ("v1.1 unified, mapping policy enforced", "K", 1),
    "v11_icprov_W1": ("v1.1 InvokeChaincode (icprov->icrep)", "C", 1),
    "v10_unified_W100": ("v1.0 unified (submitted binary)", "G", 100),
    "v11_unified_W100": ("v1.1 unified", "G", 100),
    "v11_icprov_W100": ("v1.1 InvokeChaincode (icprov->icrep)", "G", 100),
    "v11_unified_W20": ("v1.1 unified", "G", 20),
    "v11_icprov_W20": ("v1.1 InvokeChaincode (icprov->icrep)", "G", 20),
}


def summarize(runs):
    def col(f):
        return [f(r) for r in runs if f(r) is not None]
    out = {}
    for key, f in {
        "mean_ms": lambda r: r["latency_total_ms"]["mean"],
        "p50_ms": lambda r: r["latency_total_ms"]["p50"],
        "p95_ms": lambda r: r["latency_total_ms"]["p95"],
        "endorse_median_ms": lambda r: r["latency_endorse_ms"]["median"],
        "order_commit_median_ms": lambda r: r["latency_order_commit_ms"]["median"],
        "steady_tps": lambda r: r["steady_state"]["tps"],
    }.items():
        v = col(f)
        out[key] = {"median_across_runs": st.median(v) if v else None,
                    "min": min(v) if v else None, "max": max(v) if v else None, "per_run": v}
    out["runs"] = len(runs)
    out["submitted"] = sum(r["submitted"] for r in runs)
    out["committed"] = sum(r["committed"] for r in runs)
    out["errors"] = sum(r["error_total"] for r in runs)
    out["invariant_holds_all"] = all(r["invariant_holds"] for r in runs)
    out["files"] = [r["file"] for r in runs]
    return out


def main():
    root = Path(sys.argv[1])
    res = {}
    for arm, (label, cond, W) in ARMS.items():
        d = root / arm.replace("_K", "")
        a = d / "analysis.json"
        if not a.exists():
            continue
        runs = [r for r in json.loads(a.read_text())["per_run"] if r["condition"] == cond]
        if not runs:
            continue
        res[arm] = {"label": label, "condition": cond, "W": W, **summarize(runs)}

    def m(arm, k):
        return res[arm][k]["median_across_runs"] if arm in res else None

    def ratio(a, b, k):
        x, y = m(a, k), m(b, k)
        return x / y if x and y else None

    derived = {
        "invariance_W1_p50_ratio_v11_over_v10": ratio("v11_unified_W1", "v10_unified_W1", "p50_ms"),
        "invariance_W100_tps_ratio_v11_over_v10": ratio("v11_unified_W100", "v10_unified_W100", "steady_tps"),
        "ic_over_unified_W1_p50": ratio("v11_icprov_W1", "v11_unified_W1", "p50_ms"),
        "ic_minus_unified_W1_p50_ms": (m("v11_icprov_W1", "p50_ms") - m("v11_unified_W1", "p50_ms")) if "v11_icprov_W1" in res else None,
        "ic_minus_unified_W1_endorse_ms": (m("v11_icprov_W1", "endorse_median_ms") - m("v11_unified_W1", "endorse_median_ms")) if "v11_icprov_W1" in res else None,
        "ic_minus_unified_W1_order_commit_ms": (m("v11_icprov_W1", "order_commit_median_ms") - m("v11_unified_W1", "order_commit_median_ms")) if "v11_icprov_W1" in res else None,
        "ic_over_unified_W20_tps": ratio("v11_icprov_W20", "v11_unified_W20", "steady_tps"),
        "ic_over_unified_W100_tps": ratio("v11_icprov_W100", "v11_unified_W100", "steady_tps"),
        "enforced_minus_unenforced_W1_p50_ms": (m("v11_unified_W1_K", "p50_ms") - m("v11_unified_W1", "p50_ms")) if "v11_unified_W1_K" in res else None,
        "enforced_minus_unenforced_W1_endorse_ms": (m("v11_unified_W1_K", "endorse_median_ms") - m("v11_unified_W1", "endorse_median_ms")) if "v11_unified_W1_K" in res else None,
    }
    out = {"source_root": str(root), "arms": res, "derived": derived}
    (root / "bench_tables.json").write_text(json.dumps(out, indent=1))

    L = ["| Arm | W | Cond | Runs | Committed | Mean | P50 (range) | P95 | Endorse P50 | Ord+commit P50 | Steady TPS (range) |",
         "|---|---|---|---|---|---|---|---|---|---|---|"]
    f = lambda x, d=1: "n/a" if x is None else f"{x:.{d}f}"
    for arm, r in res.items():
        L.append(f"| {r['label']} | {r['W']} | {r['condition']} | {r['runs']} | {r['committed']}/{r['submitted']} | "
                 f"{f(r['mean_ms']['median_across_runs'])} | {f(r['p50_ms']['median_across_runs'])} "
                 f"({f(r['p50_ms']['min'])}–{f(r['p50_ms']['max'])}) | {f(r['p95_ms']['median_across_runs'])} | "
                 f"{f(r['endorse_median_ms']['median_across_runs'])} | {f(r['order_commit_median_ms']['median_across_runs'])} | "
                 f"{f(r['steady_tps']['median_across_runs'], 2)} ({f(r['steady_tps']['min'], 2)}–{f(r['steady_tps']['max'], 2)}) |")
    L.append("")
    for k, v in derived.items():
        L.append(f"- {k}: {f(v, 4)}")
    (root / "bench_tables.md").write_text("\n".join(L) + "\n")
    print("\n".join(L))


if __name__ == "__main__":
    main()

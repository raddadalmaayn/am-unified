#!/usr/bin/env python3
"""
summarize.py — merge the per-process records of one load step into a single
summary. A step directory holds one subdirectory per client process (p0, p1,
...), each with txs.jsonl, summary.json and health.json written by load.js.
Times in each txs.jsonl are relative to that process's own start, so each
process is summarized over its own window and the windows are aligned by the
processes' start timestamps (summary.json "started").

Usage: summarize.py STEP_DIR   -> writes STEP_DIR/step_summary.json
"""
import json, sys, glob, os
from datetime import datetime


def pct(xs, p):
    if not xs:
        return None
    xs = sorted(xs)
    i = min(len(xs) - 1, max(0, -(-p * len(xs) // 100) - 1))
    return xs[int(i)]


def stats(xs):
    return {"n": len(xs), "p50": pct(xs, 50), "p95": pct(xs, 95), "p99": pct(xs, 99),
            "max": max(xs) if xs else None, "mean": sum(xs) / len(xs) if xs else None}


def main(step):
    procs = sorted(d for d in glob.glob(os.path.join(step, "p*")) if os.path.isfile(os.path.join(d, "summary.json")))
    if not procs:
        raise SystemExit(f"no process summaries under {step}")
    lat, svc, end, oc, fails = [], [], [], [], {}
    ok_in = arr_in = 0
    win = None
    cpu_max, cpu_mean, lag_max, per = [], [], [], []
    for d in procs:
        s = json.load(open(os.path.join(d, "summary.json")))
        per.append({k: s[k] for k in ("label", "rate_offered", "throughput_tps", "committed_in_window", "arrivals_in_window")})
        w0, w1 = s["warmup_s"] * 1000, s["warmup_s"] * 1000 + s["window_s"] * 1000
        win = s["window_s"] if win is None else min(win, s["window_s"])
        for line in open(os.path.join(d, "txs.jsonl")):
            r = json.loads(line)
            if not r["ok"]:
                fails[r["cls"]] = fails.get(r["cls"], 0) + 1
            if r["ok"] and w0 <= r["t_done"] < w1:
                ok_in += 1
            if w0 <= r["t_arrival"] < w1:
                arr_in += 1
                if r["ok"]:
                    lat.append(r["t_done"] - r["t_arrival"])
                    svc.append(r["t_done"] - r["t_start"])
                    if r.get("t_endorsed") is not None:
                        end.append(r["t_endorsed"] - r["t_start"])
                        oc.append(r["t_done"] - r["t_endorsed"])
        cpu_max.append(s["client_cpu_pct"]["max"]); cpu_mean.append(s["client_cpu_pct"]["mean"])
        lag_max.append(s["event_loop_lag_ms_max"])
    out = {
        "step": os.path.basename(os.path.normpath(step)), "processes": len(procs),
        "rate_offered": sum(p["rate_offered"] or 0 for p in per) or None,
        "window_s": win, "arrivals_in_window": arr_in, "arrival_rate": arr_in / win if win and win > 0 else None,
        "committed_in_window": ok_in, "throughput_tps": ok_in / win if win and win > 0 else None,
        "failures_by_class": fails,
        "latency_ms_arrival_to_commit": stats(lat), "latency_ms_start_to_commit": stats(svc),
        "endorse_ms": stats(end), "order_commit_ms": stats(oc),
        "client_cpu_pct_max_per_process": max((c for c in cpu_max if c is not None), default=None),
        "client_cpu_pct_mean_per_process": [c for c in cpu_mean],
        "event_loop_lag_ms_max": max((l for l in lag_max if l is not None), default=None),
        "per_process": per,
    }
    json.dump(out, open(os.path.join(step, "step_summary.json"), "w"), indent=2)
    print(json.dumps({k: out[k] for k in ("step", "rate_offered", "throughput_tps", "failures_by_class")}
                     | {"p50": out["latency_ms_arrival_to_commit"]["p50"], "p95": out["latency_ms_arrival_to_commit"]["p95"],
                        "cpu_max": out["client_cpu_pct_max_per_process"]}))


if __name__ == "__main__":
    main(sys.argv[1])

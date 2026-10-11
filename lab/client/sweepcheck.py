#!/usr/bin/env python3
"""
sweepcheck.py — decisions the unattended queue takes from step summaries.

  sweepcheck.py saturated STEP_DIR     exit 0 if the step is saturated
  sweepcheck.py capacity SWEEP_DIR...  print the median over sweeps of the highest
                                       offered rate that was sustained

A step is sustained when committed throughput is at least 90% of the offered
rate, failures are at most 1% of arrivals in the window, and the 95th
percentile of arrival-to-commit latency is at most 5 s. It is saturated when
throughput is below 90% of the offered rate, failures exceed 5%, or the 95th
percentile exceeds 10 s. These thresholds are fixed here, before the runs.
"""
import json, sys, glob, os, statistics


def load(d):
    return json.load(open(os.path.join(d, "step_summary.json")))


def fail_frac(s):
    n = max(1, s["arrivals_in_window"])
    return sum(s["failures_by_class"].values()) / n


def sustained(s):
    p95 = s["latency_ms_arrival_to_commit"]["p95"]
    return (s["throughput_tps"] >= 0.9 * s["rate_offered"] and fail_frac(s) <= 0.01
            and p95 is not None and p95 <= 5000)


def saturated(s):
    p95 = s["latency_ms_arrival_to_commit"]["p95"]
    return (s["throughput_tps"] < 0.9 * s["rate_offered"] or fail_frac(s) > 0.05
            or p95 is None or p95 > 10000)


if __name__ == "__main__":
    cmd = sys.argv[1]
    if cmd == "saturated":
        sys.exit(0 if saturated(load(sys.argv[2])) else 1)
    if cmd == "capacity":
        caps = []
        for sweep in sys.argv[2:]:
            ok = [load(d)["rate_offered"] for d in sorted(glob.glob(os.path.join(sweep, "r*")))
                  if os.path.isfile(os.path.join(d, "step_summary.json")) and sustained(load(d))]
            if ok:
                caps.append(max(ok))
        print(statistics.median(caps) if caps else 0)

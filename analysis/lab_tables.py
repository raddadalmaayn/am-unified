#!/usr/bin/env python3
"""
lab_tables.py — every number and figure the manuscript reports from the
four-desktop lab runs of 12-13 October 2026, computed from the run outputs in
results/lab-20261012 (written by lab/d1/queue.sh, lab/e2_netem_sweep.sh and
lab/e2b_netem.sh, and collected by lab/collect.sh).

Writes results/lab-20261012/lab_tables.json, figures/fig_lab_openloop.pdf,
figures/fig_lab_soak.pdf and a provenance file per figure.

Sustained and saturated steps use the criteria fixed in lab/client/sweepcheck.py
before the runs (sustained: committed >= 90% of offered, failures <= 1%,
p95 <= 5 s).
"""
import glob
import json
import os
import re
import statistics as st
import sys
from datetime import datetime

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

R = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..", "results", "lab-20261012")
R = os.path.abspath(R)
FIG = os.path.join(R, "figures"); os.makedirs(FIG, exist_ok=True)
C = ["#2a78d6", "#eb6834", "#1baf7a", "#eda100"]
INK, INK2, GRID = "#0b0b0b", "#52514e", "#e4e3df"
plt.rcParams.update({"font.size": 8, "axes.spines.top": False, "axes.spines.right": False,
                     "axes.edgecolor": INK2, "xtick.color": INK2, "ytick.color": INK2,
                     "axes.grid": True, "grid.color": GRID, "grid.linewidth": 0.6,
                     "pdf.fonttype": 42, "font.family": "DejaVu Sans"})


def j(p):
    return json.load(open(p))


def step(d):
    """Normalized view of a closed-loop summary.json or an open-loop step_summary.json."""
    f = os.path.join(d, "step_summary.json")
    s = j(f) if os.path.exists(f) else j(os.path.join(d, "summary.json"))
    lat = s["latency_ms_arrival_to_commit"]
    arr = s.get("arrivals_in_window") or s.get("arrivals_total")
    nf = sum(s["failures_by_class"].values())
    cpu = s.get("client_cpu_pct_max_per_process")
    if cpu is None and isinstance(s.get("client_cpu_pct"), dict):
        cpu = s["client_cpu_pct"]["max"]
    return {"offered": s.get("rate_offered"), "tps": s["throughput_tps"], "p50": lat["p50"], "p95": lat["p95"],
            "p99": lat.get("p99"), "arrivals": arr, "failures": nf, "fail_classes": s["failures_by_class"],
            "endorse_p50": s["endorse_ms"]["p50"], "order_commit_p50": s["order_commit_ms"]["p50"],
            "client_cpu_max": cpu, "committed": s.get("committed_in_window", s.get("committed_total"))}


def sustained(x):
    return (x["offered"] and x["tps"] >= 0.9 * x["offered"] and x["failures"] <= 0.01 * max(1, x["arrivals"])
            and x["p95"] is not None and x["p95"] <= 5000)


def sweep(dirpat):
    rows = [dict(step(d), dir=os.path.relpath(d, R)) for d in sorted(glob.glob(dirpat))
            if glob.glob(os.path.join(d, "*summary.json"))]
    ok = [r["offered"] for r in rows if sustained(r)]
    return {"steps": rows, "max_sustained": max(ok) if ok else None, "max_tps": max(r["tps"] for r in rows)}


T = {}

# E0 same-day control: v1.0 (April namespace) and v1.1, closed loop
T["E0"] = {rep: {k: step(os.path.join(R, "E0_control", rep, k)) for k in ("v10_w1", "v11_w1", "v10_w20", "v11_w20")}
           for rep in ("rep1", "rep2")}

# E1 open-loop sweeps on amchannel
E1 = {os.path.basename(p): sweep(os.path.join(p, "r*")) for p in sorted(glob.glob(os.path.join(R, "E1_openloop", "rep*")))}
rates = sorted({s["offered"] for v in E1.values() for s in v["steps"]})
med = {}
for r in rates:
    xs = [s for v in E1.values() for s in v["steps"] if s["offered"] == r]
    med[r] = {"n": len(xs), "tps": st.median(x["tps"] for x in xs), "p50": st.median(x["p50"] for x in xs),
              "p95": st.median(x["p95"] for x in xs), "fail": sum(x["failures"] for x in xs)}
T["E1"] = {"sweeps": E1, "median_by_rate": med,
           "capacity_median": st.median(v["max_sustained"] for v in E1.values()),
           "plateau_range": [min(v["max_tps"] for v in E1.values()), max(v["max_tps"] for v in E1.values())],
           "client_cpu_max": max(s["client_cpu_max"] for v in E1.values() for s in v["steps"])}

# E2 emulated wide-area latency


def rtt(d):
    vals = []
    for f in glob.glob(os.path.join(d, "netem_state*.txt")):
        for m in re.finditer(r"rtt min/avg/max/mdev = [\d.]+/([\d.]+)/", open(f).read()):
            vals.append(float(m.group(1)))
    return st.mean(vals) if vals else None


E2 = {}
for d in sorted(glob.glob(os.path.join(R, "E2_netem", "d*"))):
    delay = int(os.path.basename(d)[1:])
    row = {"added_one_way_ms": delay, "measured_rtt_ms": rtt(d)}
    for k in ("closed_w1", "closed_w20", "open6"):
        if glob.glob(os.path.join(d, k, "*summary.json")):
            row[k] = step(os.path.join(d, k))
    E2[delay] = row
T["E2"] = E2

# E4 organization scaling
E4 = {}
for ch, n in (("amchannel", 4), ("scale8", 8), ("scale12", 12)):
    E4[ch] = {"orgs": n, "endorsements_required": n // 2 + 1, "peers_per_desktop": n // 4,
              "closed_w1": step(os.path.join(R, "E4_scale", ch, "closed_w1")),
              "closed_w20": step(os.path.join(R, "E4_scale", ch, "closed_w20")),
              "open": sweep(os.path.join(R, "E4_scale", ch, "open", "r*"))}
T["E4"] = E4

# E3 soak
segs = [dict(step(d), seg=os.path.basename(d)) for d in sorted(glob.glob(os.path.join(R, "E3_soak", "seg*")))]
arr = sum(s["arrivals"] for s in segs); com = sum(s["committed"] for s in segs)
fails = {}
for s in segs:
    for k, v in s["fail_classes"].items():
        fails[k] = fails.get(k, 0) + v
# Org2 lag behind the highest peer, from the ledger sampler (one sample per minute)
rows = {}
for line in open(os.path.join(R, "ledger", "amchannel.tsv")):
    t, ch, org, info = line.rstrip("\n").split("\t", 3)
    m = re.search(r'"height":(\d+)', info)
    if m:
        rows.setdefault(t[:16], {})[org] = int(m.group(1))
lag = [(datetime.fromisoformat(t), max(v.values()) - v["org2"]) for t, v in sorted(rows.items()) if len(v) == 4]
t0 = lag[0][0]
lag_h = [((t - t0).total_seconds() / 3600, l) for t, l in lag]
n = len(lag_h); mx = sum(x for x, _ in lag_h) / n; my = sum(y for _, y in lag_h) / n
slope = sum((x - mx) * (y - my) for x, y in lag_h) / sum((x - mx) ** 2 for x, _ in lag_h)
heights = [l.split()[0] + " " + re.search(r'"height":(\d+)', l).group(1) for l in open(os.path.join(R, "heights_after_catchup.txt")) if l.startswith("org")]
blk = {}
for line in open(os.path.join(R, "ledger", "amchannel.tsv")):
    t, ch, org, info = line.rstrip("\n").split("\t", 3)
    m = re.search(r'"height":(\d+)', info)
    if m and org == "org1":
        blk[t] = int(m.group(1))
bt = sorted(blk.items())
blocks_per_h = (bt[-1][1] - bt[0][1]) / ((datetime.fromisoformat(bt[-1][0][:19]) - datetime.fromisoformat(bt[0][0][:19])).total_seconds() / 3600)


def cpu_mean(host, name, t_from, t_to):
    xs = []
    for line in open(os.path.join(R, "samples", host, "docker.tsv")):
        p = line.rstrip("\n").split("\t")
        if len(p) > 2 and p[1] == name and t_from <= p[0] <= t_to:
            xs.append(float(p[2].rstrip("%")))
    return round(st.mean(xs), 1) if xs else None


w0, w1 = lag[0][0].strftime("%Y-%m-%dT%H:%M"), lag[-1][0].strftime("%Y-%m-%dT%H:%M")
soak_cpu = {f"D{i}_peer0.org{i}": cpu_mean(f"D{i}", f"peer0.org{i}.example.com", w0, w1) for i in (1, 2, 3, 4)}
soak_cpu.update({"D2_orderer2": cpu_mean("D2", "orderer2.example.com", w0, w1),
                 "D3_orderer3": cpu_mean("D3", "orderer3.example.com", w0, w1),
                 "D4_orderer": cpu_mean("D4", "orderer.example.com", w0, w1)})


def mem_series(host, name, t_from, t_to):
    xs = []
    for line in open(os.path.join(R, "samples", host, "docker.tsv")):
        p = line.rstrip("\n").split("\t")
        if len(p) > 3 and p[1] == name and t_from <= p[0] <= t_to:
            m = re.match(r"([\d.]+)(GiB|MiB)", p[3])
            xs.append(float(m.group(1)) * (1024 if m.group(2) == "GiB" else 1))
    return xs


soak_mem = {}
for host, name in (("D4", "orderer.example.com"), ("D2", "orderer2.example.com"), ("D3", "orderer3.example.com")):
    xs = mem_series(host, name, w0, w1)   # one sample per minute
    soak_mem[name] = {"start_mib": round(xs[0]), "after_1h_mib": round(xs[60]), "end_mib": round(xs[-1]), "max_mib": round(max(xs))}
vs, ve = j(os.path.join(R, "verify_soak.json"))["verdict"], j(os.path.join(R, "verify_E1.json"))["verdict"]
T["E3"] = {"segments": segs, "hours": len(segs), "rate": segs[0]["offered"], "arrivals": arr, "committed": com,
           "committed_pct": 100 * com / arr, "failures": fails,
           "p50_range": [min(s["p50"] for s in segs), max(s["p50"] for s in segs)],
           "p95_range": [min(s["p95"] for s in segs), max(s["p95"] for s in segs)],
           "tps_range": [min(s["tps"] for s in segs), max(s["tps"] for s in segs)],
           "org2_lag_max": max(l for _, l in lag), "org2_lag_end": lag[-1][1],
           "org2_lag_slope_blocks_per_h": slope, "channel_blocks_per_h": blocks_per_h,
           "heights_after_catchup": heights, "container_cpu_mean_pct": soak_cpu, "orderer_memory": soak_mem,
           "verify_soak": vs, "verify_E1": ve}
json.dump(T, open(os.path.join(R, "lab_tables.json"), "w"), indent=1, default=str)

# ── figures ─────────────────────────────────────────────────────────────────
fig, ax = plt.subplots(1, 2, figsize=(7.0, 2.7), constrained_layout=True)
prov = ["# source: results/lab-20261012/E1_openloop/rep*/r*/step_summary.json",
        "# sweep\toffered_tps\tcommitted_tps\tp50_ms\tp95_ms\tfailures"]
for i, (rep, v) in enumerate(E1.items()):
    xs = [s["offered"] for s in v["steps"]]
    ax[0].plot(xs, [s["tps"] for s in v["steps"]], marker="o", markersize=3.5, lw=1.6, color=C[i], label=f"sweep {rep[-1]}")
    prov += [f"{rep}\t{s['offered']}\t{s['tps']:.3f}\t{s['p50']:.0f}\t{s['p95']:.0f}\t{s['failures']}" for s in v["steps"]]
lim = max(rates) + 1
ax[0].plot([0, lim], [0, lim], ls="--", lw=0.9, color=INK2, label="committed = offered")
ax[0].set_xlabel("Offered load (tx/s, Poisson arrivals)"); ax[0].set_ylabel("Committed throughput (tx/s)")
ax[0].set_xlim(0, lim); ax[0].set_ylim(0, lim); ax[0].legend(frameon=False, fontsize=7, loc="upper left")
ax[0].set_title("(a) Throughput", fontsize=8, loc="left")
ax[1].plot(rates, [med[r]["p50"] / 1000 for r in rates], marker="o", markersize=3.5, lw=1.6, color=C[0], label="median")
ax[1].plot(rates, [med[r]["p95"] / 1000 for r in rates], marker="s", markersize=3.5, lw=1.6, color=C[1], label="95th percentile")
ax[1].set_yscale("log"); ax[1].set_xlabel("Offered load (tx/s)"); ax[1].set_ylabel("Arrival-to-commit latency (s)")
ax[1].legend(frameon=False, fontsize=7, loc="upper left"); ax[1].set_title("(b) Latency, median of three sweeps", fontsize=8, loc="left")
fig.savefig(os.path.join(FIG, "fig_lab_openloop.pdf"))
open(os.path.join(FIG, "fig_lab_openloop_provenance.txt"), "w").write("\n".join(prov) + "\n")

fig, ax = plt.subplots(1, 2, figsize=(7.0, 2.7), constrained_layout=True)
hrs = list(range(1, len(segs) + 1))
ax[0].plot(hrs, [s["p50"] / 1000 for s in segs], marker="o", markersize=3.5, lw=1.6, color=C[0], label="median latency")
ax[0].plot(hrs, [s["p95"] / 1000 for s in segs], marker="s", markersize=3.5, lw=1.6, color=C[1], label="95th percentile")
ax[0].set_ylim(0, None); ax[0].set_xlabel("Soak hour"); ax[0].set_ylabel("Arrival-to-commit latency (s)")
ax[0].set_xticks(hrs); ax[0].legend(frameon=False, fontsize=7, loc="upper left")
ax[0].set_title(f"(a) Latency per hour at {segs[0]['offered']:g} tx/s", fontsize=8, loc="left")
ax[1].plot([x for x, _ in lag_h], [y / 1000 for _, y in lag_h], lw=1.6, color=C[2])
ax[1].set_xlabel("Hours since soak start"); ax[1].set_ylabel("Org2 peer behind (thousand blocks)")
ax[1].set_ylim(0, None); ax[1].set_title("(b) Lag of the slowest peer (D2)", fontsize=8, loc="left")
fig.savefig(os.path.join(FIG, "fig_lab_soak.pdf"))
prov = ["# source: results/lab-20261012/E3_soak/seg*/step_summary.json and ledger/amchannel.tsv",
        "# segment\ttps\tp50_ms\tp95_ms\tp99_ms\tfailures"]
prov += [f"{s['seg']}\t{s['tps']:.3f}\t{s['p50']:.0f}\t{s['p95']:.0f}\t{s['p99']:.0f}\t{s['failures']}" for s in segs]
prov += ["# hours_since_start\torg2_blocks_behind"] + [f"{x:.3f}\t{y}" for x, y in lag_h]
open(os.path.join(FIG, "fig_lab_soak_provenance.txt"), "w").write("\n".join(prov) + "\n")

print(json.dumps({"E1_capacity": T["E1"]["capacity_median"], "E1_plateau": T["E1"]["plateau_range"],
                  "E1_client_cpu_max": T["E1"]["client_cpu_max"],
                  "E3": {k: T["E3"][k] for k in ("hours", "rate", "arrivals", "committed", "committed_pct", "failures",
                                                 "p50_range", "p95_range", "org2_lag_max", "org2_lag_slope_blocks_per_h",
                                                 "channel_blocks_per_h", "container_cpu_mean_pct")},
                  "E4": {ch: [v["closed_w1"]["p50"], v["closed_w1"]["p95"], v["closed_w20"]["tps"], v["open"]["max_sustained"], v["open"]["max_tps"]] for ch, v in E4.items()},
                  "E2": {d: [round(v["measured_rtt_ms"] or 0, 1), v.get("closed_w1", {}).get("p50"), v.get("open6", {}).get("p50")] for d, v in E2.items()}},
                 indent=1, default=str))

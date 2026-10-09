#!/usr/bin/env python3
"""
plot_lifecycle.py — figure for the lifecycle scenario (rev_lifecycle_scenario.js),
drawn only from lifecycle_scenario.json. One series: the manufacturer's quality
score (posterior mean) with its 95% credible interval, against the gate's
minScore; phase boundaries and the refused authorization are marked.
Writes fig_lifecycle.pdf and fig_lifecycle_provenance.txt.
"""
import json
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

BLUE, INK, INK2, GRID, BAND = "#2a78d6", "#0b0b0b", "#52514e", "#e4e3df", "#cfe0f5"
plt.rcParams.update({"font.size": 8, "axes.spines.top": False, "axes.spines.right": False,
                     "axes.edgecolor": INK2, "xtick.color": INK2, "ytick.color": INK2,
                     "axes.grid": True, "grid.color": GRID, "grid.linewidth": 0.6,
                     "pdf.fonttype": 42, "font.family": "DejaVu Sans"})

PHASE_NAMES = {"A_good": "A good", "B_degraded": "B degraded", "C_refused": "C refused",
               "D_inactive": "D inactive", "E_resumed": "E resumed", "F_dispute": "F disputes", "G_after_disputes": "G"}


def main():
    src = Path(sys.argv[1])
    out = Path(sys.argv[2]) if len(sys.argv) > 2 else src.parent
    R = json.loads(src.read_text())
    snaps = [s for s in R["snapshots"] if s["phase"] != "setup"]
    t = [s["t_s"] for s in snaps]
    m = [s["mfr"]["score"] for s in snaps]
    lo = [s["mfr"]["ci"][0] for s in snaps]
    hi = [s["mfr"]["ci"][1] for s in snaps]
    thr = R["gate"]["minScore"]

    period = R["decay_period_s"]
    inel = set(R["outcomes_recorded_while_mfr_ineligible"])
    refused = [x for x in R["transactions"] if x["fn"] == "AuthorizeActivity" and not x["ok"]]
    # Three panels sharing the score axis: the active phases are plotted per step,
    # the inactivity in compressed days, because on one time axis they would be slivers.
    early = [s for s in snaps if s["phase"] in ("A_good", "B_degraded", "C_refused")]
    idle = [s for s in snaps if s["phase"] in ("C_refused", "D_inactive")]
    late = [s for s in snaps if s["phase"] in ("E_resumed", "F_dispute")]

    def tick(s):
        if s["label"].startswith("dispute "):
            return s["label"].split()[1]
        if s["label"] == "after refusal":
            return "P" + refused[0]["args"][0].split("-P")[-1] if refused else "refusal"
        return "P" + s["label"].split("-P")[-1].split()[0]

    fig, axes = plt.subplots(1, 3, figsize=(7.0, 3.0), sharey=True, constrained_layout=True,
                             gridspec_kw={"width_ratios": [2.2, 1.6, 1.3]})

    def draw(ax, xs, ss, label=False, markers=True):
        ax.fill_between(xs, [s["mfr"]["ci"][0] for s in ss], [s["mfr"]["ci"][1] for s in ss], color=BAND,
                        linewidth=0, label="95% credible interval" if label else None)
        ax.plot(xs, [s["mfr"]["score"] for s in ss], color=BLUE, linewidth=1.6, marker="o" if markers else None, markersize=3,
                label="Posterior mean" if label else None)
        ax.axhline(thr, color=INK2, linewidth=0.9, linestyle="--")
        for x, s in zip(xs, ss):
            pid = s["label"].split()[0]
            if pid in inel:
                ax.plot([x], [s["mfr"]["score"]], marker="o", markersize=7, mfc="none", mec=INK, mew=1.0,
                        linestyle="none")

    x1 = list(range(len(early)))
    draw(axes[0], x1, early, label=True)
    axes[0].set_xticks(x1, [tick(s) for s in early], rotation=90, fontsize=6.5)
    axes[0].set_title("A pass, B fail, refusal", fontsize=7.5, color=INK)
    if refused:
        axes[0].plot([x1[-1]], [thr], marker="x", color=INK, markersize=7, mew=1.5, linestyle="none")
        axes[0].annotate("authorization\nrefused", (x1[-1], thr), xytext=(-4, 10), textcoords="offset points",
                         fontsize=6.5, color=INK, ha="right")
    t0 = idle[0]["t_s"]
    x2 = [(s["t_s"] - t0) / period for s in idle]
    draw(axes[1], x2, idle, markers=False)
    axes[1].set_xlabel("compressed days since refusal", fontsize=7)
    axes[1].set_title("D inactivity", fontsize=7.5, color=INK)
    axes[1].text(x2[-1], thr + 0.012, f"gate {thr}", ha="right", va="bottom", color=INK2, fontsize=6.5)
    x3 = list(range(len(late)))
    draw(axes[2], x3, late)
    axes[2].set_xticks(x3, [tick(s) for s in late], rotation=90, fontsize=6.5)
    axes[2].set_title("E resumed, F disputes", fontsize=7.5, color=INK)
    axes[0].set_ylim(0.1, 1.0)
    axes[0].set_ylabel("Manufacturer quality score")
    axes[0].plot([], [], marker="o", markersize=7, mfc="none", mec=INK, linestyle="none",
                 label="inspection recorded while below gate")
    fig.legend(frameon=False, loc="outside lower center", ncol=3, fontsize=7)
    fig.savefig(out / "fig_lifecycle.pdf")
    prov = [f"# source: {src}", "# t_s\tphase\tlabel\tscore\tci_low\tci_high\tevents\teligible"]
    prov += [f"{s['t_s']:.3f}\t{s['phase']}\t{s['label']}\t{s['mfr']['score']:.6f}\t{s['mfr']['ci'][0]:.6f}\t"
             f"{s['mfr']['ci'][1]:.6f}\t{s['mfr']['events']}\t{s['mfr_eligible']}" for s in snaps]
    prov += [f"# refused authorization at t_s={x['t_s']:.3f}: {x['args'][0]}" for x in refused]
    (out / "fig_lifecycle_provenance.txt").write_text("\n".join(prov) + "\n")
    print("wrote", out / "fig_lifecycle.pdf")


if __name__ == "__main__":
    main()

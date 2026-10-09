#!/usr/bin/env python3
"""
plot_sim.py — figures for the reputation-model simulation, drawn only from
simulation_results.json (reputation_sim.py). Writes fig_sim_model.pdf,
fig_sim_decay.pdf and a provenance file listing every plotted value.

Palette: reference categorical slots 1-4 (validated: CVD ΔE >= 9.1, normal-vision
ΔE >= 22.9 on the light surface); slots 3-4 sit below 3:1 contrast, so every
series also carries a distinct marker and line style and a legend entry.
"""
import json
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

C = ["#2a78d6", "#eb6834", "#1baf7a", "#eda100"]
INK, INK2, GRID = "#0b0b0b", "#52514e", "#e4e3df"
MK = ["o", "s", "^", "D"]
LS = ["-", "--", "-.", ":"]

plt.rcParams.update({
    "font.size": 8, "axes.titlesize": 8, "axes.labelsize": 8, "legend.fontsize": 7,
    "xtick.labelsize": 7, "ytick.labelsize": 7, "axes.edgecolor": INK2, "axes.labelcolor": INK,
    "xtick.color": INK2, "ytick.color": INK2, "axes.spines.top": False, "axes.spines.right": False,
    "axes.grid": True, "grid.color": GRID, "grid.linewidth": 0.6, "lines.linewidth": 1.4,
    "lines.markersize": 4, "pdf.fonttype": 42, "font.family": "DejaVu Sans",
})


def series(ax, x, ys, labels, prov, panel, xlabel, ylabel, logx=False):
    for i, (y, lab) in enumerate(zip(ys, labels)):
        ax.plot(x, y, color=C[i], marker=MK[i], linestyle=LS[i], label=lab)
        prov.append(f"{panel}\t{lab}\t" + "\t".join(f"{a}:{b:.6g}" for a, b in zip(x, y)))
    if logx:
        ax.set_xscale("log")
        ax.set_xticks(x)
        ax.set_xticklabels([str(v) for v in x])
        ax.minorticks_off()
    ax.set_xlabel(xlabel)
    ax.set_ylabel(ylabel)


def main():
    src = Path(sys.argv[1])
    outdir = Path(sys.argv[2]) if len(sys.argv) > 2 else src.parent
    R = json.loads(src.read_text())
    prov = [f"# source: {src}", f"# seed: {R['seed']}", "# panel\tseries\tx:y ..."]

    # ── Figure: model accuracy, interval coverage, gate error rates ─────────
    fig, axs = plt.subplots(2, 2, figsize=(7.0, 5.2), constrained_layout=True)
    e1, e2 = R["E1_accuracy"], R["E2_gate"]
    series(axs[0, 0], e1["n"], [e1["mae"]["beta"], e1["mae"]["simple_average"], e1["mae"]["ewma"]],
           ["Beta (this work)", "Simple average", "EWMA (a = 0.1)"], prov, "a",
           "Ratings observed", "Mean absolute error of score", logx=True)
    axs[0, 0].set_title("(a) Score accuracy, true p in {0.6,…,0.95}", loc="left")
    axs[0, 0].legend(frameon=False)
    series(axs[0, 1], e1["n"], [e1["coverage"]["beta_weighted"], e1["coverage"]["beta_unweighted"]],
           ["Weighted posterior (w = 0.767)", "Unweighted posterior (w = 1)"], prov, "b",
           "Ratings observed", "Coverage of 95% credible interval", logx=True)
    axs[0, 1].axhline(0.95, color=INK2, linewidth=0.8)
    axs[0, 1].text(1.05, 0.953, "nominal 0.95", ha="left", va="bottom", color=INK2, fontsize=7)
    axs[0, 1].set_title("(b) Interval coverage", loc="left")
    axs[0, 1].legend(frameon=False, loc="lower right")
    gates = ["beta_mean>=0.85", "beta_mean>=0.80 & CI<=0.30", "simple_average>=0.85", "ewma>=0.85"]
    glab = ["Beta mean ≥ 0.85", "Beta mean ≥ 0.80, CrI ≤ 0.30", "Simple average ≥ 0.85", "EWMA ≥ 0.85"]
    series(axs[1, 0], e2["n"], [e2["far"][g] for g in gates], glab, prov, "c",
           "Ratings observed", "False acceptance (p < 0.85 admitted)", logx=True)
    axs[1, 0].set_title("(c) Gate false acceptance", loc="left")
    series(axs[1, 1], e2["n"], [e2["frr"][g] for g in gates], glab, prov, "d",
           "Ratings observed", "False rejection (p ≥ 0.85 refused)", logx=True)
    axs[1, 1].set_title("(d) Gate false rejection", loc="left")
    axs[1, 1].legend(frameon=False, loc="upper right", title="Gate (panels c, d)", title_fontsize=7)
    fig.savefig(outdir / "fig_sim_model.pdf")
    plt.close(fig)

    # ── Figure: decay sensitivity ───────────────────────────────────────────
    e3 = R["E3_decay"]
    fig, axs = plt.subplots(1, 2, figsize=(7.0, 2.6), constrained_layout=True)
    days = e3["inactivity"]["days"]
    lams = [str(l) for l in e3["lambdas"]]
    labs = [f"λ = {l}" if l != "1.0" else "no decay" for l in lams]
    for i, (l, lab) in enumerate(zip(lams, labs)):
        y = e3["inactivity"]["score"][l]
        axs[0].plot(days, y, color=C[i], linestyle=LS[i], label=lab)
        prov.append(f"e\t{lab}\t" + "\t".join(f"{d}:{y[d]:.6g}" for d in range(0, len(days), 15)))
    axs[0].axhline(0.80, color=INK2, linewidth=0.8)
    axs[0].text(days[-1], 0.805, "gate minScore 0.80", ha="right", va="bottom", color=INK2, fontsize=7)
    axs[0].set_xlabel("Days of inactivity after 50 successes")
    axs[0].set_ylabel("Posterior mean score")
    axs[0].set_title("(a) Reversion toward the prior", loc="left")
    axs[0].legend(frameon=False, loc="lower left")
    models = e3["drop"]["models"]
    order = ["eval_decay_0.98", "write_decay_0.99", "write_decay_0.98", "write_decay_0.95", "ewma", "simple_average"]
    names = ["Evaluation-time decay\n(chaincode, any λ)", "Write-time decay λ=0.99", "Write-time decay λ=0.98",
             "Write-time decay λ=0.95", "EWMA (a = 0.1)", "Simple average"]
    for i, (k, nm) in enumerate(zip(order, names)):
        mdl = models[k]
        med, lo, hi = mdl["delay_median"], mdl["delay_q25"], mdl["delay_q75"]
        y = len(order) - 1 - i
        axs[1].plot([lo, hi], [y, y], color=C[0], linewidth=2.0, solid_capstyle="round")
        axs[1].plot([med], [y], marker="o", color=C[0], markersize=5)
        fa = mdl["false_alarm_rate_days_100_199"]
        axs[1].text(hi + 3, y, f"{med:.0f} d; false alarms {100 * fa:.1f}%", va="center", color=INK, fontsize=7)
        prov.append(f"f\t{k}\tmedian:{med}\tq25:{lo}\tq75:{hi}\tdetected:{mdl['detected_fraction']}\tfalse_alarm:{mdl['false_alarm_rate_days_100_199']}")
    axs[1].set_yticks(range(len(order)))
    axs[1].set_yticklabels(names[::-1], fontsize=7)
    axs[1].set_xlabel("Days from drop (p 0.95 → 0.60) to gate refusal\n(median, interquartile range; one event per day)")
    axs[1].set_title("(b) Detection delay after a performance drop", loc="left")
    axs[1].grid(axis="y", visible=False)
    axs[1].set_xlim(0, 260)
    fig.savefig(outdir / "fig_sim_decay.pdf")
    plt.close(fig)

    (outdir / "fig_sim_provenance.txt").write_text("\n".join(prov) + "\n")
    print("wrote figures and provenance to", outdir)


if __name__ == "__main__":
    main()

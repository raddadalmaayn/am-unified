#!/usr/bin/env python3
"""
reputation_sim.py — offline simulation of the revised reputation model
(Electronics revision, reviewer comments R1.3, R1.4, R1.2).

The model mirrors chaincode/unified exactly:
  * prior Beta(2, 2); two-sided update  α ← α + w·v,  β ← β + w·(1−v)
  * rater weight w of a counterparty with no dispute history:
        w = s·(1 + sqrt(N/(N+10))) with s = 0.5, N = 4   →  w = 0.767261
  * evaluation-time decay toward the prior: α̂ = 2 + (α−2)·λ^(Δt/T),
    Δt = time since the accumulator was last written (stored values never decay)
  * gate on the posterior mean (minScore), the stored rating count (minEvents)
    and the width of the equal-tailed 95% Beta credible interval (maxCI)
Outcomes are binary, as the reference mapping policy produces.

Experiments
  E1  accuracy and interval coverage vs number of events, against a simple
      average and an exponentially weighted moving average (EWMA)
  E2  gate false acceptance / false rejection vs number of events
  E3  decay sensitivity, λ ∈ {0.95, 0.98, 0.99} (and 1.0 = no decay):
      (i) score reversion during inactivity, (ii) detection delay after a
      performance drop while active, compared with write-time decay (a
      counterfactual not implemented in the chaincode), EWMA and simple average
  E4  manipulation: false success reports and omitted failures by a colluding
      submitter, against the gate

Every number is written to results JSON with the seed; figures are drawn by
plot_sim.py from that JSON alone.
"""
import json
import math
import sys
from pathlib import Path

import numpy as np
from scipy.stats import beta as beta_dist

SEED = 20261009
A0 = B0 = 2.0
W = 0.5 * (1.0 + math.sqrt(4.0 / 14.0))  # 0.767261..., fresh-rater weight
EWMA_A = 0.1
P_STAR = 0.85  # acceptability boundary used in E2 and E4


def beta_mean(k, n, w=W):
    return (A0 + w * k) / (A0 + B0 + w * n)


def beta_ci(k, n, w=W, mass=0.95):
    a = A0 + w * k
    b = B0 + w * (n - k)
    t = (1 - mass) / 2
    return beta_dist.ppf(t, a, b), beta_dist.ppf(1 - t, a, b)


def ewma_path(x, a=EWMA_A, s0=0.5):
    """x: (..., N) outcomes in {0,1}; returns EWMA after each event."""
    s = np.full(x.shape[:-1], s0, dtype=float)
    out = np.empty(x.shape, dtype=float)
    for i in range(x.shape[-1]):
        s = (1 - a) * s + a * x[..., i]
        out[..., i] = s
    return out


# ---------------------------------------------------------------------------
def e0_update_rule():
    """Deterministic: constant outcome v=0.9 from a fresh counterparty rater,
    under the submitted one-sided rule and the revised two-sided rule."""
    ns = [1, 5, 10, 20, 50, 100]
    out = {"v": 0.9, "w": W, "n": ns, "one_sided_score": [], "two_sided_score": [],
           "discontinuity_at_0.5": {"v=0.49": {"alpha_inc": 0.0, "beta_inc": 0.51},
                                    "v=0.51": {"alpha_inc": 0.51, "beta_inc": 0.0},
                                    "unit": "multiples of w under the one-sided rule"}}
    for n in ns:
        a1, b1 = A0 + W * 0.9 * n, B0
        a2, b2 = A0 + W * 0.9 * n, B0 + W * 0.1 * n
        out["one_sided_score"].append(a1 / (a1 + b1))
        out["two_sided_score"].append(a2 / (a2 + b2))
    out["limit_one_sided"] = 1.0
    out["limit_two_sided"] = 0.9

    def weight(a, b):  # Equation (weight), w_min = 0.1, w_max = 5.0
        n = a + b
        return min(5.0, max(0.1, (a / n) * (1 + math.sqrt(n / (n + 10)))))
    out["rater_weight_table"] = {
        "fresh": weight(2, 2),
        "upheld": {k: weight(2 + k, 2) for k in (1, 5, 10, 100, 1000)},
        "overturned": {k: weight(2, 2 + k) for k in (1, 5, 10, 17, 33, 34)},
        "unclamped_supremum": 2.0,
        "first_overturned_count_where_floor_binds": next(
            k for k in range(1000) if (2 / (4 + k)) * (1 + math.sqrt((4 + k) / (14 + k))) < 0.1),
    }
    return out


def e1_accuracy(rng):
    ps = np.array([0.6, 0.7, 0.8, 0.9, 0.95])
    R, N = 4000, 200
    ns = [1, 2, 5, 10, 20, 50, 100, 200]
    x = (rng.random((len(ps), R, N)) < ps[:, None, None]).astype(float)
    k = np.cumsum(x, axis=2)
    n = np.arange(1, N + 1)[None, None, :]
    est = {
        "beta": beta_mean(k, n),
        "simple_average": k / n,
        "ewma": ewma_path(x),
    }
    out = {"ps": ps.tolist(), "replications": R, "n": ns, "mae": {}, "mae_by_p": {}, "coverage": {}}
    for name, e in est.items():
        err = np.abs(e - ps[:, None, None])
        out["mae"][name] = [float(err[:, :, m - 1].mean()) for m in ns]
        out["mae_by_p"][name] = {str(p): [float(err[i, :, m - 1].mean()) for m in ns] for i, p in enumerate(ps)}
    cov, width = [], []
    for m in ns:
        lo, hi = beta_ci(k[:, :, m - 1], m)
        inside = (lo <= ps[:, None]) & (ps[:, None] <= hi)
        cov.append(float(inside.mean()))
        width.append(float((hi - lo).mean()))
    out["coverage"]["beta_weighted"] = cov
    out["mean_width"] = {"beta_weighted": width}
    # unweighted conjugate posterior Beta(2+k, 2+n-k) for reference
    cov_u = []
    for m in ns:
        lo, hi = beta_ci(k[:, :, m - 1], m, w=1.0)
        cov_u.append(float(((lo <= ps[:, None]) & (ps[:, None] <= hi)).mean()))
    out["coverage"]["beta_unweighted"] = cov_u
    return out


# ---------------------------------------------------------------------------
GATES = {
    "beta_mean>=0.85": lambda k, n, s, e: beta_mean(k, n) >= 0.85,
    "beta_mean>=0.80": lambda k, n, s, e: beta_mean(k, n) >= 0.80,
    "beta_mean>=0.80 & CI<=0.30": lambda k, n, s, e: (beta_mean(k, n) >= 0.80)
    & ((lambda lo_hi: lo_hi[1] - lo_hi[0])(beta_ci(k, n)) <= 0.30),
    "simple_average>=0.85": lambda k, n, s, e: s >= 0.85,
    "ewma>=0.85": lambda k, n, s, e: e >= 0.85,
}


def e2_gate(rng):
    M, N = 20000, 100
    ns = [5, 10, 20, 50, 100]
    p = rng.uniform(0.5, 1.0, M)
    x = (rng.random((M, N)) < p[:, None]).astype(float)
    k = np.cumsum(x, axis=1)
    ew = ewma_path(x)
    bad, good = p < P_STAR, p >= P_STAR
    out = {"actors": M, "p_distribution": "U(0.5,1.0)", "p_star": P_STAR, "n": ns,
           "n_bad": int(bad.sum()), "n_good": int(good.sum()), "far": {}, "frr": {}}
    for g, f in GATES.items():
        far, frr = [], []
        for m in ns:
            km = k[:, m - 1]
            admit = f(km, m, km / m, ew[:, m - 1])
            far.append(float(admit[bad].mean()))
            frr.append(float((~admit[good]).mean()))
        out["far"][g], out["frr"][g] = far, frr
    return out


# ---------------------------------------------------------------------------
def e3_decay(rng):
    lams = [0.95, 0.98, 0.99, 1.0]
    # (i) reversion during inactivity after 50 successes in 50 events
    a = A0 + W * 50
    days = np.arange(0, 366)
    rev = {}
    lose = {}
    for lam in lams:
        ah = A0 + (a - A0) * lam ** days
        s = ah / (ah + B0)
        rev[str(lam)] = s.tolist()
        below = np.nonzero(s < 0.80)[0]
        lose[str(lam)] = int(below[0]) if below.size else None
    half = {str(l): (math.log(0.5) / math.log(l) if l < 1 else None) for l in lams}

    # (ii) detection delay after a drop, one event per day
    R, T, DROP = 2000, 400, 200
    p_before, p_after = 0.95, 0.60
    pt = np.where(np.arange(T) < DROP, p_before, p_after)
    x = (rng.random((R, T)) < pt[None, :]).astype(float)
    models = {}

    def gate_series(scores):
        refuse = scores < 0.80
        delay = np.full(R, np.nan)
        after = refuse[:, DROP:]
        hit = after.any(axis=1)
        delay[hit] = after[hit].argmax(axis=1)
        false_alarm = refuse[:, 100:DROP].any(axis=1).mean()
        return delay, float(false_alarm)

    for lam in lams:
        # evaluation-time decay (chaincode): stored counts accumulate; the score
        # used at the gate one day after the last write is decayed by λ^1.
        al = A0 + W * np.cumsum(x, axis=1)
        be = B0 + W * np.cumsum(1 - x, axis=1)
        ah = A0 + (al - A0) * lam
        bh = B0 + (be - B0) * lam
        models[f"eval_decay_{lam}"] = gate_series(ah / (ah + bh))
    for lam in [0.95, 0.98, 0.99]:
        # write-time decay (counterfactual): stored counts decay before each write
        al = np.full(R, A0)
        be = np.full(R, B0)
        sc = np.empty((R, T))
        for t in range(T):
            al = A0 + (al - A0) * lam + W * x[:, t]
            be = B0 + (be - B0) * lam + W * (1 - x[:, t])
            ah = A0 + (al - A0) * lam
            bh = B0 + (be - B0) * lam
            sc[:, t] = ah / (ah + bh)
        models[f"write_decay_{lam}"] = gate_series(sc)
    models["ewma"] = gate_series(ewma_path(x))
    models["simple_average"] = gate_series(np.cumsum(x, axis=1) / np.arange(1, T + 1)[None, :])

    det = {}
    for name, (delay, fa) in models.items():
        d = delay[~np.isnan(delay)]
        det[name] = {
            "detected_fraction": float((~np.isnan(delay)).mean()),
            "delay_median": float(np.median(d)) if d.size else None,
            "delay_q25": float(np.percentile(d, 25)) if d.size else None,
            "delay_q75": float(np.percentile(d, 75)) if d.size else None,
            "false_alarm_rate_days_100_199": fa,
        }
    return {
        "lambdas": lams, "half_life_days": half,
        "inactivity": {"start": "50 successes in 50 events", "days": days.tolist(), "score": rev,
                       "days_until_score_below_0.80": lose},
        "drop": {"replications": R, "days": T, "drop_day": DROP, "p_before": p_before,
                 "p_after": p_after, "gate": "score >= 0.80", "events_per_day": 1, "models": det},
    }


# ---------------------------------------------------------------------------
def e4_manipulation(rng):
    M, N = 20000, 60
    rates = [round(r, 2) for r in np.linspace(0, 1, 11)]
    p = rng.uniform(0.6, 0.8, M)  # all unacceptable (p < 0.85)
    x = (rng.random((M, N)) < p[:, None])
    gate = lambda k, n: (beta_mean(k, n) >= 0.80) & ((lambda lh: lh[1] - lh[0])(beta_ci(k, n)) <= 0.30) & (n >= 30)
    out = {"actors": M, "true_events": N, "p_distribution": "U(0.6,0.8)", "rates": rates,
           "gate": "beta_mean>=0.80 & CI<=0.30 & minEvents>=30",
           "false_reporting": {"beta_gate": [], "simple_average>=0.85": []},
           "omission": {"beta_gate": [], "simple_average>=0.85": [], "mean_events": []}}
    fails = ~x
    for r in rates:
        flip = fails & (rng.random((M, N)) < r)
        k = (x | flip).sum(axis=1)
        n = np.full(M, N)
        out["false_reporting"]["beta_gate"].append(float(gate(k, n).mean()))
        out["false_reporting"]["simple_average>=0.85"].append(float((k / n >= 0.85).mean()))
        omit = fails & (rng.random((M, N)) < r)
        n2 = N - omit.sum(axis=1)
        k2 = x.sum(axis=1)
        out["omission"]["beta_gate"].append(float(gate(k2, n2).mean()))
        out["omission"]["simple_average>=0.85"].append(float((k2 / np.maximum(n2, 1) >= 0.85).mean()))
        out["omission"]["mean_events"].append(float(n2.mean()))
    return out


def main():
    outdir = Path(sys.argv[1] if len(sys.argv) > 1 else "results/simulation")
    outdir.mkdir(parents=True, exist_ok=True)
    rng = np.random.default_rng(SEED)
    res = {
        "seed": SEED, "prior": [A0, B0], "rater_weight": W, "ewma_alpha": EWMA_A,
        "numpy": np.__version__, "python": sys.version.split()[0],
        "E0_update_rule": e0_update_rule(),
        "E1_accuracy": e1_accuracy(rng),
        "E2_gate": e2_gate(rng),
        "E3_decay": e3_decay(rng),
        "E4_manipulation": e4_manipulation(rng),
    }
    (outdir / "simulation_results.json").write_text(json.dumps(res, indent=1))
    print(f"wrote {outdir / 'simulation_results.json'}")


if __name__ == "__main__":
    main()

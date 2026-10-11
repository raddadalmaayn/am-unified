'use strict';
/**
 * load.js — open-loop and closed-loop load for the lab experiments.
 *
 * Every transaction is the bridge write of benchmark condition K: a fresh
 * asset per transaction, MATERIAL_CERTIFICATION submitted by an Org1 identity
 * holding the manufacturer role, rating a supplier from a registered pool in
 * the compliance dimension, under the enforced mapping policy. Pool actors are
 * used round-robin, so an actor recurs only every <poolSize> transactions.
 *
 * Open loop (--mode open): arrivals are a Poisson process at --rate per second
 * from a seeded generator, independent of completions. An arrival that finds
 * --max-inflight transactions outstanding is recorded as shed and not sent.
 * Closed loop (--mode closed): --workers loops each submit the next
 * transaction when the previous one completes, for --count transactions.
 *
 * Records one JSON line per arrival in <out>/txs.jsonl and a summary in
 * <out>/summary.json. Timestamps are milliseconds since the run start.
 * The measurement window excludes --warmup seconds at the start; throughput
 * is successful commits completing inside the window per second.
 *
 * Usage:
 *   node load.js --mode open --rate 40 --duration 150 --warmup 30 --cc unified11 \
 *        --pool lab-sup-:2000 --out DIR --label L [--max-inflight 3000] [--seed 1] [--channel ch]
 *        [--pool-offset k --pool-stride N]
 *   node load.js --mode closed --workers 1 --count 300 --cc unified11 --pool lab-sup-:2000 --out DIR --label L
 */
const fs = require('fs');
const path = require('path');
const os = require('os');
const crypto = require('crypto');
const L = require('./lab_lib');

function args() {
  const a = {}; const v = process.argv.slice(2);
  for (let i = 0; i < v.length; i += 2) a[v[i].replace(/^--/, '')] = v[i + 1];
  return a;
}

// mulberry32: small seeded PRNG so arrival sequences are reproducible.
function prng(seed) {
  let s = seed >>> 0;
  return () => { s = (s + 0x6D2B79F5) >>> 0; let t = s; t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61); return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}

function pct(sorted, p) {
  if (!sorted.length) return null;
  const i = Math.min(sorted.length - 1, Math.max(0, Math.ceil(p / 100 * sorted.length) - 1));
  return sorted[i];
}

(async () => {
  const A = args();
  const mode = A.mode || 'open';
  const cc = A.cc || 'unified11';
  const [prefix, pcount] = (A.pool || 'lab-sup-:2000').split(':');
  const poolN = parseInt(pcount, 10);
  const out = A.out; const label = A.label || `run${Date.now()}`;
  if (!out) throw new Error('--out required');
  fs.mkdirSync(out, { recursive: true });
  const rec = fs.createWriteStream(path.join(out, 'txs.jsonl'));

  const u1 = L.actor('org1', 'User1', A.channel);
  const integ = u1.contract(cc, 'IntegrationContract');
  const rnd = () => `sha256:${crypto.randomBytes(16).toString('hex')}`;
  // Several client processes share one pool without colliding: process k of N
  // uses actors k, k+N, k+2N, ... (--pool-offset k --pool-stride N).
  const pOff = parseInt(A['pool-offset'] || '0', 10), pStride = parseInt(A['pool-stride'] || '1', 10);
  const txArgs = (seq) => [`${label}-${seq}`, 'MATERIAL_CERTIFICATION', rnd(), `${prefix}${(pOff + seq * pStride) % poolN}`, '0.9', 'compliance', rnd()];

  const T0 = Number(process.hrtime.bigint()) / 1e6;
  const rel = (t) => (t == null ? null : +(t - T0).toFixed(3));
  const nowRel = () => Number(process.hrtime.bigint()) / 1e6 - T0;

  // Client-side health: CPU of this process and event-loop lag, sampled every second.
  const health = []; let lastCpu = process.cpuUsage(); let lastT = nowRel(); let lagMax = 0;
  let expect = nowRel() + 100;
  const lagTimer = setInterval(() => { const n = nowRel(); lagMax = Math.max(lagMax, n - expect); expect = n + 100; }, 100);
  let inflight = 0;
  const healthTimer = setInterval(() => {
    const c = process.cpuUsage(); const n = nowRel();
    const cpu = ((c.user - lastCpu.user) + (c.system - lastCpu.system)) / 1000 / (n - lastT) * 100;
    health.push({ t: +n.toFixed(0), cpu_pct: +cpu.toFixed(1), lag_max_ms: +lagMax.toFixed(1), inflight, load1: os.loadavg()[0] });
    lastCpu = c; lastT = n; lagMax = 0;
  }, 1000);

  const results = [];
  const record = (o) => { results.push(o); rec.write(JSON.stringify(o) + '\n'); };
  const one = async (seq, tArr) => {
    inflight++;
    const r = await L.submitTimed(integ, 'RecordProvenanceWithReputation', txArgs(seq));
    inflight--;
    record({ seq, asset: `${label}-${seq}`, t_arrival: rel(tArr), t_start: rel(r.t0), t_endorsed: rel(r.tEnd), t_submitted: rel(r.tSub),
             t_done: rel(r.t1), ok: r.ok, cls: r.ok ? null : r.cls, phase: r.phase, block: r.block ?? null,
             err: r.ok ? undefined : r.error });
  };

  const warmup = parseFloat(A.warmup || '0') * 1000;
  let windowEnd;
  const pending = new Set();
  if (mode === 'open') {
    const rate = parseFloat(A.rate); const dur = parseFloat(A.duration) * 1000;
    const maxIn = parseInt(A['max-inflight'] || '3000', 10);
    const rand = prng(parseInt(A.seed || '1', 10));
    let tNext = nowRel() + 50; let seq = 0;
    const tEnd = tNext + dur; windowEnd = tEnd;
    while (tNext < tEnd) {
      const wait = tNext - nowRel();
      if (wait > 1) await L.sleep(wait);
      const s = seq++;
      if (inflight >= maxIn) {
        record({ seq: s, asset: `${label}-${s}`, t_arrival: +tNext.toFixed(3), ok: false, cls: 'SHED_INFLIGHT_CAP', phase: 'not_sent' });
      } else {
        const p = one(s, tNext + T0); pending.add(p); p.finally(() => pending.delete(p));
      }
      tNext += -Math.log(1 - rand()) / rate * 1000;
    }
  } else {
    const W = parseInt(A.workers || '1', 10); const N = parseInt(A.count || '300', 10);
    let next = 0;
    const worker = async () => { while (next < N) { const s = next++; await one(s, nowRel() + T0); } };
    await Promise.all(Array.from({ length: W }, worker));
    windowEnd = nowRel();
  }
  const drainStart = nowRel();
  await Promise.race([Promise.all([...pending]), L.sleep(120000)]);
  const undrained = pending.size;
  clearInterval(lagTimer); clearInterval(healthTimer);
  rec.end();

  // Summary over the measurement window [warmup, windowEnd).
  const okIn = results.filter((r) => r.ok && r.t_done >= warmup && r.t_done < windowEnd);
  const arrIn = results.filter((r) => r.t_arrival >= warmup && r.t_arrival < windowEnd);
  const lat = arrIn.filter((r) => r.ok).map((r) => r.t_done - r.t_arrival).sort((a, b) => a - b);
  const svc = arrIn.filter((r) => r.ok).map((r) => r.t_done - r.t_start).sort((a, b) => a - b);
  const end = arrIn.filter((r) => r.ok && r.t_endorsed != null).map((r) => r.t_endorsed - r.t_start).sort((a, b) => a - b);
  const oc = arrIn.filter((r) => r.ok && r.t_endorsed != null).map((r) => r.t_done - r.t_endorsed).sort((a, b) => a - b);
  const fails = {};
  for (const r of results) if (!r.ok) fails[r.cls] = (fails[r.cls] || 0) + 1;
  const winS = (windowEnd - warmup) / 1000;
  const hw = health.filter((h) => h.t >= warmup && h.t < windowEnd);
  const S = (xs) => ({ p50: pct(xs, 50), p95: pct(xs, 95), p99: pct(xs, 99), max: xs.length ? xs[xs.length - 1] : null,
                       mean: xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : null });
  const summary = {
    label, mode, cc, channel: A.channel || L.CHANNEL, gateway: L.GATEWAY, pool: `${prefix}:${poolN}`,
    rate_offered: mode === 'open' ? parseFloat(A.rate) : null, workers: mode === 'closed' ? parseInt(A.workers || '1', 10) : null,
    duration_s: mode === 'open' ? parseFloat(A.duration) : null, warmup_s: warmup / 1000, window_s: +winS.toFixed(3),
    arrivals_total: results.length, arrivals_in_window: arrIn.length,
    arrival_rate_in_window: +(arrIn.length / winS).toFixed(3),
    committed_in_window: okIn.length, throughput_tps: +(okIn.length / winS).toFixed(3),
    committed_total: results.filter((r) => r.ok).length, failures_by_class: fails,
    undrained_after_120s: undrained, drain_s: +((nowRel() - drainStart) / 1000).toFixed(1),
    latency_ms_arrival_to_commit: S(lat), latency_ms_start_to_commit: S(svc),
    endorse_ms: S(end), order_commit_ms: S(oc),
    client_cpu_pct: { mean: hw.length ? +(hw.reduce((a, h) => a + h.cpu_pct, 0) / hw.length).toFixed(1) : null,
                      max: hw.length ? Math.max(...hw.map((h) => h.cpu_pct)) : null },
    event_loop_lag_ms_max: hw.length ? Math.max(...hw.map((h) => h.lag_max_ms)) : null,
    inflight_max: health.length ? Math.max(...health.map((h) => h.inflight)) : null,
    host: os.hostname(), cpus: os.cpus().length, node: process.version, started: new Date(Date.now() - nowRel()).toISOString(),
  };
  L.writeJSON(path.join(out, 'summary.json'), summary);
  L.writeJSON(path.join(out, 'health.json'), health);
  console.log(JSON.stringify({ label, rate: summary.rate_offered, tps: summary.throughput_tps,
    p50: summary.latency_ms_arrival_to_commit.p50, p95: summary.latency_ms_arrival_to_commit.p95,
    fails, cpu_max: summary.client_cpu_pct.max }));
  L.close();
  setTimeout(() => process.exit(0), 200);
})().catch((e) => { console.error(e); process.exit(1); });

'use strict';
/*
 * run11_rev.js — revision fault-injection controller (2026-10) for the two
 * ATOMIC arrangements: the revised unified binary and the InvokeChaincode
 * arrangement (icprov -> icrep). Kill policies, markers and the ledger-only
 * classification are those of run11.js; only the chaincode names and the
 * three read paths are parameterized, and both arrangements use the same
 * three reads:
 *   1. provenance event  <- <ccInteg> ProvenanceContract:GetAssetHistory(opId), non-empty
 *   2. link entry        <- <ccInteg> IntegrationContract:GetLinksForAsset(opId), non-empty
 *   3. accumulator       <- <ccRep>   ReputationContract:GetReputation(actor, dim).totalEvents > 0
 * NEITHER = none present, ALL_THREE = all present, PARTIAL = any proper subset
 * (a divergence).
 *
 * Usage: node run11_rev.js --cc=<ccInteg> --rep=<ccRep> --policy=none|postsubmit|random
 *        --n=N [--rmax=MS | --calib=<calibration run dir>] --label=NAME
 */
const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');
const { newGrpcConnection, gatewayFor, channelName } = require('./lib');
const { TextDecoder } = require('util');
const dec = new TextDecoder();

function arg(n, d) { const p = process.argv.find((a) => a.startsWith(`--${n}=`)); return p ? p.split('=')[1] : d; }
const CC = arg('cc'), REP = arg('rep', CC);
const POLICY = arg('policy', 'none');
const N = parseInt(arg('n', '100'), 10);
const EVT = arg('evt', 'MATERIAL_CERTIFICATION');
const DIM = arg('dim', 'quality');
const LABEL = arg('label', `REV_${CC}_${POLICY}`);
const RUNDIR = path.join(process.env.ATOMICITY_LOGS_DIR || (() => { throw new Error('set ATOMICITY_LOGS_DIR'); })(), `run_${LABEL}_${Date.now()}`);
fs.mkdirSync(RUNDIR, { recursive: true });

// The random policy draws from U[0, P95 of START->COMMIT_RESOLVED] measured in
// this arrangement's own fault-free calibration run.
function rmaxFromCalibration(dir) {
  const j = JSON.parse(fs.readFileSync(path.join(dir, 'result.json'), 'utf8'));
  return j.calibration.p95_start_to_commit_ms;
}
const RMAX = arg('calib') ? rmaxFromCalibration(arg('calib')) : parseInt(arg('rmax', '300'), 10);
const TRIGGER = { pre: 'START', postendorse: 'ENDORSE_DONE', postsubmit: 'SUBMIT_RETURNED' }[POLICY];

function markersOf(f) {
  try {
    return fs.readFileSync(f, 'utf8').split('\n').filter(Boolean)
      .map((l) => ({ t: +l.split('|')[0], m: l.split('|')[1], d: l.split('|')[2] }));
  } catch { return []; }
}

function runOne(opId, ratedActor) {
  return new Promise((resolve) => {
    const progFile = path.join(RUNDIR, `${opId}.prog`);
    fs.writeFileSync(progFile, '');
    const env = { ...process.env, OP_ID: opId, RATED_ACTOR: ratedActor, DIMENSION: DIM, VALUE: '0.9',
                  EVENT_TYPE: EVT, PROGRESS_FILE: progFile, CC_INTEG: CC };
    const child = spawn('node', [path.join(__dirname, 'worker11_rev.js')], { env, stdio: 'ignore' });
    let killed = false, done = false, watcher = null, timer = null;
    const finish = () => {
      if (done) return; done = true;
      if (watcher) clearInterval(watcher);
      if (timer) clearTimeout(timer);
      const ms = markersOf(progFile);
      resolve({ opId, ratedActor, killed, markers: ms.map((x) => x.m), marker_times: ms.map((x) => x.t) });
    };
    if (TRIGGER) {
      watcher = setInterval(() => {
        if (markersOf(progFile).some((x) => x.m === TRIGGER)) {
          try { process.kill(child.pid, 'SIGKILL'); } catch {}
          killed = true;
        }
      }, 2);
    } else if (POLICY === 'random') {
      let armed = false;
      watcher = setInterval(() => {
        if (armed) return;
        if (markersOf(progFile).some((x) => x.m === 'START')) {
          armed = true; clearInterval(watcher); watcher = null;
          timer = setTimeout(() => { try { process.kill(child.pid, 'SIGKILL'); killed = true; } catch {} },
                             Math.floor(Math.random() * RMAX));
        }
      }, 2);
    }
    child.on('exit', finish);
    child.on('error', finish);
  });
}

async function verify(ops) {
  const client = newGrpcConnection();
  const gw = gatewayFor(client, 'Admin');
  const net = gw.getNetwork(channelName);
  const provC = net.getContract(CC, 'ProvenanceContract');
  const integC = net.getContract(CC, 'IntegrationContract');
  const repC = net.getContract(REP, 'ReputationContract');
  const out = [];
  for (const op of ops) {
    let evPresent = false, linkPresent = false, accPresent = false;
    try {
      const h = JSON.parse(dec.decode(await provC.evaluateTransaction('GetAssetHistory', op.opId)));
      evPresent = Array.isArray(h.events) && h.events.length > 0;
    } catch { /* asset absent */ }
    try {
      const l = JSON.parse(dec.decode(await integC.evaluateTransaction('GetLinksForAsset', op.opId)));
      linkPresent = Array.isArray(l) && l.length > 0;
    } catch { /* asset absent */ }
    try {
      const s = JSON.parse(dec.decode(await repC.evaluateTransaction('GetReputation', op.ratedActor, DIM)));
      accPresent = !!(s && s.totalEvents > 0);
    } catch { /* absent */ }
    const k = [evPresent, linkPresent, accPresent].filter(Boolean).length;
    out.push({ ...op, evPresent, linkPresent, accPresent, cls: k === 0 ? 'NEITHER' : k === 3 ? 'ALL_THREE' : 'PARTIAL' });
  }
  gw.close(); client.close();
  return out;
}

function calibrationStats(records) {
  const ofs = (r, m) => { const i = r.markers.indexOf(m); return i < 0 ? null : r.marker_times[i] - r.marker_times[r.markers.indexOf('START')]; };
  const col = (m) => records.map((r) => ofs(r, m)).filter((v) => v !== null).sort((a, b) => a - b);
  const mean = (a) => a.reduce((s, v) => s + v, 0) / a.length;
  const p = (a, q) => a[Math.min(a.length - 1, Math.ceil(q * a.length) - 1)];
  const endorse = col('ENDORSE_DONE'), submit = col('SUBMIT_RETURNED'), commit = col('COMMIT_RESOLVED');
  const window = records.map((r) => {
    const s = r.markers.indexOf('SUBMIT_RETURNED'), c = r.markers.indexOf('COMMIT_RESOLVED');
    return s < 0 || c < 0 ? null : r.marker_times[c] - r.marker_times[s];
  }).filter((v) => v !== null).sort((a, b) => a - b);
  return { n: commit.length,
    mean_endorse_ms: mean(endorse), mean_submit_ms: mean(submit), mean_commit_ms: mean(commit),
    p95_start_to_commit_ms: p(commit, 0.95),
    partial_write_window_ms: { mean: mean(window), median: p(window, 0.5), p95: p(window, 0.95), min: window[0], max: window[window.length - 1] } };
}

function wilsonUpper(k, n, z = 1.96) {
  const ph = k / n, d = 1 + z * z / n, c = ph + z * z / (2 * n);
  return ((c + z * Math.sqrt(ph * (1 - ph) / n + z * z / (4 * n * n))) / d) * 100;
}

(async () => {
  console.log(`[rev] cc=${CC} rep=${REP} policy=${POLICY} n=${N} rmax=${RMAX} label=${LABEL}`);
  const t0 = Date.now();
  const ops = [];
  for (let i = 0; i < N; i++) {
    const opId = `${LABEL}-${Date.now()}-${i}-${Math.random().toString(36).slice(2, 7)}`;
    ops.push(await runOne(opId, `${opId}-actor`));
  }
  const elapsed = Date.now() - t0;
  await new Promise((r) => setTimeout(r, 5000));
  const records = await verify(ops);
  const summary = {};
  for (const r of records) summary[r.cls] = (summary[r.cls] || 0) + 1;
  const partial = records.filter((r) => r.cls === 'PARTIAL');
  const result = { label: LABEL, chaincode: CC, rep_chaincode: REP, policy: POLICY, n: N, evt: EVT, dim: DIM,
    rmax: POLICY === 'random' ? RMAX : null, rmax_source: arg('calib') || null,
    elapsed_ms: elapsed, killed: records.filter((r) => r.killed).length, summary,
    divergences: partial.length, rule_of_three_upper_pct: partial.length === 0 ? 300 / N : null,
    wilson95_upper_pct: wilsonUpper(partial.length, N),
    calibration: POLICY === 'none' ? calibrationStats(records) : null,
    partial_detail: partial.slice(0, 20), records };
  fs.writeFileSync(path.join(RUNDIR, 'result.json'), JSON.stringify(result, null, 2));
  console.log(`[rev] killed=${result.killed}/${N} summary=${JSON.stringify(summary)} PARTIAL=${partial.length} -> ${RUNDIR}`);
  if (result.calibration) console.log(`[rev] calibration ${JSON.stringify(result.calibration)}`);
})().catch((e) => { console.error('FATAL', e); process.exit(1); });

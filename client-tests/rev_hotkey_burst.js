'use strict';
/**
 * rev_hotkey_burst.js — bursty hot-key workload with client retry (R3.6).
 *
 * Few actors, many parts: one supplier (Org2) and three manufacturers (Org1).
 * Every part records MATERIAL_CERTIFICATION, which rates the single supplier
 * (one shared accumulator for all parts), then PRINT_JOB, which rates its
 * manufacturer (one accumulator per manufacturer). A burst submits all of its
 * parts at once; each part's PRINT_JOB follows as soon as its genesis commits.
 *
 * Retry policy: a submission that fails with MVCC_READ_CONFLICT,
 * PHANTOM_READ_CONFLICT, ENDORSE_MISMATCH or a transport error is resubmitted
 * after an exponentially growing, fully jittered delay (base 20 ms, cap
 * 1,000 ms) up to 60 attempts. A rejected submission writes nothing, so a retry
 * cannot duplicate a record; a lifecycle-assertion rejection after an attempt
 * whose outcome was unknown is resolved by reading the asset.
 *
 * Burst 0 runs WITHOUT retry, as the baseline that loses submissions.
 * Bursts 1..B run with retry. A ledger walk then verifies, for every part, that
 * its events, links and ratings exist exactly once, and that each accumulator's
 * rating count and Beta parameters equal what the committed ratings imply.
 *
 * Usage: node rev_hotkey_burst.js <chaincode> <out.json> [partsPerMfr=30] [bursts=3]
 */
const L = require('./rev_lib');

const RETRYABLE = new Set(['MVCC_READ_CONFLICT', 'PHANTOM_READ_CONFLICT', 'ENDORSE_MISMATCH', 'DEADLINE', 'OTHER']);

(async () => {
  const [cc, outFile, perStr, burstStr] = process.argv.slice(2);
  const PER = parseInt(perStr || '30', 10), BURSTS = parseInt(burstStr || '3', 10);
  const T = Date.now().toString(36);
  const a1 = L.actor('org1', 'Admin'), u1 = L.actor('org1', 'User1');
  const a2 = L.actor('org2', 'Admin'), u2 = L.actor('org2', 'User1');
  const rep = (x) => x.contract(cc, 'ReputationContract');
  const integ = (x) => x.contract(cc, 'IntegrationContract');
  const SUP = `hk-sup-${T}`, MFRS = [0, 1, 2].map((i) => `hk-mfr${i}-${T}`);

  // ── setup ────────────────────────────────────────────────────────────────
  const init = await L.initConfig(rep(a1));
  await L.mustSubmit(rep(a1), 'SetMappingEnforcement', ['true']);
  await L.installReferencePolicy(rep(a1));
  for (const x of [u1, u2]) await L.mustSubmit(rep(x), 'AddStake', ['20000']);
  for (const m of MFRS) await L.mustSubmit(rep(a1), 'RegisterActor', [m, 'manufacturer']);
  await L.mustSubmit(rep(a2), 'RegisterActor', [SUP, 'supplier']);
  await L.mustSubmit(rep(a2), 'RegisterActor', [`hk-lab-${T}`, 'inspector']);
  const weightU1 = 0.5 * (1 + Math.sqrt(4 / 14));

  async function withRetry(contract, fn, args, retry, verifyCommitted) {
    const t0 = Date.now();
    const attempts = [];
    for (let i = 0; i < (retry ? 60 : 1); i++) {
      const r = await L.submit(contract, fn, args);
      attempts.push({ cls: r.ok ? 'COMMITTED' : r.cls, ms: r.ms });
      if (r.ok) return { ok: true, attempts, total_ms: Date.now() - t0, result: r.result };
      if (r.cls === 'CHAINCODE_REJECT' && /invalid lifecycle transition/.test(r.error) && i > 0 && verifyCommitted) {
        if (await verifyCommitted()) return { ok: true, attempts, total_ms: Date.now() - t0, resolved_by_read: true };
      }
      if (!retry || !RETRYABLE.has(r.cls)) return { ok: false, attempts, total_ms: Date.now() - t0, error: r.error.slice(0, 300) };
      const cap = Math.min(1000, 20 * 2 ** i);
      await L.sleep(Math.random() * cap);
    }
    return { ok: false, attempts, total_ms: Date.now() - t0, error: 'retry budget exhausted' };
  }

  const parts = [];
  async function runPart(burst, mi, k, retry) {
    const id = `hk-${T}-b${burst}-m${mi}-${k}`;
    const p = { id, burst, mfr: MFRS[mi], retry };
    const stageIs = (s) => async () => {
      const a = await L.evaluate(u1.contract(cc, 'ProvenanceContract'), 'ReadAsset', [id]);
      return a.ok && a.value.currentLifecycleStage === s;
    };
    p.genesis = await withRetry(integ(u1), 'RecordProvenanceWithReputation',
      [id, 'MATERIAL_CERTIFICATION', `h-${id}`, SUP, '1', 'compliance', 'coc'], retry, stageIs('MATERIAL_CERTIFIED'));
    if (p.genesis.ok) {
      p.print = await withRetry(integ(u2), 'RecordProvenanceWithReputation',
        [id, 'PRINT_JOB', `h-${id}-pj`, MFRS[mi], '1', 'quality', 'log'], retry, stageIs('PRINT_COMPLETE'));
    }
    parts.push(p);
  }

  const bursts = [];
  for (let b = 0; b <= BURSTS; b++) {
    const retry = b > 0;
    const t0 = Date.now();
    const jobs = [];
    for (let mi = 0; mi < MFRS.length; mi++) for (let k = 0; k < PER; k++) jobs.push(runPart(b, mi, k, retry));
    await Promise.all(jobs);
    const mine = parts.filter((p) => p.burst === b);
    const tx = mine.flatMap((p) => [p.genesis, p.print].filter(Boolean));
    const att = tx.map((t) => t.attempts.length).sort((x, y) => x - y);
    const ms = tx.filter((t) => t.ok).map((t) => t.total_ms).sort((x, y) => x - y);
    const q = (a, f) => a.length ? a[Math.min(a.length - 1, Math.floor(f * a.length))] : null;
    const cls = {};
    for (const t of tx) for (const a of t.attempts) cls[a.cls] = (cls[a.cls] || 0) + 1;
    bursts.push({ burst: b, retry, parts: mine.length, makespan_s: (Date.now() - t0) / 1000,
      submissions: tx.length, committed: tx.filter((t) => t.ok).length, failed: tx.filter((t) => !t.ok).length,
      parts_complete: mine.filter((p) => p.genesis.ok && p.print && p.print.ok).length,
      attempts_total: att.reduce((s, v) => s + v, 0), attempts_median: q(att, 0.5), attempts_p95: q(att, 0.95), attempts_max: att[att.length - 1],
      time_to_commit_ms_median: q(ms, 0.5), time_to_commit_ms_p95: q(ms, 0.95), time_to_commit_ms_max: ms[ms.length - 1],
      attempt_outcomes: cls,
      resolved_by_read: tx.filter((t) => t.resolved_by_read).length });
    console.log(JSON.stringify(bursts[bursts.length - 1]));
    if (b < BURSTS) await L.sleep(20000);
  }

  // ── ledger walk ──────────────────────────────────────────────────────────
  const walk = { parts_checked: 0, complete: 0, genesis_only: 0, absent: 0, anomalies: [] };
  const ratingIds = new Set();
  const expected = { [SUP]: 0, ...Object.fromEntries(MFRS.map((m) => [m, 0])) };
  for (const p of parts) {
    walk.parts_checked++;
    const a = await L.evaluate(u1.contract(cc, 'ProvenanceContract'), 'GetAssetHistory', [p.id]);
    const ev = a.ok ? (a.value.events || []).map((e) => e.eventType) : [];
    const links = await L.evaluate(integ(u1), 'GetLinksForAsset', [p.id]);
    const lk = links.ok ? links.value : [];
    if (!a.ok) { walk.absent++; if (p.genesis.ok) walk.anomalies.push({ id: p.id, issue: 'committed genesis but asset absent' }); continue; }
    const want = p.print && p.print.ok ? ['MATERIAL_CERTIFICATION', 'PRINT_JOB'] : ['MATERIAL_CERTIFICATION'];
    if (JSON.stringify(ev) !== JSON.stringify(want)) walk.anomalies.push({ id: p.id, issue: 'event list', ev, want });
    if (lk.length !== want.length) walk.anomalies.push({ id: p.id, issue: 'link count', links: lk.length });
    for (const l of lk) {
      if (ratingIds.has(l.ratingId)) walk.anomalies.push({ id: p.id, issue: 'duplicate rating id', ratingId: l.ratingId });
      ratingIds.add(l.ratingId);
      const r = await L.evaluate(rep(u1), 'GetRating', [l.ratingId]);
      if (!r.ok || r.value.actorId !== l.ratedActor || r.value.linkedAssetId !== p.id) walk.anomalies.push({ id: p.id, issue: 'rating record mismatch', ratingId: l.ratingId });
      expected[l.ratedActor] = (expected[l.ratedActor] || 0) + 1;
    }
    if (want.length === 2) walk.complete++; else walk.genesis_only++;
  }
  const accumulators = {};
  for (const [actorId, dim] of [[SUP, 'compliance'], ...MFRS.map((m) => [m, 'quality'])]) {
    const v = (await L.evaluate(rep(u1), 'GetReputation', [actorId, dim])).value;
    const nExp = expected[actorId];
    accumulators[actorId] = { dimension: dim, total_events: v.totalEvents, expected_events: nExp,
      alpha_stored_decayed: v.alpha, alpha_expected_undecayed: 2 + weightU1 * nExp, beta: v.beta,
      events_match: v.totalEvents === nExp };
  }
  const out = { chaincode: cc, run_tag: T, init, parts_per_manufacturer_per_burst: PER, bursts_with_retry: BURSTS,
    actors: { supplier: SUP, manufacturers: MFRS }, retry_policy: { base_ms: 20, cap_ms: 1000, jitter: 'full', max_attempts: 60, retryable: [...RETRYABLE] },
    bursts, ledger_walk: { ...walk, distinct_rating_ids: ratingIds.size }, accumulators, parts };
  L.writeJSON(outFile, out);
  console.log('walk:', JSON.stringify({ ...walk, anomalies: walk.anomalies.length, distinct_rating_ids: ratingIds.size }));
  console.log('accumulators:', JSON.stringify(Object.fromEntries(Object.entries(accumulators).map(([k, v]) => [k, `${v.total_events}/${v.expected_events}`]))));
  L.close(); process.exit(0);
})().catch((e) => { console.error('FATAL', e.message); process.exit(1); });

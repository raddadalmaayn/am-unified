'use strict';
/**
 * rev_lifecycle_scenario.js — complete lifecycle scenario on the ledger
 * (R1.4, R3.2, R3.5): successful and failed events, gate refusal, outcomes
 * recorded while the actor is refused, decay-driven recovery, resumed
 * production, and disputes (one overturned with slashing, one upheld).
 *
 * Roles (two organizations): Org1 = manufacturer mfrA, customer custX,
 * regulator regX; Org2 = supplier supA, inspector labB, logistics logA.
 * Every rating-producing event is submitted by the counterparty organization
 * under the enforced reference mapping policy.
 *
 * Time compression: DecayPeriod is set to 6 s (one decay "day" = 6 s, λ = 0.98
 * per day) so that inactivity of minutes corresponds to weeks. Nothing else in
 * the model is changed.
 *
 * Gate: PRINT_JOB_START on quality, minScore 0.45, minEvents 0, maxCI 0.
 * A part's lifecycle: MATERIAL_CERTIFICATION (rates supA, compliance) →
 * AuthorizeActivity PRINT_JOB_START (gate on mfrA) → PRINT_JOB (rates mfrA,
 * quality: build completed without in-process nonconformance) → INSPECTION
 * (rates mfrA, quality) → CERTIFICATION if passed (rates supA, compliance) →
 * DELIVERY (rates logA, delivery: on time).
 *
 * Usage: node rev_lifecycle_scenario.js <chaincode> <out.json>
 */
const L = require('./rev_lib');

(async () => {
  const [cc, outFile] = process.argv.slice(2);
  const T = Date.now().toString(36);
  const a1 = L.actor('org1', 'Admin'), u1 = L.actor('org1', 'User1');
  const a2 = L.actor('org2', 'Admin'), u2 = L.actor('org2', 'User1');
  const rep = (x) => x.contract(cc, 'ReputationContract');
  const integ = (x) => x.contract(cc, 'IntegrationContract');
  const prov = (x) => x.contract(cc, 'ProvenanceContract');
  const ACT = { mfr: `mfrA-${T}`, cust: `custX-${T}`, reg: `regX-${T}`, sup: `supA-${T}`, lab: `labB-${T}`, log: `logA-${T}` };
  const t0 = Date.now();
  const tx = [];
  const snaps = [];
  const submit = async (who, c, fn, args, phase, expectOk = true) => {
    const r = await L.submit(c, fn, args);
    tx.push({ t_s: (Date.now() - t0) / 1000, phase, who: who.key, fn, args, ok: r.ok, result: r.ok ? r.result : null, error: r.ok ? null : r.error.slice(0, 300) });
    if (expectOk && !r.ok) throw new Error(`${fn}(${args.join(',')}): ${r.error}`);
    return r;
  };
  const snap = async (label, phase) => {
    const s = {};
    for (const [k, dim] of [['mfr', 'quality'], ['sup', 'compliance'], ['log', 'delivery']]) {
      const v = (await L.evaluate(rep(u1), 'GetReputation', [ACT[k], dim])).value;
      s[k] = { score: v.score, alpha: v.alpha, beta: v.beta, events: v.totalEvents, ci: [v.confidenceLow, v.confidenceHigh] };
    }
    const e = (await L.evaluate(integ(u1), 'CheckActorEligibility', [ACT.mfr, 'PRINT_JOB_START'])).value;
    snaps.push({ t_s: (Date.now() - t0) / 1000, label, phase, ...s, mfr_eligible: e.eligible });
  };

  // ── setup ────────────────────────────────────────────────────────────────
  const init = await L.initConfig(rep(a1));
  const cfg = (await L.evaluate(rep(a1), 'GetConfig', [])).value;
  cfg.decayPeriod = 6;
  await submit(a1, rep(a1), 'UpdateConfig', [JSON.stringify(cfg)], 'setup');
  await submit(a1, rep(a1), 'SetMappingEnforcement', ['true'], 'setup');
  await L.installReferencePolicy(rep(a1));
  for (const x of [a1, u1, a2, u2]) await submit(x, rep(x), 'AddStake', ['20000'], 'setup');
  await submit(a1, rep(a1), 'RegisterActor', [ACT.mfr, 'manufacturer'], 'setup');
  await submit(a1, rep(a1), 'RegisterActor', [ACT.cust, 'customer'], 'setup');
  await submit(a1, rep(a1), 'RegisterActor', [ACT.reg, 'regulator'], 'setup');
  await submit(a2, rep(a2), 'RegisterActor', [ACT.sup, 'supplier'], 'setup');
  await submit(a2, rep(a2), 'RegisterActor', [ACT.lab, 'inspector'], 'setup');
  await submit(a2, rep(a2), 'RegisterActor', [ACT.log, 'logistics'], 'setup');
  await submit(a1, rep(a1), 'AddArbitrator', ['Org1MSP/user1'], 'setup');
  await submit(a1, integ(a1), 'SetReputationGate', ['PRINT_JOB_START', 'quality', '0.45', '0', '0', 'true'], 'setup');
  await snap('start', 'setup');

  const parts = [];
  let n = 0;
  const newPart = async (phase) => {
    const id = `life-${T}-P${String(n++).padStart(2, '0')}`;
    await submit(u1, integ(u1), 'RecordProvenanceWithReputation', [id, 'MATERIAL_CERTIFICATION', `h-${id}-mc`, ACT.sup, '1', 'compliance', 'coc'], phase);
    const auth = await submit(u1, integ(u1), 'AuthorizeActivity', [id, 'PRINT_JOB_START', ACT.mfr, `h-${id}-auth`], phase, false);
    const p = { id, phase, authorized: auth.ok, refusal: auth.ok ? null : auth.error.replace(/.*authorization refused: /, ''), printed: false, inspection: null, ratings: {} };
    parts.push(p);
    return p;
  };
  const print = async (p, v) => {
    const r = await submit(u2, integ(u2), 'RecordProvenanceWithReputation', [p.id, 'PRINT_JOB', `h-${p.id}-pj`, ACT.mfr, v, 'quality', 'build-log'], p.phase);
    p.printed = true; p.ratings.print = r.result;
  };
  const inspect = async (p, v, phase) => {
    const eligibleBefore = (await L.evaluate(integ(u1), 'CheckActorEligibility', [ACT.mfr, 'PRINT_JOB_START'])).value.eligible;
    const r = await submit(u2, integ(u2), 'RecordProvenanceWithReputation', [p.id, 'INSPECTION', `h-${p.id}-in`, ACT.mfr, v, 'quality', 'ct-scan'], phase || p.phase);
    p.inspection = v === '1' ? 'pass' : 'fail'; p.ratings.inspection = r.result;
    p.inspected_while_mfr_ineligible = !eligibleBefore;
  };
  const finish = async (p, onTime) => {
    if (p.inspection !== 'pass') return;
    await submit(u1, integ(u1), 'RecordProvenanceWithReputation', [p.id, 'CERTIFICATION', `h-${p.id}-ce`, ACT.sup, '1', 'compliance', 'cert'], p.phase);
    await submit(u1, integ(u1), 'RecordProvenanceWithReputation', [p.id, 'DELIVERY', `h-${p.id}-dl`, ACT.log, onTime ? '1' : '0', 'delivery', 'pod'], p.phase);
    p.delivered = onTime ? 'on-time' : 'late';
  };

  // ── A. good period: 4 parts pass, one late delivery ─────────────────────
  for (let i = 0; i < 4; i++) {
    const p = await newPart('A_good');
    await print(p, '1'); await inspect(p, '1'); await finish(p, i !== 2);
    await snap(`${p.id} delivered`, 'A_good');
  }

  // ── B. degradation: builds with nonconformances, inspections fail ──────
  // Parts are printed in pairs before inspection, so an inspection outcome can
  // arrive after the manufacturer has fallen below the gate.
  let refused = null;
  for (let pair = 0; pair < 6 && !refused; pair++) {
    const batch = [];
    for (let j = 0; j < 2; j++) {
      const p = await newPart('B_degraded');
      if (!p.authorized) { refused = p; break; }
      await print(p, '0');
      batch.push(p);
    }
    for (const p of batch) { await inspect(p, '0'); await snap(`${p.id} inspection failed`, 'B_degraded'); }
  }
  if (!refused) {
    const p = await newPart('B_degraded');
    if (!p.authorized) refused = p;
  }
  await snap('after refusal', 'C_refused');

  // ── C. outcome recorded while refused: a part already in inspection ─────
  const pending = parts.filter((p) => p.printed && p.inspection === null);
  for (const p of pending) await inspect(p, '0', 'C_refused');

  // ── D. recovery by inactivity: poll until the gate admits again ─────────
  const waitStart = Date.now();
  let eligibleAgainAfter = null;
  while (Date.now() - waitStart < 15 * 60 * 1000) {
    await L.sleep(3000);
    await snap('inactive', 'D_inactive');
    if (snaps[snaps.length - 1].mfr_eligible) { eligibleAgainAfter = (Date.now() - waitStart) / 1000; break; }
  }

  // ── E. resumed production: 4 good parts ──────────────────────────────────
  for (let i = 0; i < 4; i++) {
    const p = await newPart('E_resumed');
    if (!p.authorized) { await snap(`${p.id} refused`, 'E_resumed'); continue; }
    await print(p, '1'); await inspect(p, '1'); await finish(p, true);
    await snap(`${p.id} delivered`, 'E_resumed');
  }

  // ── F. disputes: one failed-inspection rating overturned, one upheld ────
  const failed = parts.filter((p) => p.inspection === 'fail');
  const disputes = [];
  for (const [p, verdict] of [[failed[failed.length - 1], 'overturned'], [failed[0], 'upheld']]) {
    const before = (await L.evaluate(rep(u1), 'GetReputation', [ACT.mfr, 'quality'])).value;
    const stakeBefore = (await L.evaluate(rep(u1), 'GetStake', ['Org2MSP/user1'])).value;
    const d = await submit(a1, rep(a1), 'InitiateDispute', [p.ratings.inspection, 'nonconformity traced to powder lot, not to the build'], 'F_dispute');
    await submit(u1, rep(u1), 'ResolveDispute', [d.result, verdict, `arbitration of ${p.id}`], 'F_dispute');
    const after = (await L.evaluate(rep(u1), 'GetReputation', [ACT.mfr, 'quality'])).value;
    const stakeAfter = (await L.evaluate(rep(u1), 'GetStake', ['Org2MSP/user1'])).value;
    const rating = (await L.evaluate(rep(u1), 'GetRating', [p.ratings.inspection])).value;
    disputes.push({ part: p.id, ratingId: p.ratings.inspection, verdict, rating_weight: rating.weight,
      mfr_before: { alpha: before.alpha, beta: before.beta, events: before.totalEvents, score: before.score },
      mfr_after: { alpha: after.alpha, beta: after.beta, events: after.totalEvents, score: after.score },
      inspector_stake_before: stakeBefore.balance, inspector_stake_after: stakeAfter.balance });
    await snap(`dispute ${verdict}`, 'F_dispute');
  }

  // Inspector weight after the disputes, read from a new rating record (the
  // meta-reputation itself has no query; each rating stores its weight).
  const wp = await newPart('G_after_disputes');
  let inspectorWeightAfter = null;
  if (wp.authorized) {
    await print(wp, '1');
    const rr = (await L.evaluate(rep(u1), 'GetRating', [wp.ratings.print])).value;
    inspectorWeightAfter = rr ? rr.weight : null;
  }
  const firstPrint = parts.find((p) => p.ratings.print);
  const inspectorWeightBefore = firstPrint ? (await L.evaluate(rep(u1), 'GetRating', [firstPrint.ratings.print])).value.weight : null;

  // ── ledger walk ──────────────────────────────────────────────────────────
  const walk = [];
  for (const p of parts) {
    const a = await L.evaluate(prov(u1), 'ReadAsset', [p.id]);
    const h = await L.evaluate(prov(u1), 'GetAssetHistory', [p.id]);
    const links = await L.evaluate(integ(u1), 'GetLinksForAsset', [p.id]);
    walk.push({ id: p.id, phase: p.phase, authorized: p.authorized, stage: a.ok ? a.value.currentLifecycleStage : null,
      events: h.ok ? (h.value.events || []).map((e) => e.eventType) : [], links: links.ok ? links.value.length : 0 });
  }
  const submittedOutcomes = tx.filter((t) => t.ok && t.fn === 'RecordProvenanceWithReputation').length;
  const linksTotal = walk.reduce((s, w) => s + w.links, 0);
  const outcomeEvents = walk.reduce((s, w) => s + w.events.filter((e) => e !== 'PRINT_JOB_START').length, 0);
  const out = {
    chaincode: cc, run_tag: T, init, decay_period_s: 6, lambda_per_period: 0.98,
    gate: { eventType: 'PRINT_JOB_START', dimension: 'quality', minScore: 0.45, minEvents: 0, maxCI: 0 },
    actors: ACT, parts, refused_part: refused ? refused.id : null,
    outcomes_recorded_while_mfr_ineligible: parts.filter((p) => p.inspected_while_mfr_ineligible).map((p) => p.id),
    eligible_again_after_inactivity_s: eligibleAgainAfter,
    disputes, inspector_weight_before_disputes: inspectorWeightBefore, inspector_weight_after_disputes: inspectorWeightAfter,
    snapshots: snaps,
    ledger_walk: walk,
    consistency: {
      committed_bridge_submissions: submittedOutcomes,
      outcome_events_on_ledger: outcomeEvents,
      link_entries_on_ledger: linksTotal,
      authorizations_committed: tx.filter((t) => t.ok && t.fn === 'AuthorizeActivity').length,
      authorizations_refused: tx.filter((t) => !t.ok && t.fn === 'AuthorizeActivity').length,
      unexpected_failures: tx.filter((t) => !t.ok && t.fn !== 'AuthorizeActivity').length,
    },
    transactions: tx,
  };
  L.writeJSON(outFile, out);
  console.log(JSON.stringify(out.consistency), 'refused:', out.refused_part, 'recovered after', eligibleAgainAfter, 's');
  console.log('outcomes recorded while ineligible:', out.outcomes_recorded_while_mfr_ineligible.join(','));
  for (const d of disputes) console.log(d.verdict, 'mfr', JSON.stringify(d.mfr_before), '->', JSON.stringify(d.mfr_after), 'stake', d.inspector_stake_before, '->', d.inspector_stake_after);
  L.close(); process.exit(0);
})().catch((e) => { console.error('FATAL', e.message); process.exit(1); });

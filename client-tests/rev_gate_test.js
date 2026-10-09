'use strict';
/**
 * rev_gate_test.js — reputation gate pass/reject test on the ledger (R2.5, R3.2).
 *
 * Gate on the authorization event PRINT_JOB_START, dimension quality:
 *   minScore 0.60, minEvents 6, maxCI 0.62 (95% Beta credible-interval width).
 * Four manufacturers (Org1) are given ledger histories that fail exactly one
 * criterion each, or none:
 *   gt-mfr-pass      16 ratings v=1 by a fresh counterparty rater (w=0.767)
 *   gt-mfr-lowscore  12 ratings v=1 and 12 ratings v=0           -> score fails
 *   gt-mfr-few        4 ratings v=1                               -> events fail
 *   gt-mfr-wideci     8 ratings v=1 by a rater whose weight fell to 0.252
 *                     after 10 overturned disputes                -> CI fails
 * Ratings come from bridge outcomes (PRINT_JOB, INSPECTION) submitted by Org2,
 * which holds the inspector role, under the enforced mapping policy.
 *
 * Then, for each manufacturer, AuthorizeActivity(PRINT_JOB_START) is submitted
 * on a fresh asset and the ledger is walked: a refusal must leave the asset's
 * history unchanged; an authorization must append one event without moving
 * the stage. Finally the R3.2 property is checked: an outcome (a failed
 * inspection) about the refused manufacturer is still recorded, and a gate on
 * an outcome event type is refused by SetReputationGate.
 *
 * Usage: node rev_gate_test.js <chaincode> <out.json>
 */
const L = require('./rev_lib');

(async () => {
  const [cc, outFile] = process.argv.slice(2);
  const T = Date.now().toString(36);
  const a1 = L.actor('org1', 'Admin'), u1 = L.actor('org1', 'User1');
  const a2 = L.actor('org2', 'Admin'), u2 = L.actor('org2', 'User1');
  const rep = (x) => x.contract(cc, 'ReputationContract');
  const integ = (x) => x.contract(cc, 'IntegrationContract');
  const log = [];
  const step = async (who, c, fn, args, expectOk = true) => {
    const r = await L.submit(c, fn, args);
    log.push({ who: who.key, fn, args, ok: r.ok, error: r.ok ? null : r.error, ms: r.ms });
    if (expectOk && !r.ok) throw new Error(`${fn}(${args.join(',')}) by ${who.key}: ${r.error}`);
    return r;
  };

  // ── setup ────────────────────────────────────────────────────────────────
  const init = await L.initConfig(rep(a1));
  await step(a1, rep(a1), 'SetMappingEnforcement', ['true']);
  await L.installReferencePolicy(rep(a1));
  for (const x of [a1, u1, u2]) await step(x, rep(x), 'AddStake', ['20000']);
  // The low-weight rater loses 10% per overturned rating; stake enough to stay
  // above the 10,000 minimum through ten slashes (100,000 x 0.9^10 = 34,868).
  await step(a2, rep(a2), 'AddStake', ['100000']);
  const mfrs = ['gt-mfr-pass', 'gt-mfr-lowscore', 'gt-mfr-few', 'gt-mfr-wideci', 'gt-victim'];
  for (const m of mfrs) await step(a1, rep(a1), 'RegisterActor', [`${m}-${T}`, 'manufacturer']);
  await step(a2, rep(a2), 'RegisterActor', [`gt-sup-${T}`, 'supplier']);
  await step(a2, rep(a2), 'RegisterActor', [`gt-lab-${T}`, 'inspector']);
  const M = Object.fromEntries(mfrs.map((m) => [m, `${m}-${T}`]));
  const SUP = `gt-sup-${T}`;
  await step(a1, integ(a1), 'SetReputationGate', ['PRINT_JOB_START', 'quality', '0.60', '6', '0.62', 'true']);
  const gateOnOutcome = await step(a1, integ(a1), 'SetReputationGate', ['INSPECTION', 'quality', '0.60', '6', '0', 'true'], false);

  // ── histories ────────────────────────────────────────────────────────────
  let partNo = 0;
  const part = async (mfr, rater, printV, inspV) => {
    const id = `gt-${T}-P${partNo++}`;
    await step(u1, integ(u1), 'RecordProvenanceWithReputation', [id, 'MATERIAL_CERTIFICATION', `h-${id}-mc`, SUP, '1', 'compliance', 'ev']);
    await step(rater, integ(rater), 'RecordProvenanceWithReputation', [id, 'PRINT_JOB', `h-${id}-pj`, mfr, printV, 'quality', 'ev']);
    if (inspV !== null) await step(rater, integ(rater), 'RecordProvenanceWithReputation', [id, 'INSPECTION', `h-${id}-in`, mfr, inspV, 'quality', 'ev']);
    return id;
  };
  for (let i = 0; i < 8; i++) await part(M['gt-mfr-pass'], u2, '1', '1');
  for (let i = 0; i < 12; i++) await part(M['gt-mfr-lowscore'], u2, '1', '0');
  for (let i = 0; i < 2; i++) await part(M['gt-mfr-few'], u2, '1', '1');

  // low-weight rater: 10 of Org2 Admin's quality ratings overturned on dispute
  await step(a1, rep(a1), 'AddArbitrator', ['Org1MSP/user1']);
  const disputes = [];
  for (let i = 0; i < 10; i++) {
    const r = await step(a2, rep(a2), 'SubmitRating', [M['gt-victim'], 'quality', '0', `ev-${i}`, String(Math.floor(Date.now() / 1000))]);
    const d = await step(a1, rep(a1), 'InitiateDispute', [r.result, 'outcome misattributed']);
    await step(u1, rep(u1), 'ResolveDispute', [d.result, 'overturned', 'evidence did not support the rating']);
    disputes.push({ ratingId: r.result, disputeId: d.result });
  }
  const widePart = [];
  for (let i = 0; i < 4; i++) widePart.push(await part(M['gt-mfr-wideci'], a2, '1', '1'));
  // Weight actually applied by the low-weight rater, read from its rating records.
  const wideLinks = (await L.evaluate(integ(u1), 'GetLinksForAsset', [widePart[0]])).value || [];
  const wideWeights = [];
  for (const l of wideLinks) {
    const r = (await L.evaluate(rep(u1), 'GetRating', [l.ratingId])).value;
    if (r && r.actorId === M['gt-mfr-wideci']) wideWeights.push(r.weight);
  }
  const passLinks = (await L.evaluate(integ(u1), 'GetLinksForAsset', [`gt-${T}-P0`])).value || [];
  const passWeights = [];
  for (const l of passLinks) {
    const r = (await L.evaluate(rep(u1), 'GetRating', [l.ratingId])).value;
    if (r && r.actorId === M['gt-mfr-pass']) passWeights.push(r.weight);
  }
  const metaA2 = { weight_applied: wideWeights, fresh_rater_weight: passWeights };

  // ── gate decisions ───────────────────────────────────────────────────────
  const decisions = [];
  for (const m of ['gt-mfr-pass', 'gt-mfr-lowscore', 'gt-mfr-few', 'gt-mfr-wideci']) {
    const id = `gt-${T}-AUTH-${m}`;
    await step(u1, integ(u1), 'RecordProvenanceWithReputation', [id, 'MATERIAL_CERTIFICATION', `h-${id}`, SUP, '1', 'compliance', 'ev']);
    const before = (await L.evaluate(u1.contract(cc, 'ProvenanceContract'), 'ReadAsset', [id])).value;
    const elig = (await L.evaluate(integ(u1), 'CheckActorEligibility', [M[m], 'PRINT_JOB_START'])).value;
    const acc = (await L.evaluate(rep(u1), 'GetReputation', [M[m], 'quality'])).value;
    const r = await step(u1, integ(u1), 'AuthorizeActivity', [id, 'PRINT_JOB_START', M[m], `h-${id}-auth`], false);
    const after = (await L.evaluate(u1.contract(cc, 'ProvenanceContract'), 'ReadAsset', [id])).value;
    decisions.push({
      actor: m, label: M[m], accepted: r.ok, error: r.ok ? null : r.error.replace(/.*authorization refused: /, 'authorization refused: ').slice(0, 300),
      score: acc.score, alpha: acc.alpha, beta: acc.beta, total_events: acc.totalEvents,
      ci: [acc.confidenceLow, acc.confidenceHigh], ci_width: acc.confidenceHigh - acc.confidenceLow,
      score_ok: elig.score >= 0.60, events_ok: elig.totalEvents >= 6, ci_ok: !elig.ciWidthBlocked,
      history_before: before.historyTxIDs.length, history_after: after.historyTxIDs.length,
      stage_before: before.currentLifecycleStage, stage_after: after.currentLifecycleStage,
    });
  }

  // ── R3.2: an outcome about the refused manufacturer is still recorded ────
  const low = M['gt-mfr-lowscore'];
  const accBefore = (await L.evaluate(rep(u1), 'GetReputation', [low, 'quality'])).value;
  const pid = await part(low, u2, '1', null);
  const insp = await step(u2, integ(u2), 'RecordProvenanceWithReputation', [pid, 'INSPECTION', `h-${pid}-in`, low, '0', 'quality', 'ev'], false);
  const accAfter = (await L.evaluate(rep(u1), 'GetReputation', [low, 'quality'])).value;
  const pAfter = (await L.evaluate(u1.contract(cc, 'ProvenanceContract'), 'ReadAsset', [pid])).value;
  const bridgeAuth = await step(u2, integ(u2), 'RecordProvenanceWithReputation', [pid + 'x', 'PRINT_JOB_START', 'h', low, '1', 'quality', 'ev'], false);

  const out = {
    chaincode: cc, run_tag: T, init, started_with: 'enforced mapping policy, reference policy installed',
    gate: { eventType: 'PRINT_JOB_START', dimension: 'quality', minScore: 0.60, minEvents: 6, maxCI: 0.62, enforced: true },
    gate_on_outcome_event_refused: !gateOnOutcome.ok, gate_on_outcome_error: gateOnOutcome.error,
    low_weight_rater: { key: 'Org2MSP/org2admin', overturned_disputes: disputes.length, meta_rating_quality: metaA2 },
    decisions,
    outcome_recorded_for_refused_actor: {
      actor: low, inspection_accepted: insp.ok, error: insp.ok ? null : insp.error,
      stage_after: pAfter.currentLifecycleStage,
      beta_before: accBefore.beta, beta_after: accAfter.beta,
      events_before: accBefore.totalEvents, events_after: accAfter.totalEvents,
    },
    authorization_event_through_bridge_refused: !bridgeAuth.ok, bridge_auth_error: bridgeAuth.error,
    transactions: log.length, failed_unexpected: log.filter((x) => !x.ok).length,
    log,
  };
  L.writeJSON(outFile, out);
  for (const d of decisions) console.log(`${d.actor.padEnd(16)} accepted=${d.accepted} score=${d.score.toFixed(3)} events=${d.total_events} ciW=${d.ci_width.toFixed(3)} hist ${d.history_before}->${d.history_after}`);
  console.log('gate on outcome refused:', out.gate_on_outcome_event_refused, '| failed inspection recorded:', insp.ok, pAfter.currentLifecycleStage, '| bridge auth refused:', out.authorization_event_through_bridge_refused);
  console.log('low-weight rater meta:', JSON.stringify(metaA2));
  L.close(); process.exit(0);
})().catch((e) => { console.error('FATAL', e.message); process.exit(1); });

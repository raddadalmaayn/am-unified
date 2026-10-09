'use strict';
/**
 * rev_security_tests.js — identity switching and mapping-policy tests (R1.2),
 * each case run against the submitted binary (v1.0, chaincode "unified") and
 * the revised binary (v1.1). Expected v1.1 outcomes are asserted; v1.0
 * outcomes are recorded as observed.
 *
 * The v1.1 cases use two namespaces of the same binary:
 *   <ccOff>  mapping policy NOT enforced, so identity effects are isolated
 *   <ccOn>   mapping policy enforced, reference policy installed
 * Org1's User1 and Org2's User1 both carry the certificate CN "user1".
 *
 * Usage: node rev_security_tests.js <ccV10> <ccOff> <ccOn> <out.json>
 */
const L = require('./rev_lib');

(async () => {
  const [cc10, ccOff, ccOn, outFile] = process.argv.slice(2);
  const T = Date.now().toString(36);
  const a1 = L.actor('org1', 'Admin'), u1 = L.actor('org1', 'User1');
  const a2 = L.actor('org2', 'Admin'), u2 = L.actor('org2', 'User1');
  const R = (x, cc) => x.contract(cc, 'ReputationContract');
  const I = (x, cc) => x.contract(cc, 'IntegrationContract');
  const bridge = (x, cc, asset, evt, actor, v, dim) =>
    L.submit(I(x, cc), 'RecordProvenanceWithReputation', [asset, evt, 'h', actor, v, dim, 'ev']);
  const cases = [];
  const rec = (id, description, v10, v11, expectV11Ok, v11Note) => {
    const c = { id, description,
      v10: v10 ? { accepted: v10.ok, detail: v10.ok ? v10.result || 'ok' : v10.error.replace(/.*chaincode response 500, /, '').slice(0, 220) } : null,
      v11: { accepted: v11.ok, detail: v11.ok ? v11.result || 'ok' : v11.error.replace(/.*chaincode response 500, /, '').slice(0, 220) },
      v11_expected_accepted: expectV11Ok, v11_as_expected: v11.ok === expectV11Ok, note: v11Note || null };
    cases.push(c);
    console.log(`${id.padEnd(4)} v1.0=${c.v10 ? c.v10.accepted : '-'} v1.1=${c.v11.accepted} ${c.v11_as_expected ? 'OK' : 'UNEXPECTED'}  ${description}`);
  };

  // setup v1.1 namespaces
  await L.initConfig(R(a1, ccOff));
  await L.mustSubmit(R(a1, ccOff), 'SetMappingEnforcement', ['false']);
  await L.mustSubmit(R(u1, ccOff), 'AddStake', ['20000']);
  await L.initConfig(R(a1, ccOn));
  await L.mustSubmit(R(a1, ccOn), 'SetMappingEnforcement', ['true']);
  await L.installReferencePolicy(R(a1, ccOn));
  for (const x of [a1, u1, a2, u2]) await L.mustSubmit(R(x, ccOn), 'AddStake', ['20000']);
  const MFR = `sec-mfr-${T}`, SUP = `sec-sup-${T}`, LOG = `sec-log-${T}`;
  await L.mustSubmit(R(a1, ccOn), 'RegisterActor', [MFR, 'manufacturer']);
  await L.mustSubmit(R(a2, ccOn), 'RegisterActor', [SUP, 'supplier']);
  await L.mustSubmit(R(a2, ccOn), 'RegisterActor', [LOG, 'logistics']);
  await L.mustSubmit(R(a2, ccOn), 'RegisterActor', [`sec-lab-${T}`, 'inspector']);
  // Org2 User1 never stakes in ccOff; Org1 User1 does (above).
  const st10 = await L.evaluate(R(u1, cc10), 'GetStake', ['user1']);

  // S1 cross-organization CN collision: Org2's user1 rates using Org1's user1 stake
  rec('S1', 'Org2 identity with the same CN as a staked Org1 identity submits a bridge rating without staking',
    await bridge(u2, cc10, `sec-${T}-s1a`, 'MATERIAL_CERTIFICATION', `sec-x-${T}`, '1', 'quality'),
    await bridge(u2, ccOff, `sec-${T}-s1b`, 'MATERIAL_CERTIFICATION', `sec-x-${T}`, '1', 'quality'),
    false, 'v1.0 keys stake on CN only (STAKE:user1); v1.1 keys it on Org2MSP/user1');
  // S2 same organization, second identity rates its own organization's actor
  const s2genesis = await bridge(u1, ccOn, `sec-${T}-s2b`, 'MATERIAL_CERTIFICATION', SUP, '1', 'compliance');
  rec('S2', 'Second identity of the manufacturer\'s own organization rates the manufacturer (bridge, PRINT_JOB)',
    await bridge(a1, cc10, `sec-${T}-s2a2`, 'MATERIAL_CERTIFICATION', `Org1-mfr-${T}`, '1', 'quality'),
    s2genesis.ok ? await bridge(a1, ccOn, `sec-${T}-s2b`, 'PRINT_JOB', MFR, '1', 'quality') : s2genesis,
    false, 'v1.0 has no notion of the rated actor\'s organization');
  // S3 counterparty control for S2: inspector organization rates the manufacturer
  rec('S3', 'Control: counterparty organization holding the inspector role rates the manufacturer',
    null, await bridge(u2, ccOn, `sec-${T}-s2b`, 'PRINT_JOB', MFR, '1', 'quality'), true);
  // S4 fabricated, unregistered label
  rec('S4', 'Rating names an actor label that no organization registered',
    await bridge(u1, cc10, `sec-${T}-s4a`, 'MATERIAL_CERTIFICATION', `ghost-${T}`, '1', 'compliance'),
    await bridge(u1, ccOn, `sec-${T}-s4b`, 'MATERIAL_CERTIFICATION', `ghost-${T}`, '1', 'compliance'), false);
  // S5 wrong rated role for the event
  rec('S5', 'MATERIAL_CERTIFICATION rates a logistics actor instead of a supplier',
    await bridge(u1, cc10, `sec-${T}-s5a`, 'MATERIAL_CERTIFICATION', `logistics-${T}`, '1', 'compliance'),
    await bridge(u1, ccOn, `sec-${T}-s5b`, 'MATERIAL_CERTIFICATION', LOG, '1', 'compliance'), false);
  // S6 wrong dimension for the event
  rec('S6', 'MATERIAL_CERTIFICATION rates the supplier in the delivery dimension',
    await bridge(u1, cc10, `sec-${T}-s6a`, 'MATERIAL_CERTIFICATION', `supplier-${T}`, '1', 'delivery'),
    await bridge(u1, ccOn, `sec-${T}-s6b`, 'MATERIAL_CERTIFICATION', SUP, '1', 'delivery'), false);
  // S7 label takeover by another organization
  rec('S7', 'Org2 administrator re-binds a label registered by Org1',
    null, await L.submit(R(a2, ccOn), 'RegisterActor', [MFR, 'supplier']), false, 'v1.0 has no registry');
  // S8 client (non-admin) identity registers an actor
  rec('S8', 'Client identity (NodeOU client) registers an actor label for its organization',
    null, await L.submit(R(u1, ccOn), 'RegisterActor', [`sec-mfr2-${T}`, 'manufacturer']), false);
  // S9 direct rating path, same organization
  rec('S9', 'Direct SubmitRating by the rated actor\'s own organization',
    await L.submit(R(a1, cc10), 'SubmitRating', [`Org1-mfr-${T}`, 'quality', '1', 'ev', '0']),
    await L.submit(R(a1, ccOn), 'SubmitRating', [MFR, 'quality', '1', 'ev', '0']), false);
  // S10 ResetStake by an arbitrary caller (harmless target key)
  rec('S10', 'Arbitrary caller zeroes a stake record with ResetStake',
    await L.submit(R(u2, cc10), 'ResetStake', [`sec-dummy-${T}`]),
    await L.submit(R(u2, ccOn), 'ResetStake', [`sec-dummy-${T}`]), false);
  // S11 gate on an outcome event type
  rec('S11', 'Administrator places a reputation gate on an outcome event (INSPECTION)',
    await L.submit(I(a1, cc10), 'SetReputationGate', [`SEC_NOOP_${T}`, 'quality', '0.5', '0', '0', 'false']),
    await L.submit(I(a1, ccOn), 'SetReputationGate', ['INSPECTION', 'quality', '0.5', '0', '0', 'true']), false,
    'v1.0 accepts a gate on any event string (a non-enforced gate on an unused string is used here to avoid disturbing the v1.0 namespace)');

  const out = { run_tag: T, chaincodes: { v10: cc10, v11_unenforced: ccOff, v11_enforced: ccOn },
    org1_user1_stake_on_v10: st10.value, cases,
    v11_all_as_expected: cases.every((c) => c.v11_as_expected) };
  L.writeJSON(outFile, out);
  console.log('v1.1 all as expected:', out.v11_all_as_expected);
  L.close(); process.exit(out.v11_all_as_expected ? 0 : 2);
})().catch((e) => { console.error('FATAL', e.message); process.exit(1); });

'use strict';
/**
 * setup.js — prepares a v1.1 namespace on one channel for the lab load
 * experiments: configuration, the reference mapping policy (enforced by
 * default), an Org1 manufacturer actor (so Org1 holds a submitter role for
 * MATERIAL_CERTIFICATION), a pool of Org2 supplier actors, and stake for the
 * submitting identity. Idempotent: rerunning skips what already exists.
 *
 * Usage: node setup.js <chaincode> <poolPrefix> <poolSize> [channel]
 * Output: one JSON line with what was done, and exit code 0 only if the
 * namespace is ready (a test bridge write committed).
 */
const L = require('./lab_lib');
(async () => {
  const [cc, prefix, nStr, channel] = process.argv.slice(2);
  const n = parseInt(nStr || '2000', 10);
  const a1 = L.actor('org1', 'Admin', channel), a2 = L.actor('org2', 'Admin', channel);
  const u1 = L.actor('org1', 'User1', channel);
  const rep1 = a1.contract(cc, 'ReputationContract'), rep2 = a2.contract(cc, 'ReputationContract');
  const out = { cc, channel: channel || L.CHANNEL, pool: `${prefix}0..${prefix}${n - 1}` };

  const init = await L.submit(rep1, 'InitConfig', []);
  if (!init.ok && !/already initialized/.test(init.error)) throw new Error(`InitConfig: ${init.error}`);
  out.init = init.ok ? 'initialized' : 'already initialized';

  for (const r of L.REFERENCE_POLICY) await L.mustSubmit(rep1, 'SetMappingRule', [r.evt, r.rated, r.dims, r.subs], `rule ${r.evt}`);
  out.rules = L.REFERENCE_POLICY.length;

  const mfr = await L.evaluate(rep1, 'GetActor', ['lab-mfr-org1']);
  if (!mfr.ok) await L.mustSubmit(rep1, 'RegisterActor', ['lab-mfr-org1', 'manufacturer']);

  let registered = 0, existed = 0, failed = 0;
  for (let i = 0; i < n; i += 50) {
    const batch = [];
    for (let j = i; j < Math.min(n, i + 50); j++) {
      batch.push((async () => {
        const g = await L.evaluate(rep2, 'GetActor', [`${prefix}${j}`]);
        if (g.ok) return 'existed';
        const r = await L.submit(rep2, 'RegisterActor', [`${prefix}${j}`, 'supplier']);
        if (!r.ok) console.error(`register ${prefix}${j}: ${r.error}`);
        return r.ok ? 'registered' : 'failed';
      })());
    }
    for (const s of await Promise.all(batch)) { if (s === 'registered') registered++; else if (s === 'existed') existed++; else failed++; }
  }
  Object.assign(out, { registered, existed, failed });

  const repU = u1.contract(cc, 'ReputationContract');
  const st = await L.evaluate(repU, 'GetStake', [u1.key]);
  const bal = st.ok && st.value ? st.value.balance : 0;
  if (!(bal >= 10000)) await L.mustSubmit(repU, 'AddStake', ['20000']);
  out.submitter = u1.key;
  out.stake_before = bal;

  const t = await L.submit(u1.contract(cc, 'IntegrationContract'), 'RecordProvenanceWithReputation',
    [`lab-setup-check-${Date.now()}`, 'MATERIAL_CERTIFICATION', 'sha256:setup', `${prefix}0`, '0.9', 'compliance', 'sha256:ev']);
  out.test_write = t.ok ? `committed in ${t.ms.toFixed(1)} ms` : `FAILED: ${t.error}`;
  console.log(JSON.stringify(out));
  L.close();
  process.exit(t.ok && failed === 0 ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(1); });

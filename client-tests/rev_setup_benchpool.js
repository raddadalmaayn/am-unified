'use strict';
/**
 * rev_setup_benchpool.js — prepares a namespace for bench.js condition K
 * (bridge write under the enforced mapping policy): the reference mapping
 * policy, an Org1 manufacturer actor (so Org1 holds a submitter role for
 * MATERIAL_CERTIFICATION) and a pool of Org2 supplier actors.
 *
 * Usage: node rev_setup_benchpool.js <chaincode> <poolPrefix> <poolSize>
 */
const L = require('./rev_lib');
(async () => {
  const [cc, prefix, nStr] = process.argv.slice(2);
  const n = parseInt(nStr || '100', 10);
  const a1 = L.actor('org1', 'Admin'), a2 = L.actor('org2', 'Admin');
  const rep1 = a1.contract(cc, 'ReputationContract'), rep2 = a2.contract(cc, 'ReputationContract');
  console.log('InitConfig:', await L.initConfig(rep1));
  await L.installReferencePolicy(rep1);
  await L.mustSubmit(rep1, 'RegisterActor', ['bench-mfr-org1', 'manufacturer']);
  let ok = 0;
  for (let i = 0; i < n; i += 20) {
    const batch = [];
    for (let j = i; j < Math.min(n, i + 20); j++) batch.push(L.submit(rep2, 'RegisterActor', [`${prefix}${j}`, 'supplier']));
    for (const r of await Promise.all(batch)) { if (r.ok) ok++; else console.log('register failed:', r.error); }
  }
  console.log(`registered ${ok}/${n} pool actors ${prefix}0..${prefix}${n - 1}`);
  const chk = await L.evaluate(rep1, 'GetActor', [`${prefix}0`]);
  console.log('sample:', JSON.stringify(chk.value));
  L.close(); process.exit(ok === n ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(1); });

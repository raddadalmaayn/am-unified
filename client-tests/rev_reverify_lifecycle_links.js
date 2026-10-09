'use strict';
/**
 * rev_reverify_lifecycle_links.js — read-only re-walk of the August 2026
 * lifecycle-assertion run (Table 9) with the corrected link predicate.
 *
 * The original walk tested linkedRatings[].ratedActor, a field the Rating
 * objects returned by GetPartTrustReport do not carry (they carry actorId), so
 * its Link column could never be non-zero. Ledger state persists, so the
 * question can be answered for the same trials without re-running them: for
 * every rejected trial, does any link entry or linked rating name the trial's
 * rated actor? Two independent reads are used:
 *   1. GetPartTrustReport(asset).linkedRatings[].actorId
 *   2. GetLinkedRatingsForAsset(asset), which walks PROV_REP_LINK keys directly
 * Nothing is written to the ledger or to the original results directory.
 *
 * Usage: node rev_reverify_lifecycle_links.js <lifecycle_assertion.json> <out.json> [chaincode]
 */
const fs = require('fs');
const L = require('./rev_lib');

(async () => {
  const [src, outFile, cc = 'unified'] = process.argv.slice(2);
  const run = JSON.parse(fs.readFileSync(src, 'utf8'));
  const admin = L.actor('org1', 'Admin');
  const integ = admin.contract(cc, 'IntegrationContract');
  const out = { source: src, run_id: run.run_id, chaincode: cc, reverified_at: new Date().toISOString(),
                predicate: 'any linked rating with actorId === trial actor (two independent reads)',
                conditions: {} };
  for (const [name, c] of Object.entries(run.conditions)) {
    let viaReport = 0, viaLinks = 0, assetsFound = 0, linksSeen = 0;
    const detail = [];
    for (const t of c.trials) {
      const r = await L.evaluate(integ, 'GetPartTrustReport', [t.assetID]);
      const lr = r.ok ? (r.value.linkedRatings || []) : [];
      if (r.ok) assetsFound++;
      const a = lr.some((x) => x.actorId === t.actor);
      const g = await L.evaluate(integ, 'GetLinkedRatingsForAsset', [t.assetID]);
      const gl = g.ok && Array.isArray(g.value) ? g.value : [];
      linksSeen += gl.length;
      const b = gl.some((x) => x.actorId === t.actor);
      if (a) viaReport++;
      if (b) viaLinks++;
      if (a || b) detail.push({ assetID: t.assetID, actor: t.actor });
    }
    out.conditions[name] = { n: c.trials.length, assets_found: assetsFound,
      link_entries_seen_total: linksSeen,
      links_naming_rejected_actor_via_trust_report: viaReport,
      links_naming_rejected_actor_via_link_keys: viaLinks, detail };
    console.log(`${name}: n=${c.trials.length} assets=${assetsFound} linksSeen=${linksSeen} ` +
                `rejectedActorLinks report=${viaReport} keys=${viaLinks}`);
  }
  L.writeJSON(outFile, out);
  L.close(); process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });

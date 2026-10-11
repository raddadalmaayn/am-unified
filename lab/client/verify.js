'use strict';
/**
 * verify.js — after a run, check the ledger against the client's records.
 * For a random sample of client-acknowledged commits and for every client-side
 * failure (up to a cap), read the asset's provenance history and its
 * provenance-reputation links. An acknowledged commit must have its event and
 * its link, naming the same rating; a failed submission must have both or neither (never one without
 * the other).
 *
 * Usage: node verify.js <cc> <channel> <out.json> <sampleOk> <capFail> <txs.jsonl>...
 */
const fs = require('fs');
const L = require('./lab_lib');
(async () => {
  const [cc, channel, outFile, nOkS, capFailS, ...files] = process.argv.slice(2);
  const nOk = parseInt(nOkS, 10), capFail = parseInt(capFailS, 10);
  const ok = [], failed = [];
  for (const f of files) {
    for (const line of fs.readFileSync(f, 'utf8').split('\n')) {
      if (!line) continue;
      const r = JSON.parse(line);
      if (r.phase === 'not_sent') continue;
      (r.ok ? ok : failed).push(r.asset);
    }
  }
  const pick = (xs, n) => { const a = xs.slice(); for (let i = a.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [a[i], a[j]] = [a[j], a[i]]; } return a.slice(0, n); };
  const u = L.actor('org1', 'User1', channel);
  const prov = u.contract(cc, 'ProvenanceContract'), integ = u.contract(cc, 'IntegrationContract');
  const check = async (id) => {
    const h = await L.evaluate(prov, 'GetAssetHistory', [id]);
    const l = await L.evaluate(integ, 'GetLinksForAsset', [id]);
    const ev = h.ok && h.value && Array.isArray(h.value.events) ? h.value.events.length : 0;
    const ln = l.ok && Array.isArray(l.value) ? l.value.length : 0;
    const ratingLinked = ev === 1 && ln === 1 && h.value.events[0].linkedRatingID === l.value[0].ratingId;
    return { id, events: ev, links: ln, rating_matches_link: ratingLinked,
             err: (!h.ok && !/not found|does not exist/i.test(h.error)) ? h.error : undefined };
  };
  const res = { ok_total: ok.length, failed_total: failed.length, ok_sample: [], failed_checked: [] };
  for (const id of pick(ok, nOk)) res.ok_sample.push(await check(id));
  for (const id of pick(failed, capFail)) res.failed_checked.push(await check(id));
  const okBad = res.ok_sample.filter((r) => !(r.events === 1 && r.links === 1 && r.rating_matches_link));
  const failPartial = res.failed_checked.filter((r) => (r.events > 0) !== (r.links > 0));
  res.verdict = { ok_sampled: res.ok_sample.length, ok_missing_or_partial: okBad.length,
                  failed_checked: res.failed_checked.length,
                  failed_present_both: res.failed_checked.filter((r) => r.events > 0 && r.links > 0).length,
                  failed_absent_both: res.failed_checked.filter((r) => r.events === 0 && r.links === 0).length,
                  failed_partial: failPartial.length };
  L.writeJSON(outFile, res);
  console.log(JSON.stringify(res.verdict));
  L.close(); setTimeout(() => process.exit(0), 200);
})().catch((e) => { console.error(e); process.exit(1); });

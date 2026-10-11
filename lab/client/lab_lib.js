'use strict';
/**
 * lab_lib.js — client plumbing for the lab experiments on the four-desktop
 * network (amchannel and the scaling channels). Derived from
 * client-tests/rev_lib.js; differences: any number of organizations, the
 * cryptogen layout (~/fabric-network/peerOrganizations, signcert file names
 * vary), and the gateway endpoint, channel and organization count come from
 * the environment, so the same code runs against the single-host network for
 * a dry run.
 *
 * Environment:
 *   LAB_CRYPTO     directory holding peerOrganizations/ (default ~/fabric-network)
 *   LAB_GATEWAY    gateway peer endpoint (default localhost:7051)
 *   LAB_GW_ALIAS   TLS host name of that peer (default peer0.org1.example.com)
 *   LAB_CHANNEL    channel (default amchannel)
 *   LAB_NORGS      number of organizations org1..orgN (default 4)
 */
const { connect, signers } = require('@hyperledger/fabric-gateway');
const grpc = require('@grpc/grpc-js');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { TextDecoder } = require('util');

const dec = new TextDecoder();
const CRYPTO = process.env.LAB_CRYPTO || path.join(process.env.HOME, 'fabric-network');
const GATEWAY = process.env.LAB_GATEWAY || 'localhost:7051';
const GW_ALIAS = process.env.LAB_GW_ALIAS || 'peer0.org1.example.com';
const CHANNEL = process.env.LAB_CHANNEL || 'amchannel';
const NORGS = parseInt(process.env.LAB_NORGS || '4', 10);

const orgDir = (org) => path.join(CRYPTO, 'peerOrganizations', `${org}.example.com`);
const mspId = (org) => `Org${org.replace(/^org/, '')}MSP`;

function userDir(org, user) {
  return path.join(orgDir(org), 'users', `${user}@${org}.example.com`, 'msp');
}

function loadIdentity(org, user) {
  const sc = path.join(userDir(org, user), 'signcerts');
  const certPem = fs.readFileSync(path.join(sc, fs.readdirSync(sc).sort()[0]));
  const cert = new crypto.X509Certificate(certPem);
  const certPub = cert.publicKey.export({ type: 'spki', format: 'der' });
  const keyDir = path.join(userDir(org, user), 'keystore');
  for (const f of fs.readdirSync(keyDir).sort()) {
    try {
      const key = crypto.createPrivateKey(fs.readFileSync(path.join(keyDir, f)));
      if (crypto.createPublicKey(key).export({ type: 'spki', format: 'der' }).equals(certPub)) {
        const cn = /CN=([^,\n]+)/.exec(cert.subject)[1];
        return { identity: { mspId: mspId(org), credentials: certPem },
                 signer: signers.newPrivateKeySigner(key),
                 key: `${mspId(org)}/${cn}`, cn, org, user };
      }
    } catch { /* not a usable key */ }
  }
  throw new Error(`no key in ${keyDir} matches the signcert for ${user}@${org}`);
}

let sharedClient = null;
function grpcClient() {
  if (sharedClient) return sharedClient;
  const tls = fs.readFileSync(path.join(orgDir('org1'), 'peers', 'peer0.org1.example.com', 'tls', 'ca.crt'));
  sharedClient = new grpc.Client(GATEWAY, grpc.credentials.createSsl(tls), {
    'grpc.ssl_target_name_override': GW_ALIAS,
    'grpc.max_concurrent_streams': 10000,
  });
  return sharedClient;
}

/** A connected actor: identity plus contract accessors on LAB_CHANNEL (or `channel`). */
function actor(org, user, channel) {
  const id = loadIdentity(org, user);
  const gw = connect({
    client: grpcClient(), identity: id.identity, signer: id.signer,
    evaluateOptions: () => ({ deadline: Date.now() + 30000 }),
    endorseOptions: () => ({ deadline: Date.now() + 60000 }),
    submitOptions: () => ({ deadline: Date.now() + 60000 }),
    commitStatusOptions: () => ({ deadline: Date.now() + 120000 }),
  });
  const net = gw.getNetwork(channel || CHANNEL);
  return { ...id, gw, contract: (cc, name) => net.getContract(cc, name) };
}

function errText(e) {
  const details = (e && Array.isArray(e.details)) ? e.details.map((d) => d.message || '').join(' | ') : '';
  return `${(e && e.message) || String(e)} ${details}`.trim();
}

function errClass(e) {
  const t = errText(e);
  if (e && e.code === 11 || /MVCC_READ_CONFLICT/.test(t)) return 'MVCC_READ_CONFLICT';
  if (e && e.code === 12 || /PHANTOM_READ_CONFLICT/.test(t)) return 'PHANTOM_READ_CONFLICT';
  if (/ProposalResponsePayloads do not match|failed to assemble transaction/i.test(t)) return 'ENDORSE_MISMATCH';
  if (/DEADLINE_EXCEEDED|deadline exceeded/i.test(t)) return 'DEADLINE';
  if (/UNAVAILABLE|ECONNREFUSED|connection/i.test(t)) return 'UNAVAILABLE';
  if (/chaincode response 500|status: 500|failed to endorse|evaluate call to endorser returned error/i.test(t)) return 'CHAINCODE_REJECT';
  return 'OTHER';
}

/**
 * Submit and never throw. Returns phase timestamps (ms, monotonic, relative to
 * process start) so endorsement and ordering+commit can be separated.
 */
async function submitTimed(contract, fn, args) {
  const now = () => Number(process.hrtime.bigint()) / 1e6;
  const t0 = now();
  let phase = 'endorse', tEnd = null, tSub = null;
  try {
    const tx = await contract.newProposal(fn, { arguments: args.map(String) }).endorse();
    tEnd = now(); phase = 'submit';
    const commit = await tx.submit();
    tSub = now(); phase = 'commit';
    const status = await commit.getStatus();
    const t1 = now();
    const base = { t0, tEnd, tSub, t1, ms: t1 - t0, txId: tx.getTransactionId(), block: Number(status.blockNumber) };
    if (!status.successful) {
      const cls = status.code === 11 ? 'MVCC_READ_CONFLICT' : status.code === 12 ? 'PHANTOM_READ_CONFLICT' : `VALIDATION_${status.code}`;
      return { ok: false, cls, error: `validation code ${status.code}`, phase, ...base };
    }
    return { ok: true, result: dec.decode(tx.getResult()), phase: 'done', ...base };
  } catch (e) {
    const t1 = now();
    return { ok: false, cls: errClass(e), error: errText(e).slice(0, 400), phase, t0, tEnd, tSub, t1, ms: t1 - t0 };
  }
}

async function submit(contract, fn, args) { return submitTimed(contract, fn, args); }

async function evaluate(contract, fn, args) {
  try {
    const raw = dec.decode(await contract.evaluateTransaction(fn, ...args.map(String)));
    try { return { ok: true, value: JSON.parse(raw) }; } catch { return { ok: true, value: raw }; }
  } catch (e) { return { ok: false, error: errText(e).slice(0, 600) }; }
}

async function mustSubmit(contract, fn, args, what) {
  const r = await submit(contract, fn, args);
  if (!r.ok) throw new Error(`${what || fn} failed: ${r.error}`);
  return r;
}

/** The reference mapping policy of the revised manuscript (client-tests/rev_lib.js). */
const REFERENCE_POLICY = [
  { evt: 'MATERIAL_CERTIFICATION', rated: 'supplier',     dims: 'compliance',         subs: 'manufacturer,inspector' },
  { evt: 'PRINT_JOB',              rated: 'manufacturer', dims: 'quality',            subs: 'inspector' },
  { evt: 'INSPECTION',             rated: 'manufacturer', dims: 'quality',            subs: 'inspector,regulator' },
  { evt: 'POST_PROCESSING',        rated: 'manufacturer', dims: 'quality',            subs: 'inspector' },
  { evt: 'CERTIFICATION',          rated: 'supplier',     dims: 'quality,compliance', subs: 'regulator' },
  { evt: 'DELIVERY',               rated: 'logistics',    dims: 'delivery',           subs: 'customer,manufacturer' },
];

function writeJSON(file, obj) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(obj, null, 2));
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

module.exports = {
  actor, submit, submitTimed, evaluate, mustSubmit, REFERENCE_POLICY, errText, errClass,
  writeJSON, sleep, CHANNEL, NORGS, CRYPTO, GATEWAY, mspId,
  close: () => { if (sharedClient) { sharedClient.close(); sharedClient = null; } },
};

'use strict';
/**
 * rev_lib.js — shared plumbing for the Electronics revision experiments on the
 * single-host two-organization network (mychannel). Any Org1 or Org2 identity
 * can be loaded; every client connects through peer0.org1's gateway, which
 * collects endorsements from both organizations under the channel policy.
 */
const { connect, signers } = require('@hyperledger/fabric-gateway');
const grpc = require('@grpc/grpc-js');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { TextDecoder } = require('util');

const dec = new TextDecoder();
const TN = process.env.FABRIC_TEST_NETWORK ||
  path.join(process.env.HOME, 'AM', 'fabric-samples', 'test-network');
const CHANNEL = process.env.REV_CHANNEL || 'mychannel';
const ORGS = {
  org1: { mspId: 'Org1MSP', dir: 'org1.example.com' },
  org2: { mspId: 'Org2MSP', dir: 'org2.example.com' },
};

function userDir(org, user) {
  const o = ORGS[org];
  return path.join(TN, 'organizations', 'peerOrganizations', o.dir, 'users', `${user}@${o.dir}`, 'msp');
}

function loadIdentity(org, user) {
  const certPem = fs.readFileSync(path.join(userDir(org, user), 'signcerts', 'cert.pem'));
  const cert = new crypto.X509Certificate(certPem);
  const certPub = cert.publicKey.export({ type: 'spki', format: 'der' });
  const keyDir = path.join(userDir(org, user), 'keystore');
  for (const f of fs.readdirSync(keyDir).sort()) {
    try {
      const key = crypto.createPrivateKey(fs.readFileSync(path.join(keyDir, f)));
      if (crypto.createPublicKey(key).export({ type: 'spki', format: 'der' }).equals(certPub)) {
        const cn = /CN=([^,\n]+)/.exec(cert.subject)[1];
        return { identity: { mspId: ORGS[org].mspId, credentials: certPem },
                 signer: signers.newPrivateKeySigner(key),
                 key: `${ORGS[org].mspId}/${cn}`, cn, org, user };
      }
    } catch { /* not a usable key */ }
  }
  throw new Error(`no key in ${keyDir} matches the signcert for ${user}@${org}`);
}

let sharedClient = null;
function grpcClient() {
  if (sharedClient) return sharedClient;
  const tls = fs.readFileSync(path.join(TN, 'organizations', 'peerOrganizations', 'org1.example.com',
    'peers', 'peer0.org1.example.com', 'tls', 'ca.crt'));
  sharedClient = new grpc.Client('localhost:7051', grpc.credentials.createSsl(tls), {
    'grpc.ssl_target_name_override': 'peer0.org1.example.com',
  });
  return sharedClient;
}

/** A connected actor: identity plus contract accessors. */
function actor(org, user) {
  const id = loadIdentity(org, user);
  const gw = connect({
    client: grpcClient(), identity: id.identity, signer: id.signer,
    evaluateOptions: () => ({ deadline: Date.now() + 30000 }),
    endorseOptions: () => ({ deadline: Date.now() + 60000 }),
    submitOptions: () => ({ deadline: Date.now() + 60000 }),
    commitStatusOptions: () => ({ deadline: Date.now() + 120000 }),
  });
  const net = gw.getNetwork(CHANNEL);
  return { ...id, gw, contract: (cc, name) => net.getContract(cc, name) };
}

/** Flatten a gateway error into one message including chaincode details. */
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
  if (/chaincode response 500|status: 500|failed to endorse|evaluate call to endorser returned error/i.test(t)) return 'CHAINCODE_REJECT';
  return 'OTHER';
}

/** Submit and never throw: {ok, result, error, cls, ms, txId, phase}. */
async function submit(contract, fn, args) {
  const t0 = process.hrtime.bigint();
  let phase = 'endorse';
  try {
    const proposal = contract.newProposal(fn, { arguments: args.map(String) });
    const tx = await proposal.endorse();
    phase = 'submit';
    const commit = await tx.submit();
    phase = 'commit';
    const status = await commit.getStatus();
    const ms = Number(process.hrtime.bigint() - t0) / 1e6;
    if (!status.successful) {
      const cls = status.code === 11 ? 'MVCC_READ_CONFLICT' : status.code === 12 ? 'PHANTOM_READ_CONFLICT' : `VALIDATION_${status.code}`;
      return { ok: false, cls, error: `validation code ${status.code}`, ms, txId: tx.getTransactionId(), phase };
    }
    return { ok: true, result: dec.decode(tx.getResult()), ms, txId: tx.getTransactionId(), phase };
  } catch (e) {
    return { ok: false, cls: errClass(e), error: errText(e).slice(0, 600),
             ms: Number(process.hrtime.bigint() - t0) / 1e6, phase };
  }
}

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

/** Idempotent InitConfig: "already initialized" is success. */
async function initConfig(adminRep) {
  const r = await submit(adminRep, 'InitConfig', []);
  if (!r.ok && !/already initialized/.test(r.error)) throw new Error(`InitConfig: ${r.error}`);
  return r.ok ? 'initialized' : 'already initialized';
}

/**
 * The reference provenance-to-reputation mapping policy (revised Table 4):
 * every rating-producing event is submitted by a counterparty role.
 */
const REFERENCE_POLICY = [
  { evt: 'MATERIAL_CERTIFICATION', rated: 'supplier',     dims: 'compliance',         subs: 'manufacturer,inspector' },
  { evt: 'PRINT_JOB',              rated: 'manufacturer', dims: 'quality',            subs: 'inspector' },
  { evt: 'INSPECTION',             rated: 'manufacturer', dims: 'quality',            subs: 'inspector,regulator' },
  { evt: 'POST_PROCESSING',        rated: 'manufacturer', dims: 'quality',            subs: 'inspector' },
  { evt: 'CERTIFICATION',          rated: 'supplier',     dims: 'quality,compliance', subs: 'regulator' },
  { evt: 'DELIVERY',               rated: 'logistics',    dims: 'delivery',           subs: 'customer,manufacturer' },
];

async function installReferencePolicy(adminRep) {
  for (const r of REFERENCE_POLICY) {
    await mustSubmit(adminRep, 'SetMappingRule', [r.evt, r.rated, r.dims, r.subs], `rule ${r.evt}`);
  }
}

function writeJSON(file, obj) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(obj, null, 2));
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

module.exports = {
  actor, submit, evaluate, mustSubmit, initConfig, installReferencePolicy,
  REFERENCE_POLICY, errText, errClass, writeJSON, sleep, CHANNEL, TN,
  close: () => { if (sharedClient) sharedClient.close(); },
};

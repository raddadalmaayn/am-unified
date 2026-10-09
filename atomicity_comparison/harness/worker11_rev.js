'use strict';
/*
 * worker11_rev.js — one bridge operation for the revision fault-injection runs
 * (2026-10). Identical to worker11.js except that the target chaincode is
 * selectable (CC_INTEG: "unified11" for the revised unified binary, "icprov"
 * for the InvokeChaincode arrangement), so both atomic arrangements are driven
 * by the same marker-instrumented code path.
 *
 * Markers (fsync'd): START, ENDORSE_DONE|<txID>, SUBMIT_RETURNED|<txID>,
 * COMMIT_RESOLVED|<code>, DONE, ERROR|<msg>
 * Env: OP_ID, RATED_ACTOR, DIMENSION, VALUE, EVENT_TYPE, PROGRESS_FILE, CC_INTEG
 */
const fs = require('fs');
const { newGrpcConnection, gatewayFor, channelName } = require('./lib');

const OP_ID = process.env.OP_ID;
const RATED = process.env.RATED_ACTOR;
const DIM   = process.env.DIMENSION || 'quality';
const VALUE = process.env.VALUE || '0.9';
const EVT   = process.env.EVENT_TYPE || 'MATERIAL_CERTIFICATION';
const PROG  = process.env.PROGRESS_FILE;
const CC    = process.env.CC_INTEG;

const fd = fs.openSync(PROG, 'a');
function mark(m, detail = '') {
  fs.writeSync(fd, `${Date.now()}|${m}|${detail}\n`);
  fs.fsyncSync(fd);
}

async function main() {
  const client = newGrpcConnection();
  const gw = gatewayFor(client, 'Admin');
  const integ = gw.getNetwork(channelName).getContract(CC, 'IntegrationContract');
  mark('START', OP_ID);
  const proposal = integ.newProposal('RecordProvenanceWithReputation', {
    arguments: [OP_ID, EVT, `hash-${OP_ID}`, RATED, VALUE, DIM, OP_ID],
  });
  const transaction = await proposal.endorse();
  const txId = transaction.getTransactionId();
  mark('ENDORSE_DONE', txId);
  const commit = await transaction.submit();
  mark('SUBMIT_RETURNED', txId);
  const status = await commit.getStatus();
  mark('COMMIT_RESOLVED', `${status.code}:${status.successful}`);
  mark('DONE', txId);
  gw.close();
  client.close();
}
main().then(() => process.exit(0)).catch((e) => {
  mark('ERROR', (e.message || String(e)).slice(0, 180).replace(/\n/g, ' '));
  process.exit(2);
});

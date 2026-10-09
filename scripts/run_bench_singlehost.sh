#!/bin/bash
# run_bench_singlehost.sh — one bench.js invocation on the single-host network.
# Usage: run_bench_singlehost.sh <CC> <REP_CC> <EXPECTED_SHA256> <OUT_ROOT> <CONDITIONS> [bench.js args...]
# Captures an environment snapshot first; bench.js verifies the deployed binary
# digest against EXPECTED_SHA256 before measuring.
set -euo pipefail
CC=$1; REPCC=$2; SHA=$3; OUT=$4; CONDS=$5; shift 5
REPO="$(cd "$(dirname "$0")/.." && pwd)"
FS=${FABRIC_SAMPLES:-$HOME/AM/fabric-samples}
mkdir -p "$OUT"
ENVF="$OUT/env_$(date -u +%Y%m%dT%H%M%SZ).json"
EXTRA=""; [ "$REPCC" != "$CC" ] && EXTRA="$REPCC"
CC_NAME="$CC" CC_EXTRA="$EXTRA" bash "$REPO/client-tests/collect_env_singlehost.sh" "$ENVF"
cd "$HOME"
BENCH_CHANNEL=mychannel BENCH_CC_NAME="$CC" BENCH_REP_CC_NAME="$REPCC" BENCH_MSPID=Org1MSP \
BENCH_CRYPTO_BASE="$FS/test-network/organizations/peerOrganizations/org1.example.com" \
BENCH_NODES='{"L1":"L1"}' BENCH_ORGS=org1,org2 \
BENCH_FABINFO="$REPO/client-tests/fabinfo_singlehost.sh" BENCH_CC_SHA256="$SHA" \
BENCH_PE_SH="$REPO/scripts/pe_singlehost.sh" \
node "$REPO/client-tests/bench.js" --env-file="$ENVF" --out="$OUT" --conditions="$CONDS" "$@"

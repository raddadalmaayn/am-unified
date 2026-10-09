#!/bin/bash
# rev_experiments.sh — Electronics revision experiments after the benchmark
# session (single-host network only). Steps run strictly one after another.
# Usage: rev_experiments.sh <results_root> [step ...]
#   steps: deploy lca reverify gate security lifecycle burst storage fi   (default: all)
set -uo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
RES=${1:?usage: rev_experiments.sh <results_root> [steps]}; shift
STEPS=${*:-"deploy lca reverify gate security lifecycle burst storage fi"}
CT="$REPO/client-tests"
export FABRIC_CRYPTO_PATH="$HOME/AM/fabric-samples/test-network/organizations/peerOrganizations/org1.example.com"
export NODE_PATH="$CT/node_modules"
ts() { date -u +%FT%TZ; }
run() { echo "=== $(ts) $*"; }

for s in $STEPS; do case $s in
deploy)
  run deploy life11 burst11
  "$REPO/scripts/deploy_ccaas_singlehost.sh" life11 9997 - 1 > "$RES/deploy/deploy_life11.log" 2>&1; echo "rc=$?"
  "$REPO/scripts/deploy_ccaas_singlehost.sh" burst11 9998 - 1 > "$RES/deploy/deploy_burst11.log" 2>&1; echo "rc=$?"
  ;;
lca)
  run "lifecycle assertion (Table 9) + stage-name bypass, v1.1 and v1.0"
  mkdir -p "$RES/lca"
  ( cd "$CT" && node -e "
    const L=require('./rev_lib');(async()=>{const a=L.actor('org1','Admin');
    const r=a.contract('unified11','ReputationContract');
    console.log(await L.initConfig(r));
    console.log((await L.submit(r,'SetMappingEnforcement',['false'])).ok);
    console.log((await L.submit(r,'AddStake',['20000'])).ok); L.close();process.exit(0)})()" )
  ( cd "$CT" && LCA_CC=unified11 LCA_LABEL=v1.1 LCA_BYPASS=1 node lifecycle_assertion_test.js "$RES/lca/v11" 100 ) > "$RES/lca/v11.log" 2>&1; echo "rc=$?"
  ( cd "$CT" && LCA_CC=unified LCA_LABEL=v1.0 LCA_BYPASS=1 node lifecycle_assertion_test.js "$RES/lca/v10" 100 ) > "$RES/lca/v10.log" 2>&1; echo "rc=$?"
  ;;
reverify)
  run "read-only re-walk of the August Table 9 run with the corrected link predicate"
  ( cd "$CT" && node rev_reverify_lifecycle_links.js "$REPO/results/phase13-lifecycle-20260813T032245Z/lifecycle_assertion.json" "$RES/lca/august_link_reverify.json" unified ) > "$RES/lca/august_link_reverify.log" 2>&1; echo "rc=$?"
  ;;
gate)
  run "gate pass/reject"
  ( cd "$CT" && node rev_gate_test.js scen11 "$RES/gate/gate_test.json" ) > "$RES/gate.log" 2>&1; echo "rc=$?"
  ;;
security)
  run "identity and mapping-policy security tests"
  ( cd "$CT" && node rev_security_tests.js unified unified11 scen11 "$RES/security/security_tests.json" ) > "$RES/security.log" 2>&1; echo "rc=$?"
  ;;
lifecycle)
  run "lifecycle scenario"
  ( cd "$CT" && node rev_lifecycle_scenario.js life11 "$RES/lifecycle/lifecycle_scenario.json" ) > "$RES/lifecycle.log" 2>&1; echo "rc=$?"
  ;;
burst)
  run "hot-key burst"
  ( cd "$CT" && node rev_hotkey_burst.js burst11 "$RES/burst/hotkey_burst.json" 30 3 ) > "$RES/burst.log" 2>&1; echo "rc=$?"
  ;;
storage)
  run "storage footprint, v1.0 and v1.1, on bench-run assets of identical shape"
  mkdir -p "$RES/storage"
  for arm in "unified v10_unified_W1" "unified11 v11_unified_W1"; do
    set -- $arm
    SEEDS=$(head -40 "$RES/bench/$2/C/run1/txs.jsonl" | python3 -c "import sys,json;print(' '.join(json.loads(l)['target_key'] for l in sys.stdin if json.loads(l)['status']=='COMMITTED'))")
    ( cd "$CT" && MS_CC=$1 NODE_PATH="$CT/node_modules" node measure_storage.js "$RES/storage/$1" $SEEDS ) > "$RES/storage/$1.log" 2>&1; echo "rc=$? ($1)"
  done
  ;;
fi)
  run "fault injection, v1.1 unified and InvokeChaincode"
  export ATOMICITY_LOGS_DIR="$RES/fault_injection"; mkdir -p "$ATOMICITY_LOGS_DIR"
  H="$REPO/atomicity_comparison/harness"
  for arm in "unified11 unified11" "icprov icrep"; do
    set -- $arm
    node "$H/run11_rev.js" --cc=$1 --rep=$2 --policy=none --n=200 --label=REV_${1}_calib >> "$RES/fault_injection/fi.log" 2>&1
    CAL=$(ls -dt "$ATOMICITY_LOGS_DIR"/run_REV_${1}_calib_* | head -1)
    node "$H/run11_rev.js" --cc=$1 --rep=$2 --policy=postsubmit --n=500 --label=REV_${1}_postsubmit >> "$RES/fault_injection/fi.log" 2>&1
    node "$H/run11_rev.js" --cc=$1 --rep=$2 --policy=random --n=500 --calib="$CAL" --label=REV_${1}_random >> "$RES/fault_injection/fi.log" 2>&1
  done
  echo "rc=$?"
  ;;
esac; done
echo "=== $(ts) EXPERIMENTS_DONE"

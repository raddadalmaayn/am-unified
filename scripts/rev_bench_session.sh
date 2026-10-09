#!/bin/bash
# rev_bench_session.sh — Electronics revision benchmark session, single-host.
# Interleaves, per round r = 1..3, nine single-run invocations so that every
# arm sees the same ledger state and the same session conditions:
#   v1.0 unified  C (W=1)          — invariance baseline (submitted binary)
#   v1.1 unified  C (W=1)          — invariance + InvokeChaincode comparison
#   v1.1 icprov   C (W=1)          — InvokeChaincode arrangement
#   v1.1 unified  K (W=1)          — mapping policy enforced
#   v1.0 unified  G (W=100)
#   v1.1 unified  G (W=100)
#   v1.1 icprov   G (W=100)
#   v1.1 unified  G (W=20)
#   v1.1 icprov   G (W=20)
# with a 60 s cooldown between invocations.
set -uo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
RES=${1:?usage: rev_bench_session.sh <results_root>}/bench
RUN="$REPO/scripts/run_bench_singlehost.sh"
SHA10=$(sha256sum "$REPO/build/unified_ccaas" | cut -d' ' -f1)
SHA11=$(cut -d' ' -f1 "$REPO/build/rev/unified11/unified11_ccaas.sha256")
SHAIC=$(cut -d' ' -f1 "$REPO/build/rev/icprov/icprov_ccaas.sha256")
K11='{"Admin":"Org1MSP/org1admin","User1":"Org1MSP/user1"}'
COOL=${COOLDOWN_S:-60}
step() {  # name, then run_bench_singlehost args
  local name=$1; shift
  echo "=== $(date -u +%FT%TZ) $name"
  "$RUN" "$@" >> "$RES/logs/$name.log" 2>&1; echo "    rc=$? ($name)"
  sleep "$COOL"
}
mkdir -p "$RES/logs"
for r in 1 2 3; do
  step "r${r}_v10_unified_C"    unified   unified   "$SHA10" "$RES/v10_unified_W1"   C --runs=1 --first-run=$r --cooldown=0
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_unified_C"  unified11 unified11 "$SHA11" "$RES/v11_unified_W1" C --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_icprov_C"   icprov    icrep     "$SHAIC" "$RES/v11_icprov_W1"  C --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
  BENCH_IDENTITY_KEYS="$K11" BENCH_ACTOR_POOL=pool-sup-:100 step "r${r}_v11_unified_K" unified11 unified11 "$SHA11" "$RES/v11_unified_W1" K --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=on
  step "r${r}_v10_unified_G100" unified   unified   "$SHA10" "$RES/v10_unified_W100" G --W=100 --runs=1 --first-run=$r --cooldown=0
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_unified_G100" unified11 unified11 "$SHA11" "$RES/v11_unified_W100" G --W=100 --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_icprov_G100"  icprov    icrep     "$SHAIC" "$RES/v11_icprov_W100"  G --W=100 --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_unified_G20"  unified11 unified11 "$SHA11" "$RES/v11_unified_W20"  G --W=20 --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
  BENCH_IDENTITY_KEYS="$K11" step "r${r}_v11_icprov_G20"   icprov    icrep     "$SHAIC" "$RES/v11_icprov_W20"   G --W=20 --runs=1 --first-run=$r --cooldown=0 --mapping-enforcement=off
done
echo "=== $(date -u +%FT%TZ) SESSION_DONE"

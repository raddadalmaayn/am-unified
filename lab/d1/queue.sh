#!/bin/bash
# queue.sh — the unattended experiment queue, run on D1 after the laptop has
# left. Nothing here needs SSH to the other desktops: the client, the gateway
# (peer0.org1) and the peer CLI with every organization's admin MSP are on D1.
#
#   E0  same-day control: April v1.0 vs v1.1, closed loop W=1 and W=20, twice
#   E1  open-loop sweep on amchannel, REPS ascending sweeps, each stopped after
#       two consecutive saturated steps (criteria in client/sweepcheck.py)
#   E4  organization scaling, if scale/up.sh left ~/lab/scale/READY: for each
#       channel listed there and amchannel, closed loop W=1 and W=20 and one
#       open-loop sweep
#   E3  soak on amchannel at SOAK_FRACTION of the E1 capacity for SOAK_H hours,
#       in one-hour segments, with the ledger sampler running
#   V   ledger verification: equal heights and hashes on every peer, and the
#       client's records checked against the ledger (client/verify.js)
#
# Usage on D1: nohup setsid bash ~/lab/d1/queue.sh > ~/lab/results/queue.log 2>&1 &
# Abort cleanly: touch ~/lab/STOP (checked between steps)
set -u
L=${LAB_HOME:-$HOME/lab}; R=${LAB_RESULTS:-$L/results}; C=${LABC:-$L/client}
CC=${LAB_CC:-unified11}; POOL=${LAB_POOL:-lab-sup-:3000}; MAIN_CH=${MAIN_CH:-amchannel}
SEG_S=${SEG_S:-3600}
REPS=${REPS:-3}
RATES=${RATES:-"2 4 6 8 10 12 14 16 18 20 25"}
STEP_S=${STEP_S:-150}; WARM_S=${WARM_S:-30}; COOL_S=${COOL_S:-20}
SOAK_H=${SOAK_H:-12}; SOAK_FRACTION=${SOAK_FRACTION:-0.6}; SOAK_RATE=${SOAK_RATE:-}
mkdir -p "$R"
log() { echo "[$(date -u +%FT%TZ)] $*" | tee -a "$R/progress.txt"; }
stop() { [ -f "$L/STOP" ] && { log "STOP file found, ending"; exit 0; }; }
export LAB_CRYPTO=${LAB_CRYPTO:-$HOME/fabric-network} LAB_GATEWAY=${LAB_GATEWAY:-localhost:7051}
cd "$C"

sweep() {   # sweep DIR CHANNEL SEED [RATES...]
  local dir=$1 ch=$2 seed=$3; shift 3
  local sat=0
  for r in "$@"; do
    stop
    log "sweep $dir rate $r"
    bash ${LAB_D1:-$L/d1}/step.sh "$dir/r$(printf %04d "$r")" "$r" "$STEP_S" "$WARM_S" "$CC" "$POOL" "$ch" "$seed" | tee -a "$R/progress.txt"
    sleep "$COOL_S"
    if python3 sweepcheck.py saturated "$dir/r$(printf %04d "$r")"; then sat=$((sat+1)); else sat=0; fi
    [ $sat -ge 2 ] && { log "sweep $dir: two saturated steps, stopping at $r"; break; }
  done
}

closed() {  # closed DIR CHANNEL WORKERS COUNT [CC POOL]
  stop
  log "closed $1 W=$3 n=$4 cc=${5:-$CC}"
  timeout 3600 node load.js --mode closed --workers "$3" --count "$4" --cc "${5:-$CC}" --pool "${6:-$POOL}" --channel "$2" \
    --out "$1" --label "$(basename "$1")-$(date +%s)" | tee -a "$R/progress.txt"
  sleep "$COOL_S"
}

log "queue start on $(hostname); reps=$REPS rates=[$RATES] step=${STEP_S}s soak=${SOAK_H}h"
peer_heights() { for n in 1 2 3 4; do (source $L/d1/pe.sh $n >/dev/null 2>&1; echo "org$n $(timeout 20 peer channel getinfo -c amchannel 2>/dev/null | tail -1)"); done; }
peer_heights >> "$R/heights_start.txt"

# ── E0: same-day control. The April v1.0 namespace (unified, untouched) and
# v1.1 (unified11) alternately, closed loop, on the same network state. v1.0
# rates fresh, unregistered actor labels, which it accepts.
for rep in 1 2; do
  closed "$R/E0_control/rep$rep/v10_w1"  "$MAIN_CH" 1 150 unified "v10ctl-r$rep-:3000"
  closed "$R/E0_control/rep$rep/v11_w1"  "$MAIN_CH" 1 150
  closed "$R/E0_control/rep$rep/v10_w20" "$MAIN_CH" 20 1000 unified "v10ctl-r$rep-:3000"
  closed "$R/E0_control/rep$rep/v11_w20" "$MAIN_CH" 20 1000
done

# ── E1 ─────────────────────────────────────────────────────────────────────
for rep in $(seq 1 "$REPS"); do
  sweep "$R/E1_openloop/rep$rep" "$MAIN_CH" "$rep" $RATES
done
CAP=$(python3 sweepcheck.py capacity "$R"/E1_openloop/rep*)
log "E1 capacity (median of reps, sustained criterion): $CAP tx/s"
echo "$CAP" > "$R/E1_openloop/capacity.txt"

# ── E4 ─────────────────────────────────────────────────────────────────────
if [ -f "$L/scale/READY" ]; then
  for ch in "$MAIN_CH" $(cat "$L/scale/READY"); do
    closed "$R/E4_scale/$ch/closed_w1" "$ch" 1 200
    closed "$R/E4_scale/$ch/closed_w20" "$ch" 20 1500
    sweep "$R/E4_scale/$ch/open" "$ch" 7 2 4 6 8 10 12 14 16 20
  done
else
  log "E4 skipped: no ~/lab/scale/READY"
fi

# ── E3 ─────────────────────────────────────────────────────────────────────
if [ -z "$SOAK_RATE" ]; then
  SOAK_RATE=$(python3 -c "c=float('$CAP' or 0); print(max(5, round(c*$SOAK_FRACTION)) if c>0 else 15)")
fi
FREE=$(df -m "$HOME" | awk 'NR==2{print $4}')
log "E3 soak: ${SOAK_RATE} tx/s for ${SOAK_H} h (free on D1: ${FREE} MB)"
nohup bash $L/d1/ledger_sampler.sh $((SOAK_H+1)) 60 amchannel:1,2,3,4 > /dev/null 2>&1 &
SAMPLER=$!
for h in $(seq 1 "$SOAK_H"); do
  stop
  W=0; [ "$h" -eq 1 ] && W=60
  log "soak segment $h/$SOAK_H"
  bash ${LAB_D1:-$L/d1}/step.sh "$R/E3_soak/seg$(printf %02d "$h")" "$SOAK_RATE" "$SEG_S" "$W" "$CC" "$POOL" "$MAIN_CH" $((50+h)) | tee -a "$R/progress.txt"
done
kill "$SAMPLER" 2>/dev/null

# ── V ──────────────────────────────────────────────────────────────────────
sleep 30
peer_heights >> "$R/heights_end.txt"
log "heights at end:"; cat "$R/heights_end.txt" | tee -a "$R/progress.txt"
timeout 3600 node verify.js "$CC" "$MAIN_CH" "$R/verify_soak.json" 2000 5000 "$R"/E3_soak/seg*/p*/txs.jsonl | tee -a "$R/progress.txt"
timeout 3600 node verify.js "$CC" "$MAIN_CH" "$R/verify_E1.json" 1000 5000 "$R"/E1_openloop/rep*/r*/p*/txs.jsonl | tee -a "$R/progress.txt"
log "QUEUE_DONE"

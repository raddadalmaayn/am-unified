#!/bin/bash
# e2b_netem.sh — second part of E2 (the first part, e2_netem_sweep.sh, ran the
# 0/10/25 ms closed-loop points and saturated 15 tx/s open-loop steps). For
# every delay: an open-loop step at 6 tx/s, half of the observed capacity;
# for 50 and 100 ms also closed loop W=1 (100 tx) and W=20 (600 tx).
# Spec: DELAY:o (open only) or DELAY:wo (closed and open). Delay always cleared on exit.
set -uo pipefail
source "$(dirname "$0")/common.sh"
SPECS=${SPECS:-"0:o 10:o 25:o 50:wo 100:wo"}
CC=unified11; POOL=lab-sup-:3000
trap 'bash "$LAB/netem.sh" clear; bash "$LAB/netem.sh" show' EXIT
for spec in $SPECS; do
  d=${spec%%:*}; what=${spec##*:}
  if [ "$d" = 0 ]; then bash "$LAB/netem.sh" clear; else bash "$LAB/netem.sh" apply "$d"; fi
  sleep 5
  D=results/E2_netem/d$(printf %03d "$d")
  on "$D1_HOST" "mkdir -p ~/lab/$D"
  { bash "$LAB/netem.sh" show; bash "$LAB/netem.sh" rtt; } | on "$D1_HOST" "cat > ~/lab/$D/netem_state_e2b.txt"
  if [ "$what" = wo ]; then
    on "$D1_HOST" "cd ~/lab/client && export LAB_CRYPTO=\$HOME/fabric-network && \
      node load.js --mode closed --workers 1 --count 100 --cc $CC --pool $POOL --channel amchannel --out ~/lab/$D/closed_w1 --label e2b-d${d}-w1-\$(date +%s) && sleep 10 && \
      node load.js --mode closed --workers 20 --count 600 --cc $CC --pool $POOL --channel amchannel --out ~/lab/$D/closed_w20 --label e2b-d${d}-w20-\$(date +%s) && sleep 10"
  fi
  on "$D1_HOST" "cd ~/lab/client && export LAB_CRYPTO=\$HOME/fabric-network && bash ~/lab/d1/step.sh ~/lab/$D/open6 6 90 15 $CC $POOL amchannel $((300+d)) && sleep 10"
done
echo E2B_DONE

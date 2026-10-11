#!/bin/bash
# e2_netem_sweep.sh — E2, run from the laptop while it is on the lab network.
# For each added one-way delay (ms per desktop egress, so the added RTT between
# desktops is twice that): apply netem on all four desktops, record the
# measured RTTs, then on D1 run closed-loop W=1 (150 tx) and W=20 (1000 tx) and
# a 90 s open-loop step at 15 tx/s. The delay is always removed on exit.
set -uo pipefail
source "$(dirname "$0")/common.sh"
DELAYS=${DELAYS:-"0 10 25 50 100"}
CC=unified11; POOL=lab-sup-:3000
trap 'bash "$LAB/netem.sh" clear; bash "$LAB/netem.sh" show' EXIT
for d in $DELAYS; do
  if [ "$d" = 0 ]; then bash "$LAB/netem.sh" clear; else bash "$LAB/netem.sh" apply "$d"; fi
  sleep 5
  D=results/E2_netem/d$(printf %03d "$d")
  on "$D1_HOST" "mkdir -p ~/lab/$D"
  { bash "$LAB/netem.sh" show; bash "$LAB/netem.sh" rtt; } | tee /dev/stderr | on "$D1_HOST" "cat > ~/lab/$D/netem_state.txt"
  on "$D1_HOST" "cd ~/lab/client && export LAB_CRYPTO=\$HOME/fabric-network && \
    node load.js --mode closed --workers 1 --count 150 --cc $CC --pool $POOL --channel amchannel --out ~/lab/$D/closed_w1 --label e2d${d}w1-\$(date +%s) && sleep 10 && \
    node load.js --mode closed --workers 20 --count 1000 --cc $CC --pool $POOL --channel amchannel --out ~/lab/$D/closed_w20 --label e2d${d}w20-\$(date +%s) && sleep 10 && \
    bash ~/lab/d1/step.sh ~/lab/$D/open15 15 90 15 $CC $POOL amchannel $((200+d)) && sleep 10"
done
echo "E2 done"

#!/bin/bash
# collect.sh — on the laptop after the unattended run: copy D1's results and
# every desktop's samples into lab/collected-<date>/, with container states
# and the last peer and orderer log lines. Changes nothing on the desktops.
set -uo pipefail
source "$(dirname "$0")/common.sh"
OUT="$LAB/collected-$(date +%Y%m%dT%H%M%S)"; mkdir -p "$OUT"
rsync -a -e "ssh ${SSHO[*]}" "$LAB_USER@$D1_HOST:lab/results/" "$OUT/D1_results/"
for i in 0 1 2 3; do
  h=${HOSTS[$i]}; n=D$((i+1))
  rsync -a -e "ssh ${SSHO[*]}" "$LAB_USER@$h:lab/samples/" "$OUT/samples_$n/" 2>/dev/null
  on "$h" "sudo -n docker ps -a --format '{{.Names}}\t{{.Status}}\t{{.Image}}'" > "$OUT/containers_$n.txt"
  for c in $(on "$h" "sudo -n docker ps --format '{{.Names}}'" | grep -E '^(peer|orderer)'); do
    on "$h" "sudo -n docker logs --tail 300 $c 2>&1" > "$OUT/log_${n}_$c.txt"
  done
done
du -sh "$OUT"; tail -20 "$OUT/D1_results/progress.txt"

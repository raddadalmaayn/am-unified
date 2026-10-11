#!/bin/bash
# start_unattended.sh — the last thing run from the laptop before it leaves:
# refuse to start if any desktop still has a netem qdisc, start the host
# samplers on all four desktops (HOURS, default 22), start queue.sh on D1
# detached from the SSH session, and show its first progress lines.
# Extra arguments are passed to queue.sh as environment, e.g. SOAK_H=12.
set -euo pipefail
source "$(dirname "$0")/common.sh"
HOURS=${HOURS:-22}
if bash "$LAB/netem.sh" show | grep -q netem; then echo "netem still active; run netem.sh clear first"; exit 1; fi
for i in 0 1 2 3; do
  h=${HOSTS[$i]}
  on "$h" "mkdir -p ~/lab"; scp "${SSHO[@]}" -q "$LAB/hosts/host_sampler.sh" "$LAB_USER@$h:lab/host_sampler.sh"
  on "$h" "nohup setsid bash ~/lab/host_sampler.sh $HOURS 60 > /dev/null 2>&1 < /dev/null & sleep 1; cat ~/lab/samples/\$(hostname)/sampler.pid"
  echo "sampler started on D$((i+1))"
done
ENVS="$*"
on "$D1_HOST" "mkdir -p ~/lab/results && cd ~/lab && rm -f STOP && $ENVS nohup setsid bash ~/lab/d1/queue.sh > ~/lab/results/queue.log 2>&1 < /dev/null & echo queue started"
sleep 200
on "$D1_HOST" "tail -5 ~/lab/results/progress.txt; ls ~/lab/results/E1_openloop/rep1/ 2>/dev/null; pgrep -fa 'node load.js' | head -3"

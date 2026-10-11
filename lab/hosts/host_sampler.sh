#!/bin/bash
# host_sampler.sh — runs on every desktop for the unattended period. Every
# INTERVAL seconds it appends host load, memory and per-container CPU/memory,
# and every 10th sample the size of the Fabric data directories and the free
# disk space. Stops by itself after HOURS hours.
# Usage: nohup setsid bash host_sampler.sh HOURS [INTERVAL] >/dev/null 2>&1 &
HOURS=${1:-22}; INTERVAL=${2:-60}
OUT=$HOME/lab/samples/$(hostname); mkdir -p "$OUT"
END=$(( $(date +%s) + HOURS*3600 )); i=0
echo "$$" > "$OUT/sampler.pid"
while [ "$(date +%s)" -lt "$END" ]; do
  T=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  echo -e "$T\t$(cut -d' ' -f1-3 /proc/loadavg)\t$(free -m | awk 'NR==2{print $3"\t"$7}')" >> "$OUT/host.tsv"
  sudo -n docker stats --no-stream --format "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}\t{{.BlockIO}}" 2>/dev/null \
    | sed "s/^/$T\t/" >> "$OUT/docker.tsv"
  if [ $((i % 10)) -eq 0 ]; then
    for d in $HOME/fabric-network/peer0-*-data $HOME/fabric-network/orderer-data $HOME/lab/scale/data/*; do
      [ -d "$d" ] && echo -e "$T\t$(sudo -n du -sm "$d" 2>/dev/null | cut -f1)\t$d" >> "$OUT/disk.tsv"
    done
    echo -e "$T\tfree_home_mb\t$(df -m "$HOME" | awk 'NR==2{print $4}')" >> "$OUT/disk.tsv"
    sudo -n docker ps -a --format "{{.Names}}\t{{.Status}}" | sed "s/^/$T\t/" >> "$OUT/containers.tsv"
  fi
  i=$((i+1)); sleep "$INTERVAL"
done
echo "$(date -u +%FT%TZ) sampler finished" >> "$OUT/host.tsv.done"

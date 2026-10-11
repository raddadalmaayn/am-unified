#!/bin/bash
# ledger_sampler.sh — on D1: every INTERVAL seconds, the block height and
# current block hash reported by each organization's peer for each channel.
# Usage: ledger_sampler.sh HOURS INTERVAL CHANNEL:N1,N2,... [CHANNEL:...]
HOURS=$1; INTERVAL=$2; shift 2
OUT=$HOME/lab/results/ledger; mkdir -p "$OUT"
END=$(( $(date +%s) + HOURS*3600 ))
while [ "$(date +%s)" -lt "$END" ]; do
  for spec in "$@"; do
    ch=${spec%%:*}; orgs=${spec#*:}
    for n in ${orgs//,/ }; do
      ( source $HOME/lab/d1/pe.sh "$n" >/dev/null 2>&1
        info=$(timeout 20 peer channel getinfo -c "$ch" 2>/dev/null | sed -n 's/^Blockchain info: //p')
        echo -e "$(date -u +%FT%TZ)\t$ch\torg$n\t${info:-ERROR}" >> "$OUT/$ch.tsv" ) &
    done
  done
  wait; sleep "$INTERVAL"
done

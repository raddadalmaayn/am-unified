#!/bin/bash
# netem.sh — emulate wide-area latency between the desktops by delaying every
# packet leaving each desktop's LAN interface by MS milliseconds (tc netem), so
# any two desktops see MS*2 ms of added round-trip time. Loopback traffic
# (client to its gateway on D1, peer to its local chaincode server) is not
# delayed: in a real deployment those stay inside one organization's site.
# Usage: netem.sh apply MS | clear | show | rtt
source "$(dirname "$0")/common.sh"
cmd=$1; ms=${2:-0}
for i in 0 1 2 3; do
  h=${HOSTS[$i]}; ifc=${IFS_[$i]}
  case $cmd in
    apply) on "$h" "sudo -n tc qdisc replace dev $ifc root netem delay ${ms}ms limit 100000" ;;
    clear) on "$h" "sudo -n tc qdisc del dev $ifc root 2>/dev/null; true" ;;
    show)  echo "D$((i+1)) $(on "$h" "tc qdisc show dev $ifc | head -1")" ;;
    rtt)   [ $i -eq 0 ] && for j in 1 2 3; do
             echo "D1->D$((j+1)) $(on "$D1_HOST" "ping -c 10 -i 0.2 -q ${HOSTS[$j]} | tail -1")"; done ;;
  esac
done

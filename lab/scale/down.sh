#!/bin/bash
# down.sh — on the laptop, after results are collected: remove the Org5-Org12
# peers and their data, and the orderer's copies of scale8 and scale12. The
# April network and amchannel (including the unified11 namespace) are kept.
set -uo pipefail
LABD="$(cd "$(dirname "$0")/.." && pwd)"; source "$LABD/common.sh"
for n in 5 6 7 8 9 10 11 12; do
  h=${HOSTS[$(( (n-5) % 4 ))]}
  on "$h" "sudo -n docker rm -f peer0.org$n.example.com >/dev/null 2>&1 && echo removed peer0.org$n"
done
on "$D1_HOST" "source ~/lab/d1/pe.sh 1 >/dev/null; A=\$HOME/fabric-network/ordererOrganizations/example.com/users/Admin@example.com/tls; \
  for ch in scale8 scale12; do for o in orderer orderer2 orderer3; do osnadmin channel remove --channelID \$ch -o \$o.example.com:7053 \
    --ca-file \$ORDERER_CA --client-cert \$A/client.crt --client-key \$A/client.key; done; done; rm -f ~/lab/scale/READY"
for i in 0 1 2 3; do on "${HOSTS[$i]}" "sudo -n rm -rf ~/lab/scale/data ~/lab/scale/crypto"; done

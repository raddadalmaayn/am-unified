#!/bin/bash
# up.sh — on the laptop, after gen.sh: start the Org5-Org12 peers on the
# desktops and hand over to d1/scale_d1.sh on D1.
#   - each desktop receives the crypto material of the peers it hosts under
#     ~/lab/scale/crypto (nothing under ~/fabric-network is touched); D1, the
#     control node, receives all of it plus the genesis blocks and peers.map
#   - each new peer runs the same image as the April peer already on that
#     desktop, with host networking, its own ports and data directory under
#     ~/lab/scale/data, and reaches chaincode at the desktop's cc-labv11 server
set -euo pipefail
LABD="$(cd "$(dirname "$0")/.." && pwd)"; source "$LABD/common.sh"
G="$LABD/scale/gen"
[ -f "$G/scale12.block" ] || { echo "run scale/gen.sh first"; exit 1; }
awk -F'\t' '{print $1, $3":"$4}' "$G/peers.tsv" > "$G/peers.map"

for i in 0 1 2 3; do
  h=${HOSTS[$i]}; d=D$((i+1))
  orgs=$(awk -F'\t' -v d="$d" '$2==d{printf "org%s.example.com ", $1}' "$G/peers.tsv")
  [ "$d" = D1 ] && orgs=$(cd "$G/crypto-config/peerOrganizations" && ls -d org*.example.com | tr '\n' ' ')
  ( cd "$G/crypto-config" && tar czf - $(for o in $orgs; do echo "peerOrganizations/$o"; done) ) \
    | on "$h" "mkdir -p ~/lab/scale/crypto ~/lab/scale/data && tar xzf - -C ~/lab/scale/crypto"
  echo "crypto -> $d: $orgs"
done
scp "${SSHO[@]}" -q "$G/scale8.block" "$G/scale12.block" "$G/peers.map" "$LAB_USER@$D1_HOST:lab/scale/"
rsync -a -e "ssh ${SSHO[*]}" "$LABD/d1/" "$LAB_USER@$D1_HOST:lab/d1/"

while IFS=$'\t' read -r n d ip port ccport ops; do
  i=$(( ${d#D} - 1 )); h=${HOSTS[$i]}
  ref=$( [ "$i" = 3 ] && echo peer0.org4.example.com || echo peer0.org$((i+1)).example.com )
  on "$h" "IMG=\$(sudo -n docker inspect $ref --format '{{.Config.Image}}'); \
    sudo -n docker rm -f peer0.org$n.example.com >/dev/null 2>&1; \
    C=\$HOME/lab/scale/crypto/peerOrganizations/org$n.example.com/peers/peer0.org$n.example.com; \
    sudo -n docker run -d --name peer0.org$n.example.com --network host --restart unless-stopped \
      -e FABRIC_LOGGING_SPEC=INFO -e CORE_PEER_TLS_ENABLED=true -e CORE_PEER_PROFILE_ENABLED=false \
      -e CORE_PEER_TLS_CERT_FILE=/etc/hyperledger/fabric/tls/server.crt \
      -e CORE_PEER_TLS_KEY_FILE=/etc/hyperledger/fabric/tls/server.key \
      -e CORE_PEER_TLS_ROOTCERT_FILE=/etc/hyperledger/fabric/tls/ca.crt \
      -e CORE_PEER_ID=peer0.org$n.example.com -e CORE_PEER_ADDRESS=$ip:$port -e CORE_PEER_LISTENADDRESS=0.0.0.0:$port \
      -e CORE_PEER_CHAINCODEADDRESS=$ip:$ccport -e CORE_PEER_CHAINCODELISTENADDRESS=0.0.0.0:$ccport \
      -e CORE_PEER_GOSSIP_BOOTSTRAP=$ip:$port -e CORE_PEER_GOSSIP_EXTERNALENDPOINT=$ip:$port \
      -e CORE_PEER_LOCALMSPID=Org${n}MSP -e CORE_PEER_MSPCONFIGPATH=/etc/hyperledger/fabric/msp \
      -e CORE_OPERATIONS_LISTENADDRESS=0.0.0.0:$ops \
      -v \$C/msp:/etc/hyperledger/fabric/msp -v \$C/tls:/etc/hyperledger/fabric/tls \
      -v \$HOME/lab/scale/data/peer0-org$n:/var/hyperledger/production \
      \$IMG peer node start >/dev/null && echo started peer0.org$n on $d with \$IMG" < /dev/null   # ssh must not read the loop's input
done < "$G/peers.tsv"
sleep 15
for i in 0 1 2 3; do on "${HOSTS[$i]}" "sudo -n docker ps --filter name=peer0.org --format '{{.Names}} {{.Status}}'"; done
on "$D1_HOST" "bash ~/lab/d1/scale_d1.sh" 2>&1 | tee "$LABD/build/scale_d1_$(date +%H%M%S).log"
on "$D1_HOST" "cat ~/lab/scale/READY 2>/dev/null || echo 'NOT READY'"

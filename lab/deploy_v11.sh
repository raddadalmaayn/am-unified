#!/bin/bash
# deploy_v11.sh — run from the laptop on the lab network. Deploys the v1.1
# chaincode as a new namespace (unified11) on the existing four-organization
# amchannel, leaving the April v1.0 namespace (unified) and its containers
# untouched, then prepares it for the load experiments.
#
#   1. preflight on all four desktops (docker, passwordless sudo, tc, ports, disk);
#      start the April containers with docker start if a reboot stopped them
#   2. load labv11_ccaas_image on every desktop and start one chaincode server
#      per desktop (cc-labv11, host network, 127.0.0.1:9997); every peer on a
#      desktop reaches the server on that desktop, so endorsement never crosses
#      the network to execute chaincode
#   3. copy the lab kit and the client to D1 (~/lab)
#   4. install, approve (4 orgs) and commit unified11 on amchannel from D1
#   5. setup.js (policy, actors, stake) and a 20-transaction smoke test
#
# Usage: deploy_v11.sh [step...]   (default: all steps; steps are idempotent)
set -euo pipefail
LAB="$(cd "$(dirname "$0")" && pwd)"
source "$LAB/lab.env"
SSHO=(-i "$SSH_KEY" -o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=accept-new)
on() { local h=$1; shift; ssh "${SSHO[@]}" "$LAB_USER@$h" "$@"; }
HOSTS=("$D1_HOST" "$D2_HOST" "$D3_HOST" "$D4_HOST")
CC=unified11; LABEL=labv11_1.1; PORT=9997; POOL=${POOL:-3000}
OUT="$LAB/build/deploy-$(date +%Y%m%dT%H%M%S)"; mkdir -p "$OUT"
log() { echo "[$(date +%H:%M:%S)] $*" | tee -a "$OUT/deploy.log"; }

preflight() {
  for i in 1 2 3 4; do
    h=${HOSTS[$((i-1))]}
    log "preflight D$i ($h)"
    on "$h" "hostname; nproc; free -g | awk 'NR==2{print \"mem_gb=\"\$2}'; df -h ~ | tail -1; \
      sudo -n true && echo sudo_ok || echo SUDO_NEEDS_PASSWORD; command -v tc >/dev/null && echo tc_ok || echo NO_TC; command -v rsync >/dev/null && echo rsync_ok || echo NO_RSYNC; \
      sudo -n docker ps --format '{{.Names}} {{.Status}}'; \
      sudo -n ss -ltn | awk '{print \$4}' | grep -E ':(9997|9051|9052|10051|10052|9546|9547)\$' && echo PORT_IN_USE || echo ports_free; \
      ip -o -4 addr show | awk '{print \$2, \$4}'" 2>&1 | tee -a "$OUT/preflight_D$i.txt"
  done
  on "$D1_HOST" "node --version; ls ~/fabric-tools/bin; echo FABRIC_CFG_PATH=\${FABRIC_CFG_PATH:-unset}; ls ~/fabric-tools/config 2>/dev/null; cat /etc/hosts | grep -i example.com" 2>&1 | tee -a "$OUT/preflight_D1_tools.txt"
}

april_up() {   # start the April containers if a reboot stopped them (docker start only; nothing is recreated)
  for i in 3 0 1 2; do   # D4 first: the orderer
    h=${HOSTS[$i]}
    on "$h" "for c in \$(sudo -n docker ps -a --format '{{.Names}}' | grep -E '^(orderer\.example\.com|peer0\.org[1-4]\.example\.com|cc-unified)\$'); do \
      [ \"\$(sudo -n docker inspect -f '{{.State.Running}}' \$c)\" = true ] && echo \"\$c running\" || { sudo -n docker start \$c >/dev/null && echo \"\$c started\"; }; done" \
      | sed "s/^/D$((i+1)) /" | tee -a "$OUT/april_up.txt"
  done
  sleep 10
}

image() {
  for i in 1 2 3 4; do
    h=${HOSTS[$((i-1))]}
    log "image -> D$i"
    scp "${SSHO[@]}" "$LAB/build/labv11_ccaas_image.tar.gz" "$LAB_USER@$h:/tmp/labv11_ccaas_image.tar.gz"
    on "$h" "gunzip -c /tmp/labv11_ccaas_image.tar.gz | sudo -n docker load && rm -f /tmp/labv11_ccaas_image.tar.gz"
  done
}

package() {
  local P; P=$(mktemp -d)
  echo "{\"path\":\"\",\"type\":\"ccaas\",\"label\":\"$LABEL\"}" > "$P/metadata.json"
  echo "{\"address\":\"127.0.0.1:$PORT\",\"dial_timeout\":\"10s\",\"tls_required\":false}" > "$P/connection.json"
  tar czf "$P/code.tar.gz" -C "$P" connection.json
  tar czf "$LAB/build/$CC.tar.gz" -C "$P" metadata.json code.tar.gz
  rm -rf "$P"
  PKGID=$(FABRIC_CFG_PATH="$LAB/d1/config" "$HOME/fabric-tools/bin/peer" lifecycle chaincode calculatepackageid "$LAB/build/$CC.tar.gz")
  echo "$PKGID" > "$LAB/build/package_id.txt"; log "package id $PKGID"
}

ccservers() {
  PKGID=$(cat "$LAB/build/package_id.txt")
  for i in 1 2 3 4; do
    h=${HOSTS[$((i-1))]}
    on "$h" "sudo -n docker rm -f cc-labv11 >/dev/null 2>&1; sudo -n docker run -d --name cc-labv11 --network host --restart unless-stopped \
      -e CHAINCODE_SERVER_ADDRESS=127.0.0.1:$PORT -e CORE_CHAINCODE_ID_NAME='$PKGID' labv11_ccaas_image:latest >/dev/null && \
      sleep 1 && sudo -n docker exec cc-labv11 sha256sum /chaincode/labv11_ccaas" | tee -a "$OUT/ccservers.txt"
    log "cc-labv11 started on D$i"
  done
}

kit() {
  on "$D1_HOST" "mkdir -p ~/lab/client ~/lab/d1 ~/lab/results ~/lab/scale"
  rsync -a -e "ssh ${SSHO[*]}" "$LAB/d1/" "$LAB_USER@$D1_HOST:lab/d1/"
  rsync -a -e "ssh ${SSHO[*]}" --copy-links --exclude 'node_modules/.cache' "$LAB/client/" "$LAB_USER@$D1_HOST:lab/client/"
  rsync -a -e "ssh ${SSHO[*]}" "$LAB/build/$CC.tar.gz" "$LAB/build/package_id.txt" "$LAB/build/labv11_ccaas.sha256" "$LAB/build/source_commit.txt" "$LAB_USER@$D1_HOST:lab/"
  log "kit copied to D1:~/lab"
}

lifecycle() {
  on "$D1_HOST" "bash -s" <<EOF 2>&1 | tee -a "$OUT/lifecycle.txt"
set -e
cd ~/lab; PKGID=\$(cat package_id.txt)
for n in 1 2 3 4; do source d1/pe.sh \$n; echo "org\$n \$(peer channel getinfo -c amchannel 2>&1 | tail -1)"; done
# Record which chaincode server the April v1.0 package points the peers to (disclosure check).
source d1/pe.sh 2; mkdir -p ~/lab/results/april && peer lifecycle chaincode queryinstalled --output json > ~/lab/results/april/installed_org2.json || true
P10=\$(python3 -c "import json;d=json.load(open('/home/'+__import__('getpass').getuser()+'/lab/results/april/installed_org2.json'));print(next(c['package_id'] for c in d['installed_chaincodes'] if c['label'].startswith('unified_')))" 2>/dev/null || true)
[ -n "\$P10" ] && rm -rf /tmp/april_pkg && mkdir -p /tmp/april_pkg && peer lifecycle chaincode getinstalledpackage --package-id \$P10 --output-directory /tmp/april_pkg >/dev/null 2>&1 \
  && tar xzOf /tmp/april_pkg/*.tar.gz code.tar.gz | tar xzO connection.json | tee ~/lab/results/april/connection_org2.json || true; echo
for n in 1 2 3 4; do source d1/pe.sh \$n; peer lifecycle chaincode install $CC.tar.gz 2>&1 | tail -1 || true; done
for n in 1 2 3 4; do source d1/pe.sh \$n
  peer lifecycle chaincode approveformyorg -o \$ORDERER_ADDR --tls --cafile \$ORDERER_CA --channelID amchannel \
    --name $CC --version 1.1 --package-id \$PKGID --sequence 1 2>&1 | tail -1
done
source d1/pe.sh 1
peer lifecycle chaincode checkcommitreadiness --channelID amchannel --name $CC --version 1.1 --sequence 1 --output json
FN=\$HOME/fabric-network
peer lifecycle chaincode commit -o \$ORDERER_ADDR --tls --cafile \$ORDERER_CA --channelID amchannel --name $CC --version 1.1 --sequence 1 \
  --peerAddresses peer0.org1.example.com:7051 --tlsRootCertFiles \$FN/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  --peerAddresses peer0.org2.example.com:7051 --tlsRootCertFiles \$FN/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt \
  --peerAddresses peer0.org3.example.com:7051 --tlsRootCertFiles \$FN/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt 2>&1 | tail -2
peer lifecycle chaincode querycommitted --channelID amchannel --name $CC
EOF
  log "lifecycle done"
}

prepare() {
  on "$D1_HOST" "cd ~/lab/client && node setup.js $CC lab-sup- $POOL amchannel && \
    node load.js --mode closed --workers 1 --count 20 --cc $CC --pool lab-sup-:$POOL --out ~/lab/results/smoke --label smoke-\$(date +%s)" 2>&1 | tee -a "$OUT/prepare.txt"
  log "setup and smoke test done"
}

STEPS=("$@"); [ ${#STEPS[@]} -eq 0 ] && STEPS=(preflight april_up image package ccservers kit lifecycle prepare)
for s in "${STEPS[@]}"; do log "=== $s"; "$s"; done
log "deploy_v11 finished; log in $OUT"

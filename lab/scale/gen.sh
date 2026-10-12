#!/bin/bash
# gen.sh — on the laptop: generate crypto material for Org5-Org12 and the
# genesis blocks of scale8 and scale12.
#   1. copy the public MSP material of Org1-Org4 and the orderer (and the
#      orderer's TLS certificate, the Raft consenter identity) from D1, so the
#      new channels reference exactly the identities the desktops use
#   2. read the orderer parameters of the live amchannel on D1, so the scaling
#      channels batch and replicate exactly as amchannel does
#   3. gen.py, cryptogen, configtxgen; check every organization has an anchor peer
# Offline test: EXISTING_SRC=<dir with peerOrganizations/ and ordererOrganizations/>
#               PARAMS=<params.json> gen.sh
set -euo pipefail
LABD="$(cd "$(dirname "$0")/.." && pwd)"; source "$LABD/common.sh"
OUT="$LABD/scale/gen"; rm -rf "$OUT"; mkdir -p "$OUT/existing"
export PATH=$HOME/fabric-tools/bin:$PATH

if [ -n "${EXISTING_SRC:-}" ]; then
  SRC=$EXISTING_SRC
else
  SRC=$(mktemp -d)
  # D1 holds the org-level MSP only for Org1; for Org2-Org4 the org MSP (CA and
  # TLS CA certificates, Node OU configuration) is taken from the Admin's MSP,
  # which carries the same certificates.
  on "$D1_HOST" "cd ~/fabric-network && tar czf - ordererOrganizations/example.com/msp \
     ordererOrganizations/example.com/orderers/orderer{,2,3}.example.com/tls/server.crt \
     peerOrganizations/org1.example.com/msp \
     peerOrganizations/org{2,3,4}.example.com/users/Admin@org{2,3,4}.example.com/msp/{cacerts,tlscacerts,config.yaml} 2>/dev/null" | tar xzf - -C "$SRC" || true
  for n in 2 3 4; do
    mkdir -p "$SRC/peerOrganizations/org$n.example.com/msp"
    cp -r "$SRC/peerOrganizations/org$n.example.com/users/Admin@org$n.example.com/msp/"{cacerts,tlscacerts,config.yaml} "$SRC/peerOrganizations/org$n.example.com/msp/"
  done
fi
cp -r "$SRC/ordererOrganizations/example.com/msp" "$OUT/existing/ordererOrganizations/example.com/" 2>/dev/null || { mkdir -p "$OUT/existing/ordererOrganizations/example.com"; cp -r "$SRC/ordererOrganizations/example.com/msp" "$OUT/existing/ordererOrganizations/example.com/"; }
for o in orderer orderer2 orderer3; do
  mkdir -p "$OUT/existing/ordererOrganizations/example.com/orderers/$o.example.com/tls"
  cp "$SRC/ordererOrganizations/example.com/orderers/$o.example.com/tls/server.crt" "$OUT/existing/ordererOrganizations/example.com/orderers/$o.example.com/tls/"
done
for n in 1 2 3 4; do mkdir -p "$OUT/existing/peerOrganizations/org$n.example.com"; cp -r "$SRC/peerOrganizations/org$n.example.com/msp" "$OUT/existing/peerOrganizations/org$n.example.com/"; done

if [ -n "${PARAMS:-}" ]; then
  cp "$PARAMS" "$OUT/params.json"
else
  on "$D1_HOST" "bash -s" > "$OUT/params.json" <<'EOF'
source ~/lab/d1/pe.sh 1 >/dev/null 2>&1; d=$(mktemp -d)
peer channel fetch config $d/c.pb -o orderer.example.com:7050 -c amchannel --tls --cafile $ORDERER_CA >/dev/null 2>&1
configtxlator proto_decode --input $d/c.pb --type common.Block | jq '.data.data[0].payload.data.config.channel_group.groups.Orderer.values as $o |
 {batch_timeout: $o.BatchTimeout.value.timeout,
  max_message_count: $o.BatchSize.value.max_message_count,
  absolute_max_bytes: $o.BatchSize.value.absolute_max_bytes,
  preferred_max_bytes: $o.BatchSize.value.preferred_max_bytes,
  tick_interval: $o.ConsensusType.value.metadata.options.tick_interval,
  election_tick: $o.ConsensusType.value.metadata.options.election_tick,
  heartbeat_tick: $o.ConsensusType.value.metadata.options.heartbeat_tick,
  max_inflight_blocks: $o.ConsensusType.value.metadata.options.max_inflight_blocks,
  snapshot_interval_size: $o.ConsensusType.value.metadata.options.snapshot_interval_size}'
rm -rf $d
EOF
fi
echo "amchannel orderer parameters:"; cat "$OUT/params.json"
python3 "$LABD/scale/gen.py" "$OUT" "$D1_HOST" "$D2_HOST" "$D3_HOST" "$D4_HOST" "$OUT/params.json"
( cd "$OUT" && cryptogen generate --config crypto-config-scale.yaml --output crypto-config >/dev/null )
for p in Scale8:scale8 Scale12:scale12; do
  configtxgen -configPath "$OUT" -profile "${p%%:*}" -outputBlock "$OUT/${p##*:}.block" -channelID "${p##*:}" 2>&1 | tail -1
  configtxgen -inspectBlock "$OUT/${p##*:}.block" 2>/dev/null | jq -r '.data.data[0].payload.data.config.channel_group.groups.Application.groups
     | to_entries[] | "\(.key) anchors=\(.value.values.AnchorPeers.value.anchor_peers // [] | map("\(.host):\(.port)") | join(","))"' > "$OUT/${p##*:}.anchors.txt"
  echo "${p##*:}: $(wc -l < "$OUT/${p##*:}.anchors.txt") orgs, $(grep -c 'anchors=.\+' "$OUT/${p##*:}.anchors.txt") with anchor peers"
done
cat "$OUT/peers.tsv"

#!/bin/bash
# scale_d1.sh — on D1, after scale/up.sh has started the Org5-Org12 peers:
# join the orderer and the peers to scale8 (Org1-8) and scale12 (Org1-12),
# install the v1.1 package on the new peers, approve it for every organization,
# commit it with a majority of endorsing peers, prepare each channel with
# setup.js, and run a 10-transaction smoke test. Writes ~/lab/scale/READY only
# if both channels pass.
set -uo pipefail
L=$HOME/lab; S=$L/scale; FN=$HOME/fabric-network
CC=unified11; POOL=3000
source $L/d1/pe.sh 1 >/dev/null
OADM=$FN/ordererOrganizations/example.com/users/Admin@example.com/tls
for ch in scale8 scale12; do
  for o in orderer orderer2 orderer3; do   # every amchannel consenter joins
    osnadmin channel join --channelID $ch --config-block $S/$ch.block -o $o.example.com:7053 \
      --ca-file $ORDERER_CA --client-cert $OADM/client.crt --client-key $OADM/client.key 2>&1 | tail -1
  done
done
sleep 5
joined() { (source $L/d1/pe.sh $2 >/dev/null; peer channel list 2>/dev/null | grep -qx "$1"); }
join() { # join CHANNEL N (retries while a new peer is still starting); success = the peer lists the channel
  for t in 1 2 3 4 5 6; do
    joined $1 $2 && { echo "org$2 in $1"; return 0; }
    (source $L/d1/pe.sh $2 >/dev/null; peer channel join -b $S/$1.block 2>&1 | tail -1)
    sleep 3
  done; joined $1 $2
}
ok=1
for n in $(seq 1 8);  do join scale8 $n  || { echo "JOIN FAILED scale8 org$n"; ok=0; }; done
for n in $(seq 1 12); do join scale12 $n || { echo "JOIN FAILED scale12 org$n"; ok=0; }; done
[ $ok = 1 ] || exit 1
PKGID=$(cat $L/package_id.txt)
for n in $(seq 5 12); do (source $L/d1/pe.sh $n >/dev/null; peer lifecycle chaincode install $L/$CC.tar.gz 2>&1 | tail -1); done
approve() { (source $L/d1/pe.sh $2 >/dev/null; peer lifecycle chaincode approveformyorg -o $ORDERER_ADDR --tls --cafile $ORDERER_CA \
  --channelID $1 --name $CC --version 1.1 --package-id $PKGID --sequence 1 2>&1 | tail -1); }
for n in $(seq 1 8);  do approve scale8 $n; done
for n in $(seq 1 12); do approve scale12 $n; done
peers() { # peer address/TLS-CA flags for orgs 1..K
  for n in $(seq 1 $1); do (source $L/d1/pe.sh $n >/dev/null; echo "--peerAddresses $CORE_PEER_ADDRESS --tlsRootCertFiles $CORE_PEER_TLS_ROOTCERT_FILE"); done | tr '\n' ' '; }
for spec in scale8:5 scale12:7; do
  ch=${spec%%:*}; k=${spec##*:}
  (source $L/d1/pe.sh 1 >/dev/null
   peer lifecycle chaincode checkcommitreadiness --channelID $ch --name $CC --version 1.1 --sequence 1 --output json | tr -d ' \n'; echo
   peer lifecycle chaincode commit -o $ORDERER_ADDR --tls --cafile $ORDERER_CA --channelID $ch --name $CC --version 1.1 --sequence 1 $(peers $k) 2>&1 | tail -1
   peer lifecycle chaincode querycommitted --channelID $ch --name $CC 2>&1 | tail -1)
done
sleep 5
cd $L/client; export LAB_CRYPTO=$FN
ready=""
for ch in scale8 scale12; do
  node setup.js $CC lab-sup- $POOL $ch && \
  node load.js --mode closed --workers 1 --count 10 --cc $CC --pool lab-sup-:$POOL --channel $ch --out $L/results/smoke_$ch --label smoke-$ch-$(date +%s) && \
  python3 -c "import json,sys; s=json.load(open('$L/results/smoke_$ch/summary.json')); sys.exit(0 if s['committed_total']==10 else 1)" && ready="$ready $ch"
done
echo "ready:$ready"
[ -n "$ready" ] && echo $ready > $S/READY

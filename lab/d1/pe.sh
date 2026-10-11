#!/bin/bash
# pe.sh — peer CLI environment on D1 for organization N of the lab network.
# Usage: source pe.sh N        (sets CORE_PEER_* for peer0.orgN as its Admin)
# Organizations 1-4 are the April peers (host names in /etc/hosts); 5-12 are
# the scaling peers, addressed by IP:port from ~/lab/scale/peers.map
# ("N address" lines) written by scale/up.sh, with crypto under ~/lab/scale/crypto.
FN=${FN:-$HOME/fabric-network}
export PATH=$HOME/fabric-tools/bin:$PATH
[ -z "${FABRIC_CFG_PATH:-}" ] && { [ -f "$HOME/fabric-tools/config/core.yaml" ] && export FABRIC_CFG_PATH=$HOME/fabric-tools/config || export FABRIC_CFG_PATH=$HOME/lab/d1/config; }
export ORDERER_CA=$FN/ordererOrganizations/example.com/tlsca/tlsca.example.com-cert.pem
export ORDERER_ADDR=orderer.example.com:7050
N=$1
export CORE_PEER_TLS_ENABLED=true
export CORE_PEER_LOCALMSPID="Org${N}MSP"
OFN=$FN; [ "$N" -ge 5 ] && OFN=$HOME/lab/scale/crypto
export CORE_PEER_TLS_ROOTCERT_FILE=$OFN/peerOrganizations/org${N}.example.com/peers/peer0.org${N}.example.com/tls/ca.crt
export CORE_PEER_MSPCONFIGPATH=$OFN/peerOrganizations/org${N}.example.com/users/Admin@org${N}.example.com/msp
case $N in
  1|2|3) export CORE_PEER_ADDRESS=peer0.org${N}.example.com:7051 ;;
  4)     export CORE_PEER_ADDRESS=peer0.org4.example.com:8051 ;;
  *)     export CORE_PEER_ADDRESS=$(awk -v n="$N" '$1==n{print $2}' $HOME/lab/scale/peers.map) ;;
esac

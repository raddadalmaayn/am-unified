#!/bin/bash
# Deploy one CCAAS chaincode built from chaincode/unified on the single-host
# two-organization network (mychannel), alongside the chaincodes already there.
# Never recreates the network.
#
# Usage: deploy_ccaas_singlehost.sh <NAME> <PORT> <BUILD_TAGS|-> <SEQUENCE> [VERSION]
#   NAME        chaincode name on the channel (e.g. unified11, icprov, icrep)
#   BUILD_TAGS  Go build tags ("icprov", "icrep") or "-" for the unified binary
#
# The image is layered on the existing unified_ccaas_image (Alpine 3.19 +
# libc6-compat) so that no base image has to be downloaded.
set -euo pipefail
NAME="$1"; PORT="$2"; TAGS="$3"; SEQ="${4:-1}"; VER="${5:-1.1}"
CH="mychannel"
REPO="$(cd "$(dirname "$0")/.." && pwd)"
SRC="${REPO}/chaincode/unified"
TN="${FABRIC_TEST_NETWORK:-$HOME/AM/fabric-samples/test-network}"
export PATH="$(dirname "$TN")/bin:$PATH"
export FABRIC_CFG_PATH="$(dirname "$TN")/config/"
ORDERER_CA="${TN}/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/msp/tlscacerts/tlsca.example.com-cert.pem"
O1="${TN}/organizations/peerOrganizations/org1.example.com"; O1CA="${O1}/peers/peer0.org1.example.com/tls/ca.crt"; O1ADM="${O1}/users/Admin@org1.example.com/msp"
O2="${TN}/organizations/peerOrganizations/org2.example.com"; O2CA="${O2}/peers/peer0.org2.example.com/tls/ca.crt"; O2ADM="${O2}/users/Admin@org2.example.com/msp"
BUILD="${REPO}/build/rev/${NAME}"; mkdir -p "$BUILD"

echo "### [$NAME] build (tags: ${TAGS})"
cd "$SRC"
TAGARG=(); [ "$TAGS" != "-" ] && TAGARG=(-tags "$TAGS")
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -mod=vendor "${TAGARG[@]}" -o "${BUILD}/${NAME}_ccaas" .
sha256sum "${BUILD}/${NAME}_ccaas" | tee "${BUILD}/${NAME}_ccaas.sha256"
git -C "$REPO" rev-parse HEAD > "${BUILD}/source_commit.txt"
git -C "$REPO" status --porcelain -- chaincode > "${BUILD}/source_chaincode_dirty.txt"

cat > "${BUILD}/Dockerfile" <<DOCKERFILE
FROM unified_ccaas_image:latest
COPY ${NAME}_ccaas /chaincode/${NAME}_ccaas
EXPOSE ${PORT}
CMD ["/chaincode/${NAME}_ccaas"]
DOCKERFILE
docker build -q -t "${NAME}_ccaas_image:latest" "$BUILD"

echo "### [$NAME] package"
PKG=$(mktemp -d)
echo "{\"path\":\"\",\"type\":\"ccaas\",\"label\":\"${NAME}_${VER}\"}" > "${PKG}/metadata.json"
mkdir -p "${PKG}/code"
echo "{\"address\":\"{{.peername}}_${NAME}_ccaas:${PORT}\",\"dial_timeout\":\"10s\",\"tls_required\":false}" > "${PKG}/code/connection.json"
tar czf "${PKG}/code.tar.gz" -C "${PKG}/code" connection.json
PKGFILE="${BUILD}/${NAME}.tar.gz"
tar czf "${PKGFILE}" -C "${PKG}" metadata.json code.tar.gz
rm -rf "${PKG}"

peerenv(){ export CORE_PEER_TLS_ENABLED=true CORE_PEER_LOCALMSPID="$1" CORE_PEER_TLS_ROOTCERT_FILE="$2" CORE_PEER_MSPCONFIGPATH="$3" CORE_PEER_ADDRESS="$4"; }
echo "### [$NAME] install"
peerenv Org1MSP "$O1CA" "$O1ADM" localhost:7051; peer lifecycle chaincode install "${PKGFILE}" 2>&1 | tail -1
peerenv Org2MSP "$O2CA" "$O2ADM" localhost:9051; peer lifecycle chaincode install "${PKGFILE}" 2>&1 | tail -1

peerenv Org1MSP "$O1CA" "$O1ADM" localhost:7051
PID=$(peer lifecycle chaincode calculatepackageid "${PKGFILE}")
echo "PACKAGE_ID=$PID" | tee "${BUILD}/package_id.txt"

echo "### [$NAME] CCAAS containers"
for peer in peer0org1 peer0org2; do
  C="${peer}_${NAME}_ccaas"
  docker rm -f "$C" >/dev/null 2>&1 || true
  docker run -d --name "$C" --network fabric_test \
    -e CHAINCODE_SERVER_ADDRESS=0.0.0.0:${PORT} \
    -e CORE_CHAINCODE_ID_NAME="${PID}" \
    "${NAME}_ccaas_image:latest" >/dev/null
  echo "  started $C"
done
sleep 3

approve(){ peerenv "$@"; peer lifecycle chaincode approveformyorg -o localhost:7050 --ordererTLSHostnameOverride orderer.example.com \
  --channelID "$CH" --name "$NAME" --version "$VER" --package-id "$PID" --sequence "$SEQ" --tls --cafile "$ORDERER_CA" 2>&1 | tail -1; }
echo "### [$NAME] approve"
approve Org1MSP "$O1CA" "$O1ADM" localhost:7051
approve Org2MSP "$O2CA" "$O2ADM" localhost:9051

echo "### [$NAME] commit"
peerenv Org1MSP "$O1CA" "$O1ADM" localhost:7051
peer lifecycle chaincode commit -o localhost:7050 --ordererTLSHostnameOverride orderer.example.com \
  --channelID "$CH" --name "$NAME" --version "$VER" --sequence "$SEQ" --tls --cafile "$ORDERER_CA" \
  --peerAddresses localhost:7051 --tlsRootCertFiles "$O1CA" \
  --peerAddresses localhost:9051 --tlsRootCertFiles "$O2CA" 2>&1 | tail -1
peer lifecycle chaincode querycommitted --channelID "$CH" --name "$NAME" 2>&1 | tail -1
echo "### [$NAME] DEPLOY_DONE"

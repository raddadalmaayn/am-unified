#!/bin/bash
# build_image.sh — build the v1.1 chaincode server image for the lab desktops
# from the tagged source (v1.1-electronics), exactly as the single-host
# namespaces were built (static amd64 binary, GOAMD64=v1), layered on the
# unified_ccaas_image base that already exists on every desktop. Writes
# lab/build/labv11_ccaas_image.tar.gz plus the binary digest and source commit.
set -euo pipefail
LAB="$(cd "$(dirname "$0")" && pwd)"; REPO="$(dirname "$LAB")"
TAG="${1:-v1.1-electronics}"
OUT="$LAB/build"; mkdir -p "$OUT"
SRC=$(mktemp -d)
git -C "$REPO" archive "$TAG" chaincode/unified | tar -x -C "$SRC"
( cd "$SRC/chaincode/unified" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -mod=vendor -o "$OUT/labv11_ccaas" . )
sha256sum "$OUT/labv11_ccaas" | tee "$OUT/labv11_ccaas.sha256"
git -C "$REPO" rev-parse "$TAG^{commit}" > "$OUT/source_commit.txt"
cat > "$OUT/Dockerfile" <<'EOF'
FROM unified_ccaas_image:latest
COPY labv11_ccaas /chaincode/labv11_ccaas
CMD ["/chaincode/labv11_ccaas"]
EOF
docker build -q -t labv11_ccaas_image:latest "$OUT"
docker save labv11_ccaas_image:latest | gzip > "$OUT/labv11_ccaas_image.tar.gz"
rm -rf "$SRC"
ls -la "$OUT"
echo "source commit: $(cat "$OUT/source_commit.txt")"

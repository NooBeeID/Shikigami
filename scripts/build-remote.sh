#!/usr/bin/env bash
# Cross-compile shikigamid + shikigamictl untuk server remote ke build/remote/<os>-<arch>/.
# Folder ini dipakai fitur Remote (SSH) untuk memasang daemon di server.
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-dev}"
TARGETS="${TARGETS:-linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64}"
OUT="build/remote"
rm -rf "$OUT"
./scripts/embed-ui.sh

for t in $TARGETS; do
  os="${t%/*}"; arch="${t#*/}"
  ext=""; [ "$os" = "windows" ] && ext=".exe"
  dir="$OUT/$os-$arch"
  mkdir -p "$dir"
  for n in shikigamid shikigamictl; do
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
      -o "$dir/$n$ext" "./cmd/$n"
  done
  echo "ok: $dir"
done

#!/usr/bin/env bash
# Salin frontend/dist ke internal/webui/dist agar shikigamid bisa menyajikan UI web (--web).
# Dipanggil sebelum membangun shikigamid. Tanpa frontend/dist, daemon tetap jalan tetapi
# --web hanya menampilkan petunjuk "UI belum dibangun".
set -euo pipefail
cd "$(dirname "$0")/.."
dest=internal/webui/dist
mkdir -p "$dest"
if [ ! -f frontend/dist/index.html ]; then
  echo "peringatan: frontend/dist belum ada; shikigamid dibangun tanpa UI web (jalankan 'make build-ui')" >&2
  exit 0
fi
find "$dest" -mindepth 1 ! -name .gitkeep -delete
cp -R frontend/dist/. "$dest"/

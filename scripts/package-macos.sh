#!/usr/bin/env bash
# Membuat paket rilis macOS: build/release/Shikigami-<versi>-macos-<arch>.dmg (+ .sha256).
# Isi dmg: Shikigami.app + shortcut /Applications + BACA-SAYA.txt. Pemakaian:
#   VERSION=0.4.0 ./scripts/package-macos.sh        (atau: make dist-mac VERSION=0.4.0)
#   SKIP_BUILD=1 ./scripts/package-macos.sh         (pakai build/bin yang sudah ada)
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-dev}"
case "$(uname -m)" in arm64) ARCH=arm64 ;; x86_64) ARCH=amd64 ;; *) ARCH="$(uname -m)" ;; esac
NAME="Shikigami-${VERSION}-macos-${ARCH}"
REL="build/release"
STAGE="$REL/$NAME"
DMG="$REL/$NAME.dmg"

for c in hdiutil shasum; do
  command -v "$c" >/dev/null 2>&1 || { echo "error: '$c' tidak ditemukan (bawaan macOS)" >&2; exit 1; }
done

if [ -z "${SKIP_BUILD:-}" ]; then
  make build VERSION="$VERSION"
  # Biner server Remote harus ada sebelum bundle dirakit (disalin ke Resources/remote).
  VERSION="$VERSION" ./scripts/build-remote.sh
fi
VERSION="$VERSION" ./scripts/make-app.sh

rm -rf "$STAGE" "$DMG" "$DMG.sha256"
mkdir -p "$STAGE"
cp -R build/Shikigami.app "$STAGE/Shikigami.app"
ln -s /Applications "$STAGE/Applications"
cat > "$STAGE/BACA-SAYA.txt" <<'TXT'
Shikigami untuk macOS

1. Seret Shikigami.app ke folder Applications.
2. Buka Shikigami dari Launchpad atau Applications.

Aplikasi belum di-notarize Apple, jadi saat pertama dibuka macOS bisa menolak
("tidak dapat diverifikasi"). Pilih salah satu:
  - Klik kanan Shikigami.app -> Open -> Open, atau
  - System Settings -> Privacy & Security -> "Open Anyway", atau
  - Terminal:  xattr -dr com.apple.quarantine /Applications/Shikigami.app

CLI (opsional):
  sudo ln -sf /Applications/Shikigami.app/Contents/MacOS/shikigamictl /usr/local/bin/shikigamictl
TXT
[ -f LICENSE ] && cp LICENSE "$STAGE/"

hdiutil create -volname "Shikigami" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
rm -rf "$STAGE"
( cd "$REL" && shasum -a 256 "$NAME.dmg" > "$NAME.dmg.sha256" )
echo "Paket: $DMG"
cat "$DMG.sha256"

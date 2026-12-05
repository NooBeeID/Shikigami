#!/usr/bin/env bash
# Pasang / upgrade Shikigami.app dari berkas .dmg rilis (tanpa build sendiri).
# Pemakaian: install-dmg.sh [--trust] <Shikigami-x.y.z-macos-arm64.dmg>
#   --trust  hapus atribut karantina (xattr) setelah pemasangan, supaya Gatekeeper tidak menolak.
#            Pakai hanya untuk DMG yang kamu percaya (build ini belum di-notarize Apple).
# Data di ~/Library/Application Support/shikigami tidak pernah diubah.
set -euo pipefail

APP_NAME="Shikigami"
APP_DEST="/Applications/$APP_NAME.app"
TRUST=0

die() { echo "error: $*" >&2; exit 1; }

if [ "${1:-}" = "--trust" ]; then TRUST=1; shift; fi
DMG="${1:-}"
[ -n "$DMG" ] && [ -f "$DMG" ] || die "pemakaian: $0 [--trust] <berkas.dmg>"
[ -w /Applications ] || die "/Applications tidak bisa ditulis oleh pengguna ini"

# Verifikasi checksum bila berkas .sha256 ada di sebelah DMG.
if [ -f "$DMG.sha256" ]; then
  expected="$(awk '{print $1}' "$DMG.sha256")"
  actual="$(shasum -a 256 "$DMG" | awk '{print $1}')"
  [ "$expected" = "$actual" ] || die "checksum tidak cocok untuk $DMG"
  echo "checksum cocok"
else
  echo "peringatan: $DMG.sha256 tidak ditemukan, checksum tidak diverifikasi" >&2
fi

# Tutup aplikasi dan daemon lama sebelum menimpa.
osascript -e "tell application \"$APP_NAME\" to quit" >/dev/null 2>&1 || true
pkill -x shikigamid >/dev/null 2>&1 || true
sleep 1

MP="$(mktemp -d)"
cleanup() { hdiutil detach "$MP" -quiet >/dev/null 2>&1 || true; rmdir "$MP" 2>/dev/null || true; }
trap cleanup EXIT
hdiutil attach "$DMG" -nobrowse -readonly -mountpoint "$MP" -quiet
[ -d "$MP/$APP_NAME.app" ] || die "$APP_NAME.app tidak ada di dalam DMG"

rm -rf "$APP_DEST"
ditto "$MP/$APP_NAME.app" "$APP_DEST"
codesign --verify --deep --strict "$APP_DEST" || die "verifikasi codesign gagal untuk $APP_DEST"

if [ "$TRUST" = 1 ]; then
  xattr -dr com.apple.quarantine "$APP_DEST"
  echo "karantina dihapus (--trust)"
fi

echo "terpasang: $APP_DEST"
if [ "$TRUST" = 0 ] && xattr "$APP_DEST" | grep -q com.apple.quarantine; then
  echo "Gatekeeper kemungkinan menolak. Lihat README (Verifikasi macOS) atau ulangi dengan --trust."
fi
echo "jalankan dengan: open -a $APP_NAME"

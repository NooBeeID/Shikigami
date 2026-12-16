# Progress: internal-browser-ticket-03-browser-allowlist

## Status

- status: OK
- foundation: selesai

## Hasil per fitur

```json
[
  {
    "slug": "allowlist-daemon",
    "ok": true,
    "filesChanged": [
      "internal/browserproxy/allowlist_store.go",
      "internal/browserproxy/allowlist_ipc.go",
      "cmd/shikigamid/wire_browser_allowlist.go"
    ]
  },
  {
    "slug": "allowlist-settings-ui",
    "ok": true,
    "filesChanged": [
      "frontend/src/modules/settings/browser/client.ts",
      "frontend/src/modules/settings/browser/store.ts",
      "frontend/src/modules/settings/browser/index.ts",
      "frontend/src/modules/settings/browser/BrowserSettingsPage.svelte"
    ],
    "reason": "Empat file dibuat di folder milik fitur. `npm run build` lulus, dan `npm run check` tidak melaporkan galat pada folder settings/browser. Modul belum diimpor oleh `settings/index.ts` (itu tugas wiring), jadi build belum benar-benar memasukkannya ke bundle. Untuk build dijalankan `npm ci` di `frontend/` worktree karena `node_modules` belum ada. Notifikasi Lark dan screenshot PR bukan bagian langkah ini dan belum dikerjakan."
  }
]
```

## Wiring

```json
{
  "ok": true,
  "filesChanged": [
    "frontend/src/modules/settings/index.ts"
  ],
  "reason": "Wiring selesai. Satu perubahan: menambah `import './browser';` di frontend/src/modules/settings/index.ts. Sisanya sudah ada dan sesuai checklist: wire_browser_allowlist.go (modul browser-allowlist, OpenAllowlistStore dengan fallback kosong, RegisterAllowlistIPC, Provide browser.allowlist, OnReady SetAllowlist), wire_browser.go (Provide browser.server tepat sekali), dan SetAllowlist di server.go. `go build ./...` lulus. `npm run build` di frontend lulus. Peringatan yang muncul hanya svelte state_referenced_locally di PaneHostRoot.svelte (file lama, bukan milik epic ini) dan peringatan ukuran chunk. Tindak lanjut: halaman galat proxy (internal/browserproxy/errorpage.go) belum punya tombol \"Izinkan host ini\" yang mengirim postMessage {src:'shikigami-browser', type:'allow-host', host}. Tidak ada string allow-host atau \"Izinkan host\" di internal/. Listener di settings/browser/index.ts sudah siap. File tiket 01/02 tidak diubah, jadi ini dicatat sebagai tindak lanjut. Fitur gagal: tidak ada."
}
```

## Langkah manual yang ditunda

- tidak ada

## Build guard terakhir

- passed: true

Output build terakhir:

```
Worktree: worktree/feat-internal-browser-ticket-03-browser-allowlist
== go build ./...
(tidak ada output) EXIT go=0
== cd frontend && npm run build (ekor output)
Hanya peringatan svelte state_referenced_locally (NavBar.svelte:17, PaneHostRoot.svelte:8-9), tanpa galat.
✓ 706 modules transformed.
dist/index.html 0.91 kB | gzip 0.40 kB
dist/assets/index-BLoRu4iJ.css 222.93 kB | gzip 34.81 kB
dist/assets/index-Ca82pDV8.js 1,450.26 kB | gzip 457.38 kB
(!) Some chunks are larger than 500 kB after minification.
✓ built in 4.23s
EXIT npm=0
```

npm run check tidak dijalankan; informatif saja.

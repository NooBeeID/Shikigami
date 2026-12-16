# Internal browser: indeks tiket

Sumber: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`.
Tiket ini mengikuti pola tiket yang sudah ada di `docs/tickets/`. Tiket lama tidak diubah.

Tiket 1 langsung mengerjakan kemampuan pertama dari spec. Repo sudah berisi aplikasi (Wails v2, daemon `shikigamid` dengan `RegisterModule`/`Deps`, frontend Svelte dengan `registerPaneKind`/registry), jadi tidak ada scaffolding baru.

## Tabel tiket

| Tiket | Judul | Wave | depends_on | Jumlah fitur |
|---|---|---|---|---|
| internal-browser-ticket-01-browser-proxy | Browser proxy: reverse proxy loopback + tab browser dasar | 1 | - | 4 |
| internal-browser-ticket-02-browser-tab | Browser tab: navigasi, persistensi, penangguhan | 2 | 01 | 2 |
| internal-browser-ticket-03-browser-allowlist | Browser allowlist host + halaman pengaturan | 3 | 02 | 2 |
| internal-browser-ticket-04-browser-detect | Deteksi URL dev server dari terminal | 3 | 02 | 2 |
| internal-browser-ticket-05-browser-responsive | Browser responsive: preset device dan ukuran viewport | 4 | 02 | 2 |
| internal-browser-ticket-06-browser-emulation | Browser emulation: UA, touch, DPR, console (fase 2) | 5 | 05 | 2 |

Fitur per tiket:
- 01: `proxy-foundation`, `proxy-handler`, `browser-rpc-wiring`, `browser-tab-minimal-ui`
- 02: `browser-history-nav`, `browser-tab-lifecycle`
- 03: `allowlist-daemon`, `allowlist-settings-ui`
- 04: `detect-parser`, `detect-shortcut-ui`
- 05: `responsive-model`, `responsive-ui`
- 06: `emulation-proxy-helper`, `emulation-console-ui`

## Urutan eksekusi per wave

Tiket dalam satu wave bisa dikerjakan paralel.

- **Wave 1:** 01 (browser-proxy)
- **Wave 2:** 02 (browser-tab), setelah 01 selesai
- **Wave 3:** 03 (browser-allowlist) dan 04 (browser-detect) paralel, setelah 02 selesai
- **Wave 4:** 05 (browser-responsive), setelah 02 selesai. Bisa berjalan paralel dengan wave 3.
- **Wave 5:** 06 (browser-emulation), setelah 05 selesai

Catatan: spec menulis emulation bergantung pada 1 dan 4. Di indeks ini dependensi dicatat sebagai 05 saja, karena 05 sudah bergantung pada 02 dan 01 sudah terpenuhi lewat 02. Jika 06 dikerjakan sebelum 05 selesai, pastikan `browser.profile.set` dan slot viewport tersedia.

## Kontrak bersama

Kontrak ini wajib dipatuhi semua tiket.

### IPC daemon

Method didaftarkan lewat `RegisterModule` di `cmd/shikigamid/wire_browser.go`, mengikuti pola `wire_docker.go`.

- `browser.open {url}` -> `{sessionId, proxyUrl}`. URL hanya `http` atau `https`. `proxyUrl` = `http://127.0.0.1:<port>/p/<sessionId>/<host>/<path>`. `sessionId` acak secara kriptografis dan bertindak sebagai token.
- `browser.close {sessionId}` -> `{}`. Server proxy start malas pada sesi pertama dan stop saat sesi terakhir ditutup.
- `browser.allowlist.get {}` -> `{hosts: string[]}`. `browser.allowlist.set {hosts}` -> `{}` (tiket 03). Default tidak bisa dihapus: `localhost`, `127.0.0.1`, `[::1]`.
- `browser.profile.set {sessionId, userAgent?, touch?, dpr?}` -> `{}` (tiket 06).

### Go

- Paket: `internal/browserproxy`.
- Interface: `Allowlist { Allowed(host string) bool }` dengan implementasi `DefaultAllowlist`. Tiket 03 mengganti implementasinya tanpa mengubah handler.
- Proxy hanya mendengarkan di loopback. Validasi `Host` dan `Origin` hanya `127.0.0.1:<port>`. Permintaan tanpa `sessionId` valid ditolak 403.
- Origin proxy terpisah dari aplikasi Wails. Halaman yang diproksi tidak punya akses ke `window.go` atau `window.runtime`.
- Cookie di-scope ke path `/p/<sessionId>/`.

### Pesan postMessage (script bantu -> frontend)

Pesan berupa JSON terstruktur. Frontend wajib memverifikasi `event.origin` (harus origin proxy) dan `sessionId`. Pesan yang tidak cocok diabaikan.

- `{src: 'shikigami-browser', sessionId, type: 'nav', url, title}`
- `{src: 'shikigami-browser', sessionId, type: 'console', level: 'log' | 'warn' | 'error', args: string[]}` (emulasi, tiket 06)
- `{src: 'shikigami-browser', sessionId, type: 'error', message, stack}`

### Frontend

- Pane kind `browser` didaftarkan lewat `registerPaneKind` di `frontend/src/modules/browser/index.ts`.
- Field tab: `url`, `sessionId`, dan `browserConfig` (opsional): `{viewport: {preset, width, height, rotated, zoom}, locked?: boolean, profile?}`.
- Layout tersimpan hanya menyimpan `url` dan `browserConfig`. `sessionId` dibuat ulang saat hydrate.
- `BrowserTab.svelte` menyediakan slot `toolbar-extra` dan `viewport-wrapper` untuk modul responsive (tiket 05) dan emulation (tiket 06).
- `openBrowserTab(url)` dengan dedupe per `url` adalah satu-satunya jalan bagi modul lain untuk membuka tab browser.
- Perubahan pada file bersama (`layout/model.ts` untuk union `PaneKind` dan `Tab`, `TerminalTab.svelte`, `settings/pages.ts`) hanya penambahan minimal. Setiap perubahan disebut eksplisit di bagian Wiring tiket.

### Pengujian

- Tanpa unit test pada tiket ini. Guard hanya build: `go build ./...` dan build frontend.
- Spec mencantumkan vitest dan tes Go tabel. Itu tidak menjadi syarat tiket ini dan bisa ditambahkan sebagai tiket terpisah.

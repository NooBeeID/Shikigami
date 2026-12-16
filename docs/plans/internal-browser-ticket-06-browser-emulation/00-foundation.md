# Foundation: emulation-foundation

Tiket: `docs/tickets/internal-browser-ticket-06-browser-emulation.md`. Desain bersama: `overview.md` (baca bagian 2 dan 4 dulu).

Tujuan: menyiapkan titik ekstensi Go dan frontend serta stub berkas milik fitur, supaya `emulation-proxy-helper` dan `emulation-console-ui` dapat dikerjakan paralel tanpa menyentuh file bersama. Tanpa unit test. Semua edit pada file tiket lain bersifat penambahan minimal dan WAJIB disebut di catatan commit ("titik ekstensi epic 06").

## Bagian A: Go

### A1. `internal/browserproxy/emulation.go` (BARU)

Package `browserproxy`. Isi versi awal:
- `//go:embed helper_emulation.js` ke `var helperEmulationJS string` (impor `_ "embed"`).
- `Profile` + `IsZero()` (UserAgent == "" && !Touch && DPR == 0), `ErrSessionNotFound`, `ErrInvalidProfile` persis bagian 2.2.
- `profileStore` fungsional: `mu sync.RWMutex`, `m map[string]Profile` dibuat malas di `set`; `set` (Profile zero = hapus), `get`, `delete`. Nilai nol siap pakai.
- `func validateProfile(p Profile) error { return nil }` (stub; fitur mengisi).
- `func (s *Server) SetProfile(sessionId string, p Profile) error`: `validateProfile`; `if _, ok := s.lookupSession(sessionId); !ok { return fmt.Errorf("%w", ErrSessionNotFound) }`; `s.emu.set(sessionId, p)`; return nil.
- `func (s *Server) profileFor(sessionId string) (Profile, bool) { return s.emu.get(sessionId) }`.
- `applyProfileHeaders(r *http.Request, sessionId string)` memanggil `s.applyProfileToHeader(r.Header, sessionId)`; `applyProfileToHeader(h http.Header, sessionId string)` bila `profileFor` ada dan `UserAgent != ""` -> `h.Set("User-Agent", p.UserAgent)`. (Ini sudah berfungsi; fitur boleh menyempurnakan.)
- `func (s *Server) emulationInject(sessionId string) string { return "<script></script>" }` (stub).
- `func RegisterEmulationIPC(srv *ipc.Server, s *Server) {}` (stub kosong; impor `ipc` dipakai sebagai tipe param).
- Beri komentar `// STUB: ditimpa oleh emulation-proxy-helper` pada fungsi stub (`validateProfile`, `emulationInject`, `RegisterEmulationIPC`).

### A2. `internal/browserproxy/helper_emulation.js` (BARU)

Stub: komentar `/* STUB: ditimpa oleh emulation-proxy-helper */` dan satu IIFE kosong yang memuat `var CFG = __SHIKIGAMI_EMU_CONFIG__;` (placeholder literal, agar kontrak jelas). File harus ada agar `go:embed` lolos. (Karena stub `emulationInject` tidak melakukan substitusi, script tidak disuntik dengan isi ini pada Foundation.)

### A3. `internal/browserproxy/server.go` (edit minimal)

- Tambah field `emu profileStore` pada struct `Server` (nilai nol siap pakai; jangan menambah ke `NewServer`).
- Di `Close`, di dalam cabang yang menghapus sesi (setelah `s.sessions.get` berhasil), panggil `s.emu.delete(sessionID)` sebelum/ sesudah `remove`.

### A4. `internal/browserproxy/rewrite.go` (edit minimal)

- Tambah `emuScript string` ke `rewriteCtx` (pertahankan field lain).
- Di `editHTML`, setelah rangkaian `inject` (yang diakhiri `<script>`+js+`</script>`), tambahkan `inject += c.emuScript`.

### A5. `internal/browserproxy/handler.go` (edit minimal, dua baris)

- Di `serveHTTP`, setelah `out.Header.Set("Accept-Encoding", "identity")`: `h.s.applyProfileHeaders(out, c.sessionID)`.
- Di `serveHTTP`, tepat sebelum `edited := editHTML(...)`: `c.emuScript = h.s.emulationInject(c.sessionID)`.

### A6. `internal/browserproxy/ws.go` (edit minimal)

- Setelah `hdr := r.Header.Clone()` (dan sebelum penulisan header ke upstream): `h.s.applyProfileToHeader(hdr, c.sessionID)`.

### A7. `cmd/shikigamid/wire_browser.go` (satu baris)

- Setelah `browserproxy.RegisterIPC(srv, server)`: `browserproxy.RegisterEmulationIPC(srv, server)`.

### A8. Verifikasi

- `gofmt -l internal/browserproxy cmd/shikigamid` kosong.
- `go build ./...` lulus.

## Bagian B: Frontend

Semua di `frontend/src/modules/browser/`.

### B1. `extensions.ts` (tambahan; API lama tidak berubah)

Tambahkan persis bagian 2.4 overview:
- `BrowserExtensions` mendapat `toolbarExtras: ToolbarExtraComponent[]` dan `belowViewport: ToolbarExtraComponent[]`; state awal `[]`.
- `addToolbarExtra`, `addBelowViewport`: tambah ke array bila belum ada (idempoten); kembalikan fungsi unregister.
- `SessionHook`, `registerSessionHook`, `runSessionHooks` (daftar modul-level; jalankan berurutan dengan `await`; `try/catch` per hook dengan `console.warn`).
- `requestBrowserReload`, `onBrowserReloadRequest`: `Map<string, Set<() => void>>` modul-level; `requestBrowserReload` memanggil semua fungsi tab itu (try/catch).
- `registerToolbarExtra`/`registerViewportWrapper` harus mempertahankan field baru (`{ ...s, toolbarExtra: c }` sudah demikian).

### B2. `lifecycle.ts` (edit minimal)

- `openFor(tabId, url, key)` -> tambah parameter `tab: Tab` (jenis `Tab` sudah diimpor); `ensureSession` meneruskan `tab` (`{...pane, url}` dari `BrowserTab` sudah memuat `browserConfig`).
- Setelah `const s = await openBrowser(url);` tambahkan `await runSessionHooks({ ...tab, url }, s);` (impor dari `./extensions`) SEBELUM pemeriksaan `gens`. Cabang "pakai ulang sesi" tidak memanggil hook.

### B3. `BrowserTab.svelte` (edit minimal)

- Impor `onBrowserReloadRequest` dan `requestBrowserReload` tidak perlu; hanya `onBrowserReloadRequest` dari `./extensions`.
- Di `onMount`, setelah `unsubNav = subscribeNav(...)`: `unsubReload = onBrowserReloadRequest(tabId, () => onReload());` (deklarasi `let unsubReload: (() => void) | undefined;`), dan `unsubReload?.()` di `onDestroy`.
- Snippet `registeredToolbar`: render `toolbarExtra` utama (jika ada) lalu `{#each $browserExtensions.toolbarExtras as X}<X {pane} {paneId} />{/each}`.
- Kondisi `NavBar extra`: `toolbarExtra ?? (($browserExtensions.toolbarExtra || $browserExtensions.toolbarExtras.length) ? registeredToolbar : undefined)`.
- Setelah `<div class="viewport">...</div>`, dalam `.browser-tab`: `{#each $browserExtensions.belowViewport as B}<B {pane} {paneId} />{/each}`. `.viewport` tetap `flex:1; min-height:0` sehingga panel di bawahnya mengambil tinggi tetap sendiri.

### B4. Stub folder `emulation/`

Buat berkas dengan signature final (bagian 2.3); komentar `// STUB: ditimpa oleh emulation-console-ui` pada isi stub:
- `types.ts`: tipe final `EmulationProfile`, `ConsoleEntry`.
- `profile.ts`: `isEmptyProfile`, `normalizeProfile`, `profileFromPreset` (stub: `normalizeProfile` mengembalikan `{}`; `isEmptyProfile` true; `profileFromPreset` mengembalikan `{}`).
- `consoleStore.ts`: `MAX_ENTRIES = 500`, `ConsoleStore`, `consoleFor` (implementasi writable sederhana cukup), `dropConsole`.
- `EmulationControls.svelte` dan `ConsolePanel.svelte`: props `{ pane: Tab; paneId: string }` (`$props`), markup kosong (`<span hidden></span>`).
- `index.ts`: ekspor komponen, tipe, `export * from './profile'`, `applyProfile` (`call('browser.profile.set', { sessionId, ...p })` dari `../../../lib/ipc`) dan `registerEmulation()` kosong (stub; TIDAK dipanggil oleh siapa pun sampai Wiring).

### B5. Verifikasi

- `cd frontend && npm run build` lulus.
- `npm run check` tidak menambah galat baru pada file yang diedit/dibuat.
- Tanpa registrasi, perilaku tab browser identik dengan sebelum Foundation.

## Syarat selesai

- `go build ./...` dan `cd frontend && npm run build` lulus.
- Semua simbol overview bagian 2 tersedia dengan signature tepat; stub ditandai `STUB`.
- Catatan commit menyebut semua file tiket lain yang diedit: `server.go`, `rewrite.go`, `handler.go`, `ws.go`, `cmd/shikigamid/wire_browser.go`, `extensions.ts`, `lifecycle.ts`, `BrowserTab.svelte`.

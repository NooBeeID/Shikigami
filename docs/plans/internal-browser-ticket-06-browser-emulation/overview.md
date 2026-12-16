# Overview: internal-browser-ticket-06-browser-emulation

Tiket: `docs/tickets/internal-browser-ticket-06-browser-emulation.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

Dokumen ini adalah desain BERSAMA. Plan per fitur hanya membaca overview ini dan tiket.

## 1. Ringkasan epic dan urutan eksekusi

Epic ini menambah emulasi perangkat pada halaman yang diproksi: spoof User-Agent (header keluar proxy + `navigator.userAgent`), emulasi touch, override `devicePixelRatio`, dan panel console (log + galat halaman) di tab browser. Sisi Go: RPC `browser.profile.set`, penyimpanan profil per sesi, penimpaan header, script bantu tambahan. Sisi frontend: `EmulationControls` (toolbar) dan `ConsolePanel` (di bawah viewport).

Urutan eksekusi:

1. Foundation `emulation-foundation` (plan: `00-foundation.md`): titik ekstensi Go dan frontend + stub berkas milik fitur. Syarat selesai: `go build ./...` dan `cd frontend && npm run build` lulus.
2. Fitur paralel: `emulation-proxy-helper` (Go) dan `emulation-console-ui` (frontend). Keduanya hanya bertemu pada kontrak bagian 2.
3. Wiring (satu agen): registrasi frontend di `browser/index.ts`, verifikasi sambungan Go, build guard.

### Keadaan kode yang ada (diverifikasi) dan KEKURANGAN titik ekstensi

Go (`internal/browserproxy`, module `github.com/NooBeeID/shikigami`):
- `session.go`: `Session{ID, Target}` dan `sessionStore` (mutex sendiri). `Server` (`server.go`) punya `sessions *sessionStore`, `lookupSession(id)`, `Close(id)` (idempoten; sesi terakhir menghentikan listener), `Addr()`.
- `handler.go`: `ServeHTTP` membangun `rewriteCtx{addr, sessionID, scheme, host}` lalu `serveHTTP` (permintaan keluar `out`, `out.Header = r.Header.Clone()`, `stripHopByHop`) atau `serveWebSocket` (`ws.go`, `hdr := r.Header.Clone()` ditulis manual ke upstream). HTML disunting `editHTML(buf, c, docPath)` di `rewrite.go`: blok `inject` = `<base>` + importmap + `<script>` dari `helper.js`. Script bantu dasar mengirim `{src:'shikigami-browser', sessionId, type:'nav', ...}`.
- `ipc.go`: `RegisterIPC` (browser.open/close); `allowlist_ipc.go`: `RegisterAllowlistIPC`. Pola wire: `cmd/shikigamid/wire_browser.go` (`RegisterModule("browser", ...)`, `d.Provide("browser.server", server)`), dan `wire_browser_allowlist.go` (modul terpisah memakai `d.Lookup`/`d.OnReady`). Kesalahan IPC: `ipc.Errorf(ipc.ErrInvalidParams|ErrNotFound|ErrInternal, fmt, ...)`; `srv.Register` panic bila method ganda.
- KEKURANGAN: tidak ada hook untuk (a) menimpa header `User-Agent`, (b) menyuntik script tambahan ke HTML, (c) menyimpan profil per sesi, (d) mendaftarkan method `browser.profile.set`. Foundation menambah titik panggilan minimal dan tipis (lihat bagian 4); ini penyimpangan sadar dari "tidak mengubah kode tiket 01-05" yang memang diizinkan tiket sebagai "titik ekstensi (Wiring)", dan WAJIB disebut di catatan commit.
- Profil disimpan di `profileStore` milik `Server` (field `emu`), BUKAN di struct `Session` (menghindari mengubah `session.go`); dibuang oleh `Server.Close`. Ini pengganti "disimpan di struktur sesi" pada tiket dengan efek sama.

Frontend (`frontend/src/modules/browser/`, Svelte 5 runes, TS ketat):
- `extensions.ts` (tiket 05) hanya menyimpan SATU `toolbarExtra` dan SATU `viewportWrapper`; slot itu sudah dipakai `ResponsiveToolbar`/`ViewportFrame` via `registerResponsive()`. Memanggil `registerToolbarExtra` lagi akan MENIMPA toolbar responsif. KEKURANGAN: perlu daftar tambahan + slot "di bawah viewport" + hook sesi + bus reload. Foundation menambahnya di `extensions.ts` (tanpa mengubah API lama) dan mengedit `BrowserTab.svelte`/`lifecycle.ts` minimal.
- `lifecycle.ts`: `ensureSession(tab)` -> `openFor(tabId, url, key)` memanggil `openBrowser` lalu `publish`; `sessionFor(tabId): Readable<{sessionId, proxyUrl} | null>` (sessionId tetap dipakai ulang bila origin sama, baru dibuat saat hydrate/ganti origin). `tab.sessionId` TIDAK dipakai untuk tab browser; ambil sesi runtime dari `sessionFor(pane.id)`.
- `messages.ts`: `subscribeNav` (dipasang `BrowserTab`) sudah memverifikasi `event.origin` = origin proxy, `source` = iframe, `data.src`, dan `sessionId` = sesi tab itu, lalu memanggil semua handler dari `onBrowserMessage(handler)` dengan `{sessionId, type, data}` (tipe apa pun). Handler hanya terpanggil untuk pesan tab yang cocok. `ConsolePanel` memakai `onBrowserMessage` dan menyaring `type` + `sessionId` miliknya.
- `layout/model.ts`: `BrowserConfig = { viewport?, locked?, profile?: Record<string, unknown> }` sudah ada. Jangan diubah. `EmulationProfile` (alias `type`) dapat diberikan ke `profile`; saat membaca, cast/normalisasi lewat `normalizeProfile`. `layout.updateTab(paneId, tabId, { browserConfig })` MENGGANTIKAN objek `browserConfig` utuh: pemanggil selalu merge dari tab TERBARU (`findTab(get(layout), t => t.id === tabId)?.browserConfig`), bukan dari props yang bisa basi.
- `responsive/presets.ts` (tiket 05, HANYA DIBACA): `findPreset(id)`/`PRESETS` memberi `{id, dpr, userAgent?, touch}`; preset `laptop`/`responsive` tanpa UA, touch false, dpr 1. Tabel cadangan lokal tidak diperlukan (field sudah lengkap); bila `findPreset` mengembalikan undefined, anggap profil kosong.
- `pane.browserConfig?.viewport?.preset` (string) mengindikasikan preset aktif; `ResponsiveToolbar` menulisnya.

## 2. Kontrak bersama

Bahasa: teks UI, komentar, dan galat pengguna dalam Indonesia; identifier Inggris. Tanpa dependensi baru. Tanpa unit test.

### 2.1 IPC daemon

`browser.profile.set {sessionId: string, userAgent?: string, touch?: boolean, dpr?: number} -> {}`

- `sessionId` kosong/tidak ada di params -> `ipc.ErrInvalidParams`. `sessionId` tak dikenal -> `ipc.ErrNotFound` ("sesi tidak dikenal").
- Semua field hilang/zero (`userAgent` kosong, `touch` false/hilang, `dpr` 0/hilang) = menghapus emulasi sesi.
- `dpr` bila ada dan bukan 0 harus `> 0 && <= 5` (bukan NaN/Inf) -> selain itu `ErrInvalidParams`. `userAgent` maks 512 karakter (hitung rune) dan tanpa karakter kontrol (`< 0x20` atau `0x7f`, termasuk CR/LF) -> `ErrInvalidParams`.
- Didaftarkan lewat `RegisterEmulationIPC(srv, s)` (di `emulation.go`), dipanggil dari `cmd/shikigamid/wire_browser.go` (Foundation menambah satu baris).

### 2.2 Go (`internal/browserproxy`)

```go
// emulation.go  (milik emulation-proxy-helper; Foundation menulis versi awal yang sudah berfungsi untuk penyimpanan)
type Profile struct {
    UserAgent string  // kosong = tidak menimpa
    Touch     bool
    DPR       float64 // 0 = tidak menimpa
}
func (p Profile) IsZero() bool

var (
    ErrSessionNotFound = errors.New("browserproxy: sesi tidak dikenal")
    ErrInvalidProfile  = errors.New("browserproxy: profil emulasi tidak valid")
)

// profileStore: nilai nol siap pakai (lazy map). Aman konkurensi (sync.RWMutex sendiri).
type profileStore struct { /* mu sync.RWMutex; m map[string]Profile */ }
func (ps *profileStore) set(sessionID string, p Profile) // Profile zero = hapus
func (ps *profileStore) get(sessionID string) (Profile, bool)
func (ps *profileStore) delete(sessionID string)

func validateProfile(p Profile) error                     // aturan 2.1, membungkus ErrInvalidProfile dengan %w
func (s *Server) SetProfile(sessionId string, p Profile) error // validasi; ErrSessionNotFound bila !lookupSession; set ke s.emu
func (s *Server) profileFor(sessionId string) (Profile, bool)
// applyProfileHeaders: bila profil punya UserAgent, set header "User-Agent" request keluar.
func (s *Server) applyProfileHeaders(r *http.Request, sessionId string)
// applyProfileToHeader: logika yang sama untuk http.Header mentah (dipakai ws.go).
func (s *Server) applyProfileToHeader(h http.Header, sessionId string)
// emulationInject mengembalikan "<script>...</script>" SELALU (console/error forwarding aktif walau profil kosong),
// berisi helper_emulation.js dengan konfigurasi tersuntik. Tidak pernah mengembalikan string kosong.
func (s *Server) emulationInject(sessionId string) string
func RegisterEmulationIPC(srv *ipc.Server, s *Server)
```

Field `emu profileStore` ada di `Server` (ditambah Foundation di `server.go`); `Server.Close` memanggil `s.emu.delete(sessionID)` (Foundation). `rewriteCtx` mendapat field `emuScript string` (Foundation); `editHTML` menambahkannya SETELAH `<script>` script bantu dasar di blok `inject` (Foundation); `serveHTTP` mengisi `c.emuScript = h.s.emulationInject(c.sessionID)` sebelum `editHTML` (Foundation).

Konfigurasi ke halaman: `helper_emulation.js` berisi tepat satu placeholder literal `__SHIKIGAMI_EMU_CONFIG__` yang dipakai sebagai ekspresi objek, mis. `var CFG = __SHIKIGAMI_EMU_CONFIG__;`. `emulationInject` mengganti placeholder itu dengan JSON `{"sessionId":"...","userAgent":"...","touch":true,"dpr":3}` (field profil hanya bila ada) yang di-escape aman untuk tag script: ganti `</` -> `<\/`, `<!--` -> `<\!--`, `-->` -> `--\>`, U+2028 -> ` `, U+2029 -> ` ` (json.Marshal sudah meng-escape `<`,`>`,`&` sebagai `<` dsb. bila encoder default dipakai; tetap tambahkan penggantian U+2028/2029 dan `<!--`). Seluruh script dibungkus IIFE + try/catch.

Pesan `postMessage` helper -> frontend (tipe sudah dikenal verifikasi `messages.ts`):

```
{src:'shikigami-browser', sessionId, type:'console', level:'log'|'warn'|'error', args:string[]}
{src:'shikigami-browser', sessionId, type:'error', message:string, stack:string}
```
Dikirim `parent.postMessage(msg, '*')`; hanya objek terstruktur ini; tidak menyentuh `window.go`/`window.runtime`. Batas: 20 argumen, 2000 karakter per argumen, maks 100 pesan/detik (kelebihan dibuang, satu entri `warn` ringkasan per jendela).

### 2.3 Frontend (`frontend/src/modules/browser/emulation/`)

```ts
// index.ts (milik emulation-console-ui)
export { default as EmulationControls } from './EmulationControls.svelte';
export { default as ConsolePanel } from './ConsolePanel.svelte';
export type { EmulationProfile, ConsoleEntry } from './types';   // lihat di bawah; tipe didefinisikan di types.ts agar tidak siklik
export function applyProfile(sessionId: string, p: EmulationProfile): Promise<void>; // call('browser.profile.set', { sessionId, ...p }); galat dilempar
export function registerEmulation(): void; // idempoten; lihat 2.4
export * from './profile';
```

Berkas tambahan dalam folder `emulation/` (tiket memiliki seluruh folder; semuanya milik `emulation-console-ui`):

```ts
// types.ts
export type EmulationProfile = { userAgent?: string; touch?: boolean; dpr?: number };
export type ConsoleEntry = { level: 'log' | 'warn' | 'error'; text: string; ts: number };

// profile.ts (fungsi murni, tanpa Svelte/DOM)
import type { EmulationProfile } from './types';
export function isEmptyProfile(p: EmulationProfile | undefined | null): boolean; // tanpa UA, touch falsy, dpr falsy/<=0
export function normalizeProfile(raw: unknown): EmulationProfile;               // buang field tidak valid (UA >512 / kontrol, dpr di luar (0,5], bukan boolean)
export function profileFromPreset(presetId: string | undefined): EmulationProfile; // dari findPreset (responsive/presets, baca saja); kosong untuk laptop/responsive/undefined/tak dikenal. dpr hanya bila != 1.

// consoleStore.ts (state per tab; mengumpulkan entri)
import type { Readable, Writable } from 'svelte/store';
export const MAX_ENTRIES = 500;
export interface ConsoleStore {
  entries: Readable<ConsoleEntry[]>;
  errorCount: Readable<number>;     // jumlah entri level 'error' yang masih tersimpan
  open: Writable<boolean>;          // panel terbuka (default false)
  push(e: ConsoleEntry): void;      // buang yang tertua bila > MAX_ENTRIES
  clear(): void;
}
export function consoleFor(tabId: string): ConsoleStore;  // satu instance per tab, dibuat malas
export function dropConsole(tabId: string): void;
```

Props komponen (sesuai `ToolbarExtraComponent` di `extensions.ts`): `EmulationControls` dan `ConsolePanel` keduanya `{ pane: Tab; paneId: string }`. `EmulationControls` memuat tombol toggle console (menulis `consoleFor(pane.id).open`, menampilkan `errorCount`); `ConsolePanel` membaca store yang sama dan merender panel hanya bila `open`.

Pembagian peran: `ConsolePanel` (selalu ter-mount di bawah viewport) memasang `onBrowserMessage` (dari `../messages`), menerima `type` `console`/`error` dengan `sessionId` sama dengan `get(sessionFor(pane.id))?.sessionId`, dan `push` ke `consoleFor(pane.id)`. Origin sudah diverifikasi `subscribeNav` (lihat atas); panel tetap memeriksa `sessionId` dan bentuk data (level valid, `args` array string, dipotong 2000 karakter/argumen, `text = args.join(' ')`; `error` -> level `error`, `text = message + (stack ? '\n' + stack : '')`). Teks dirender sebagai teks biasa (tanpa `{@html}`). Listener dilepas di `onDestroy`. Hindari render ketika `open` false.

`EmulationControls`:
- Pantau `pane.browserConfig?.viewport?.preset`; lacak nilai sebelumnya. HANYA saat preset BERUBAH (bukan saat mount awal): hitung `profileFromPreset(preset)`, tulis ke `browserConfig.profile` (merge dari tab terbaru; profil kosong -> hapus field `profile`), lalu bila sesi runtime ada: `applyProfile(sessionId, profile)`; terakhir `requestBrowserReload(pane.id)` (dari `../extensions`). Galat `applyProfile` -> pesan galat kecil di toolbar, tab tidak crash.
- Toggle manual Touch dan input DPR opsional: mengubah profil saat ini (dibaca dari `normalizeProfile(pane.browserConfig?.profile)`), menyimpan, `applyProfile`, reload.
- Ikon info + tooltip persis: "Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi."
- Hydrate: TIDAK diterapkan oleh komponen; diterapkan oleh session hook (2.4) sebelum iframe dimuat.

### 2.4 Titik ekstensi frontend (dibuat Foundation di `extensions.ts`, tambahan di atas API lama)

```ts
export interface BrowserExtensions {          // field lama dipertahankan
  toolbarExtra: ToolbarExtraComponent | null;
  viewportWrapper: ViewportWrapperComponent | null;
  toolbarExtras: ToolbarExtraComponent[];     // BARU: dirender sesudah toolbarExtra utama
  belowViewport: ToolbarExtraComponent[];     // BARU: dirender di bawah <div class="viewport">
}
export function addToolbarExtra(c: ToolbarExtraComponent): () => void;   // idempoten per komponen; mengembalikan unregister
export function addBelowViewport(c: ToolbarExtraComponent): () => void;

export type SessionHook = (tab: Tab, session: { sessionId: string; proxyUrl: string }) => Promise<void> | void;
export function registerSessionHook(h: SessionHook): () => void;
export function runSessionHooks(tab: Tab, session: { sessionId: string; proxyUrl: string }): Promise<void>; // dijalankan berurutan; galat tiap hook ditelan (console.warn)

export function requestBrowserReload(tabId: string): void;
export function onBrowserReloadRequest(tabId: string, fn: () => void): () => void;
```

`registerEmulation()` (di `emulation/index.ts`, dipanggil Wiring) melakukan: `addToolbarExtra(EmulationControls)`, `addBelowViewport(ConsolePanel)`, `registerSessionHook(async (tab, s) => { const p = normalizeProfile(tab.browserConfig?.profile); if (!isEmptyProfile(p)) await applyProfile(s.sessionId, p); })`. Idempoten (guard modul).

`lifecycle.ts` (Foundation, edit minimal): `openFor` menerima `tab` dan memanggil `await runSessionHooks(tab, s)` tepat setelah `openBrowser(url)` berhasil dan SEBELUM pengecekan generasi + `publish`, sehingga profil terpasang sebelum iframe memuat. `BrowserTab.svelte` (Foundation): merender `toolbarExtras` dan `belowViewport`, dan berlangganan `onBrowserReloadRequest(tabId, onReload)` (lepas di `onDestroy`).

### 2.5 Konvensi

- Pesan `postMessage`, IPC, dan nama simbol persis seperti di atas; jangan mengubah signature.
- Go: gofmt, galat dibungkus `%w`, tanpa panic pada input luar.
- Svelte 5 runes, TS ketat, gaya memakai variabel CSS `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent` dengan fallback; ikon SVG inline kecil.
- Bersihkan listener/timer pada `onDestroy`.

## 3. Daftar fitur

### emulation-proxy-helper
- Scope: `emulation.go` penuh (Profile, validasi, `SetProfile`, `profileFor`, `applyProfileHeaders`/`applyProfileToHeader`, `emulationInject` dengan serialisasi konfigurasi aman, `RegisterEmulationIPC` untuk `browser.profile.set`) dan `helper_emulation.js` (override `navigator.userAgent`/`appVersion`/`platform`, `maxTouchPoints`, `ontouchstart`, `devicePixelRatio`, terjemahan mouse -> touch event, pembungkus console + `error`/`unhandledrejection` lewat `postMessage`, batas laju/ukuran, try/catch di semua override). Menimpa seluruh isi stub Foundation dengan tetap mempertahankan simbol bagian 2.2. Memenuhi seluruh acceptance criteria fitur ini pada tiket.
- ownedPaths: `internal/browserproxy/emulation.go`, `internal/browserproxy/helper_emulation.js`.

### emulation-console-ui
- Scope: `EmulationControls.svelte`, `ConsolePanel.svelte`, `index.ts` (ekspor, `applyProfile`, `registerEmulation`), serta `types.ts`, `profile.ts`, `consoleStore.ts` (bagian 2.3). Memenuhi seluruh acceptance criteria fitur ini pada tiket.
- ownedPaths: `frontend/src/modules/browser/emulation/EmulationControls.svelte`, `frontend/src/modules/browser/emulation/ConsolePanel.svelte`, `frontend/src/modules/browser/emulation/index.ts`, `frontend/src/modules/browser/emulation/types.ts`, `frontend/src/modules/browser/emulation/profile.ts`, `frontend/src/modules/browser/emulation/consoleStore.ts`.

## 4. Foundation

Ada (`hasFoundation=true`): `emulation-foundation`. Plan: `00-foundation.md`. Isi:

Go (titik ekstensi minimal, dicatat di commit):
- `internal/browserproxy/emulation.go` (versi awal fungsional untuk penyimpanan, stub untuk validasi/inject/IPC) dan `helper_emulation.js` (stub komentar + placeholder), dengan `//go:embed helper_emulation.js`.
- `server.go`: field `emu profileStore`, `Server.Close` memanggil `s.emu.delete`.
- `rewrite.go`: field `rewriteCtx.emuScript`; `editHTML` menambahkan `c.emuScript` ke `inject`.
- `handler.go`: `h.s.applyProfileHeaders(out, c.sessionID)` di `serveHTTP`; `c.emuScript = h.s.emulationInject(c.sessionID)` sebelum `editHTML`.
- `ws.go`: `h.s.applyProfileToHeader(hdr, c.sessionID)` setelah `hdr := r.Header.Clone()`.
- `cmd/shikigamid/wire_browser.go`: satu baris `browserproxy.RegisterEmulationIPC(srv, server)`.

Frontend:
- `extensions.ts` (bagian 2.4), `lifecycle.ts` (`runSessionHooks`), `BrowserTab.svelte` (render `toolbarExtras`/`belowViewport`, langganan reload).
- Stub dengan signature tepat: `emulation/types.ts` (tipe final), `profile.ts`, `consoleStore.ts`, `EmulationControls.svelte`, `ConsolePanel.svelte`, `index.ts`. Fitur pemilik MENIMPA seluruh isi stub.

Syarat selesai: `go build ./...` dan `cd frontend && npm run build` lulus; semua simbol bagian 2 tersedia; perilaku tanpa registrasi identik dengan sebelum epic (stub `emulationInject` mengembalikan `<script></script>`; header tidak berubah).

## 5. Wiring checklist

Dikerjakan satu agen setelah kedua fitur selesai:

1. Go: pastikan tidak ada komentar `STUB` tersisa di `emulation.go`/`helper_emulation.js`; `rewrite.go` (`emuScript`), `handler.go` (`applyProfileHeaders`, `emulationInject`), `ws.go` (`applyProfileToHeader`), `server.go` (`emu`, hapus di `Close`), dan `cmd/shikigamid/wire_browser.go` (`RegisterEmulationIPC`) tersambung; tidak ada nama method ganda (`browser.profile.set` terdaftar sekali). Perbaiki mismatch nama simbol seminimal mungkin di sisi pemanggil.
2. Frontend: `frontend/src/modules/browser/index.ts`: tambah `import { registerEmulation } from './emulation';` dan panggil `registerEmulation();` SETELAH `registerResponsive();` (agar toolbar responsif tetap di depan). Tidak ada perubahan lain di file itu.
3. Konsistensi: `EmulationControls` dirender lewat `toolbarExtras` di `NavBar.extra`; `ConsolePanel` lewat `belowViewport` di bawah `.viewport`; hook sesi menerapkan `browserConfig.profile` sebelum iframe memuat; `requestBrowserReload` memuat ulang iframe tanpa membuat sesi baru.
4. Tidak ada edit pada `layout/model.ts`, `lib/stores/layout.ts`, `persist/*`, `NavBar.svelte`, `client.ts`, `messages.ts`, `responsive/*`, `main.ts`, `modules/terminal/`, `modules/settings/`, `modules/browser/detect/`.
5. Jalankan build guard (bagian 6). Verifikasi manual tiket (buka tab browser ke dev server lokal, pilih iPhone, periksa UA/touch/DPR lewat `console.log` dan panel; pilih Laptop dan pastikan emulasi hilang; header `User-Agent` terlihat di server dev; restart/hydrate menerapkan profil tanpa aksi; tooltip) dicatat sebagai `deferredManual` bila app tidak dapat dijalankan.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` (root repo); opsional informatif `go vet ./internal/browserproxy/ ./cmd/shikigamid/`.
- `cd frontend && npm run build`; lalu `npm run check` (svelte-check) informatif: tidak boleh menambah galat baru pada file milik epic ini.

## 7. Aturan paralel

- Tiap agen hanya menyentuh ownedPaths fiturnya (bagian 3). Jangan menyentuh path fitur lain maupun file bersama/wiring/Foundation (`server.go`, `handler.go`, `rewrite.go`, `ws.go`, `session.go`, `ipc.go`, `allowlist*.go`, `helper.js`, `errorpage.go`, `cmd/shikigamid/*`, `browser/index.ts`, `extensions.ts`, `lifecycle.ts`, `BrowserTab.svelte`, `NavBar.svelte`, `messages.ts`, `client.ts`, `responsive/*`, `detect/*`, `layout/*`, `lib/stores/layout.ts`, `persist/*`, `main.ts`).
- Pakai simbol bersama persis seperti bagian 2; jangan mengubah signature. Kebutuhan perubahan di luar ownedPaths ditulis di catatan hasil (diselesaikan Wiring), bukan diedit.
- `emulation-proxy-helper` tidak menyentuh `frontend/`; `emulation-console-ui` tidak menyentuh `internal/` atau `cmd/`.
- Tanpa dependensi baru, tanpa unit test. Setelah pekerjaan sendiri: fitur Go menjalankan `go build ./...`; fitur frontend menjalankan `cd frontend && npm run build`.

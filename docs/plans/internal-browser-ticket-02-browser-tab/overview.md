# Overview: internal-browser-ticket-02-browser-tab

Tiket: `docs/tickets/internal-browser-ticket-02-browser-tab.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

Dokumen ini adalah desain BERSAMA. Plan per fitur hanya membaca overview ini dan tiket.

## 1. Ringkasan epic dan urutan eksekusi

Tiket 1 (sudah merge) menyediakan proxy Go, IPC `browser.open`/`browser.close`, pane kind `browser`, dan `BrowserTab.svelte` minimal. Epic ini murni FRONTEND: menyempurnakan tab itu (riwayat back/forward/reload/stop, address bar mengikuti halaman, indikator memuat/galat, buka di browser sistem, kunci tab, `openBrowserTab(url)` dengan dedupe, persistensi `url`/`browserConfig` lintas restart, penangguhan iframe di tab non-aktif, `browser.close` saat tab ditutup). Tidak ada perubahan Go.

Urutan eksekusi:

1. Foundation: `tab-foundation` (tipe `BrowserConfig`, `updateTab` di model + store layout, hydrate `browserConfig`, dan STUB berkas milik fitur agar kedua fitur bisa build paralel). Plan: `00-foundation.md`. Harus selesai dengan `npm run build` lulus sebelum fitur paralel.
2. Fitur paralel (ownedPaths tidak beririsan): `browser-history-nav` dan `browser-tab-lifecycle`.
3. Wiring (satu agen): ekspor di `index.ts`, palette memakai `openBrowserTab`, verifikasi sambungan, build guard penuh.

### Keadaan kode yang ada (diverifikasi)

- `frontend/src/modules/browser/` berisi: `index.ts` (`registerPaneKind('browser')` + aksi palette `browser.open-url`), `client.ts` (`openBrowser`, `closeBrowser`, `normalizeUrl(input): string` versi LAMA yang mengembalikan `''` bila kosong, `hostOf`), `BrowserTab.svelte` (props `{pane, paneId, visible, toolbarExtra?, viewportWrapper?}` snippet Svelte 5; address bar + tombol Go; handler `message` terverifikasi hanya untuk `title`; `onDestroy` memanggil `closeBrowser`). `client.ts` BUKAN milik epic ini: jangan diubah. `normalizeUrl` baru di `tabs.ts` adalah fungsi lain (mengembalikan `string | null`); jangan impor yang lama dari `client.ts` di kode baru.
- `layout/model.ts`: `PaneKind` sudah memuat `'browser'`; `Tab.url`, `NewLeaf.url`, `makeLeaf` (menyalin `url`), `sameContent` (dedupe browser dengan `url` persis sama) SUDAH ada dari tiket 1. `Tab.browserConfig`/`BrowserConfig`/`updateTab` BELUM ada. Tersedia: `findTab(doc, pred)`, `allTabs(doc)`, `findLeaf`, `activeTab`, `renameTab`, `activateTab`, `setFocus`.
- `lib/stores/layout.ts`: `layout` (store dengan `openPane`, `activateTab(paneId, tabId)` yang sekaligus memfokuskan pane, `setFocus`, `renameTab`, `closeTab`, `leaves`, `serialize`, `hydrate`). `updateTab` BELUM ada.
- `modules/persist/hydrate.ts`: `hydrateTab` menyalin kunci string whitelist `STR_KEYS` (sudah memuat `sessionId` dan `url`) dan beberapa field lain; `browserConfig` belum disalin. `persist/register.ts` hanya membungkus pane `terminal`. Keputusan desain: TIDAK ada wrapper pane untuk `browser` (semua logika di dalam `BrowserTab.svelte`).
- `layout/panes/hosts.ts`: komponen pane di-mount SEKALI per tab (`ensureHost`) dan hidup selama tab ada di layout; berpindah pane/drag hanya memindahkan elemen DOM host (`attachHost`), tidak unmount. `releaseHost` (unmount -> `onDestroy`) hanya terjadi saat tab hilang dari layout (ditutup, pane ditutup, atau layout diganti lewat hydrate/switchGroup). Props komponen diperbarui lewat `update(pane, paneId, visible)`, jadi `pane`, `paneId`, `visible` reaktif. Catatan: memindahkan elemen DOM yang berisi iframe membuat browser memuat ulang iframe itu; dapat diterima, sesi proxy tidak ditutup.
- Drag pane/tab: `LayoutArea.svelte` sudah memberi `body.pane-dragging .pane-host { pointer-events: none }`, jadi iframe tidak menelan event drag; JANGAN menambah mekanisme lain, cukup tidak menimpa `pointer-events` pada iframe/ancestor-nya dengan nilai yang melawan aturan itu.
- Toast: `showToast(text, 'error')` dari `frontend/src/modules/openfolder/toast-store.ts`.
- Buka di browser sistem: `openUrl(url)` ada di `frontend/src/modules/terminal/links.ts` (mengimpor modul xterm; untuk menghindari siklus/berat impor, SALIN perilakunya, jangan impor): `window.runtime?.BrowserOpenURL` bila ada, kalau tidak `window.open(url,'_blank','noopener')`.
- Script bantu Go (`internal/browserproxy/helper.js`) melaporkan `url` ASLI target (`scheme://host/path`), bukan ruang proxy. Konversi proxy->asli di `messages.ts` bersifat defensif.
- Ikon: tidak ada pustaka ikon; repo memakai SVG inline kecil (`<svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3">`, contoh di `layout/PaneHeader.svelte`). Gaya: variabel CSS `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent`, `--danger` (dengan fallback seperti di `BrowserTab.svelte`).

## 2. Kontrak bersama

Semua file di `frontend/src/modules/browser/` kecuali dinyatakan lain. Bahasa: teks UI dan komentar Indonesia; identifier Inggris. Svelte 5 (runes, `$props`, snippet).

### 2.1 Tipe layout (dibuat Foundation di `layout/model.ts`)

```ts
export interface BrowserConfig {
  viewport?: { preset: string; width: number; height: number; rotated: boolean; zoom: number | string };
  locked?: boolean;
  profile?: Record<string, unknown>;
}
// Tab dan NewLeaf: browserConfig?: BrowserConfig
export type TabPatch = Partial<Pick<Tab, 'url' | 'title' | 'browserConfig'>>;
export function updateTab(doc: LayoutDoc, paneId: string, tabId: string, patch: TabPatch): LayoutDoc
// store: layout.updateTab(paneId: string, tabId: string, patch: TabPatch): void
```
`updateTab` hanya menerapkan kunci `url`/`title`/`browserConfig` yang ada di `patch` (bukan `undefined`); mengembalikan `doc` yang SAMA bila tidak ada perubahan nilai (agar autosave tidak banjir). `browserConfig` di patch menggantikan utuh objek lama; pemanggil bertanggung jawab merge (`{ ...tab.browserConfig, locked }`).

Hydrate (Foundation): untuk `kind === 'browser'`, `browserConfig` disalin bila objek biasa JSON-aman (lolos `JSON.parse(JSON.stringify(x))` dan bukan array), selain itu dibuang; `sessionId` hasil hydrate dibuang. Kind lain tidak berubah.

### 2.2 `history.ts` (milik browser-history-nav; murni, tanpa DOM/IPC)

Persis seperti tiket:
```ts
export interface HistoryEntry { url: string; title: string }
export interface TabHistory { entries: HistoryEntry[]; index: number }   // index -1 bila kosong
export const MAX_ENTRIES = 100
export function emptyHistory(): TabHistory
export function push(h: TabHistory, e: HistoryEntry): TabHistory   // buang forward; url sama dengan entri aktif = ganti title saja; potong entri tertua > MAX_ENTRIES
export function replace(h: TabHistory, e: HistoryEntry): TabHistory
export function back(h: TabHistory): TabHistory
export function forward(h: TabHistory): TabHistory
export function canBack(h: TabHistory): boolean
export function canForward(h: TabHistory): boolean
export function current(h: TabHistory): HistoryEntry | null
export function historyFor(tabId: string): Readable<TabHistory> & {
  push(e: HistoryEntry): void; replace(e: HistoryEntry): void;
  back(): void; forward(): void; reset(): void;
}
export function dropHistory(tabId: string): void
```
`historyFor(tabId)` mengembalikan store yang sama untuk `tabId` yang sama (Map modul). Hanya memori.

### 2.3 `messages.ts` (milik browser-history-nav)

```ts
export type NavMessage = { src: 'shikigami-browser'; sessionId: string; type: 'nav'; url: string; title: string }
export function subscribeNav(opts: {
  getSessionId: () => string | undefined;
  getProxyOrigin: () => string | undefined;          // 'http://127.0.0.1:<port>'
  getSource?: () => Window | null | undefined;       // iframe.contentWindow; bila mengembalikan Window, event.source harus sama
  onNav: (m: { url: string; title: string }) => void;
}): () => void                                        // unsubscribe idempoten
export function onBrowserMessage(handler: (m: { sessionId: string; type: string; data: unknown }) => void): () => void
```
(`getSource` adalah tambahan opsional agar aturan `event.source === iframe.contentWindow` bisa diterapkan; BrowserTab mengirim `() => iframeEl?.contentWindow`.) Semua pesan yang lolos verifikasi dasar (origin, `src`, `sessionId`, `type` string) diteruskan ke handler `onBrowserMessage`; hanya `type === 'nav'` dengan `url` http/https yang memanggil `onNav`. `title` dipotong 200. `url` berbentuk proxy (`<proxyOrigin>/p/<sessionId>/<seg>/<rest>`, `seg` = `host[:port]` atau `https~host[:port]`) dikonversi ke `scheme://host[:port]/rest` (+query/hash): `https~` -> `https`, selain itu `http`. Tanpa log berisik.

### 2.4 `NavBar.svelte` (milik browser-history-nav)

Props (Svelte 5 `$props`):
```ts
{
  tabId: string; url: string; loading: boolean; error: string | null;
  canBack: boolean; canForward: boolean; locked: boolean;
  onBack(): void; onForward(): void; onReload(): void; onStop(): void;
  onNavigate(url: string): void;     // sudah dinormalisasi (string http/https valid)
  onOpenExternal(): void; onToggleLock(): void; onRetry(): void;
  extra?: Snippet;                   // dirender di toolbar setelah tombol-tombol; BrowserTab mengirim toolbarExtra
}
```
NavBar merender toolbar (Back, Forward, Reload/Stop, address bar, Buka di browser sistem, Kunci dengan `aria-pressed`, lalu `{@render extra?.()}`), strip indikator memuat (bar tipis), dan baris galat + tombol "Coba lagi" bila `error`. Normalisasi input memakai `normalizeUrl` dari `./tabs` (nilai `null` -> galat inline "URL tidak valid", tanpa `onNavigate`). NavBar mengimpor hanya `normalizeUrl` dari `tabs.ts`; `tabs.ts` TIDAK boleh mengimpor `NavBar`.

### 2.5 `tabs.ts` (milik browser-tab-lifecycle)

```ts
export function normalizeUrl(input: string): string | null
export function dedupeKey(url: string): string | null   // URL ternormalisasi, tanpa fragment, tanpa '/' penutup bila path kosong (path non-kosong dibiarkan)
export function findBrowserTab(url: string): { paneId: string; tabId: string } | null   // baca layout via get(layout); banding dedupeKey(tab.url)
export function openBrowserTab(url: string, opts?: { workspaceId?: string; projectId?: string }): string | null
```
`normalizeUrl`: trim; ada scheme `://` -> hanya `http:`/`https:` (selain itu `null`); tanpa `://`: `javascript:`/`data:`/`file:`/`mailto:` dsb ditolak (`null`), `localhost`, `127.0.0.1`, `[::1]`, dan host:port angka -> `http://`, selain itu `https://`; kosong/tak parsable -> `null`. Hasil memakai `new URL(...).href` agar terkanonisasi. `openBrowserTab` tidak valid -> `showToast('URL tidak valid: ...','error')` dan `null`; ada -> `layout.activateTab(paneId, tabId)` + `layout.setFocus(paneId)` dan return `paneId`; baru -> `layout.openPane({ kind:'browser', url, title: host, workspaceId, projectId })` dan return id pane. Tidak mengimpor `lifecycle.ts`.

### 2.6 `lifecycle.ts` (milik browser-tab-lifecycle)

```ts
export function ensureSession(tab: Tab): Promise<{ sessionId: string; proxyUrl: string }>
export function releaseSession(tabId: string): Promise<void>      // idempoten; browser.close tepat sekali per sesi
export function sessionFor(tabId: string): Readable<{ sessionId: string; proxyUrl: string } | null>
export function shouldSuspend(visible: boolean, locked: boolean): boolean   // !visible && !locked
export function openExternal(url: string): void                   // salinan perilaku openUrl terminal/links.ts
```
Memakai `openBrowser`/`closeBrowser` dari `./client`. Store runtime di modul, kunci `tab.id`, TIDAK ditulis ke layout. `ensureSession` selalu memanggil `browser.open` untuk `tab.url` dan mengabaikan `tab.sessionId`; bila sesi runtime untuk `tab.id` sudah ada dan `tab.url` host-nya sama, boleh dipakai ulang (lihat plan fitur); pemanggilan bersamaan untuk tab sama berbagi satu promise.

### 2.7 `BrowserTab.svelte` (milik browser-tab-lifecycle)

Props tetap `{pane, paneId, visible, toolbarExtra?, viewportWrapper?}` (kontrak tiket 1 TIDAK berubah). Merangkai `NavBar`, `historyFor(pane.id)`, `subscribeNav`, `ensureSession`/`releaseSession`, penangguhan iframe, `layout.updateTab`. Slot `toolbarExtra` diteruskan ke `NavBar` sebagai `extra`; `viewportWrapper` tetap membungkus iframe seperti sekarang.

### 2.8 `index.ts` (Wiring)

Menambah `export { openBrowserTab, findBrowserTab, normalizeUrl } from './tabs'`, `export { historyFor } from './history'`, `export type { TabHistory, HistoryEntry } from './history'`. Jangan mengubah `registerPaneKind('browser', ...)`. Konflik nama: `index.ts` kini mengimpor `normalizeUrl` dari `./client` untuk aksi palette; gunakan alias saat mengekspor/mengimpor versi baru.

### 2.9 Konvensi

- Svelte 5 runes; TypeScript ketat (`npm run check` tidak boleh menambah galat).
- Nama store runtime per tab memakai `Map<string, ...>` di modul; selalu bersihkan saat tab ditutup (`dropHistory`, `releaseSession`).
- Tidak ada dependensi baru di `frontend/package.json`. Tidak ada unit test.

## 3. Daftar fitur

### browser-history-nav
- Scope: riwayat navigasi murni + store per tab (`history.ts`), listener pesan terverifikasi + konversi URL proxy->asli + hook `onBrowserMessage` (`messages.ts`), dan komponen `NavBar.svelte` (back/forward/reload/stop, address bar yang tidak menimpa teks yang sedang diedit, normalisasi input, buka di browser sistem, kunci, indikator memuat/galat + Coba lagi, container slot `extra`). Menjamin semua acceptance criteria fitur ini pada tiket.
- ownedPaths: `frontend/src/modules/browser/history.ts`, `frontend/src/modules/browser/messages.ts`, `frontend/src/modules/browser/NavBar.svelte`.

### browser-tab-lifecycle
- Scope: `tabs.ts` (normalizeUrl/dedupe/openBrowserTab), `lifecycle.ts` (ensureSession/releaseSession/sessionFor/shouldSuspend/openExternal), dan integrasi `BrowserTab.svelte`: perakitan NavBar/history/messages, `layout.updateTab` (debounce ringan) untuk `url`/`title`, kunci tab merge ke `browserConfig`, penangguhan iframe (debounce ~150 ms, tab terkunci tidak ditangguhkan, muat ulang saat terlihat), timeout muat 30 s, keadaan kosong, penutupan sesi + `dropHistory` saat destroy.
- ownedPaths: `frontend/src/modules/browser/tabs.ts`, `frontend/src/modules/browser/lifecycle.ts`, `frontend/src/modules/browser/BrowserTab.svelte`.

(`tab-foundation` bukan fitur paralel; lihat bagian 4.)

## 4. Foundation

Ada (`hasFoundation=true`): `tab-foundation`. Plan: `docs/plans/internal-browser-ticket-02-browser-tab/00-foundation.md`. Mencakup, karena file-file ini bersama dan dibutuhkan agar build paralel lulus:
- `frontend/src/modules/layout/model.ts`: `BrowserConfig`, `Tab.browserConfig`, `NewLeaf.browserConfig`, `makeLeaf` menyalin `browserConfig`, `TabPatch`, `updateTab`.
- `frontend/src/lib/stores/layout.ts`: `layout.updateTab` di interface dan implementasi.
- `frontend/src/modules/persist/hydrate.ts`: hydrate `browserConfig` + buang `sessionId` untuk kind browser.
- STUB berkas milik fitur (hanya agar kedua fitur bisa saling impor dan build): `history.ts`, `messages.ts`, `NavBar.svelte`, `tabs.ts`, `lifecycle.ts` sesuai signature bagian 2. Fitur pemilik MENIMPA seluruh isi stub.

Syarat selesai: `cd frontend && npm run build` lulus dan seluruh simbol bagian 2 tersedia dengan signature tepat.

## 5. Wiring checklist

Dikerjakan satu agen setelah kedua fitur selesai:

1. Pastikan tidak ada stub tersisa: `history.ts`, `messages.ts`, `NavBar.svelte`, `tabs.ts`, `lifecycle.ts` adalah versi final fitur (tidak ada komentar `STUB`).
2. `frontend/src/modules/browser/index.ts`: tambah ekspor bagian 2.8. Aksi palette `browser.open-url`: ganti `layout.openPane(...)` dengan `openBrowserTab(raw)` (sehingga normalisasi/dedupe konsisten; bila `null`, toast sudah ditampilkan); hapus impor yang tidak terpakai (`layout`, `normalizeUrl` lama dari `./client`) hanya bila benar-benar tak terpakai. JANGAN mengubah `registerPaneKind`.
3. Konsistensi lintas fitur: props `NavBar` yang dipakai `BrowserTab.svelte` cocok dengan definisi final NavBar; `subscribeNav`/`historyFor` dipanggil sesuai signature final; `extra` menerima `toolbarExtra`; slot `viewportWrapper` masih membungkus iframe.
4. Tidak ada edit pada `persist/register.ts` (tidak perlu wrapper), `main.ts`, `modules/terminal/`, `modules/settings/`, `internal/`, `cmd/`.
5. Jalankan seluruh build guard (bagian 6). Verifikasi manual (jalankan app: `openBrowserTab` dari palette, navigasi link/SPA, back/forward/reload/stop, pindah tab -> iframe ditangguhkan lalu dimuat ulang, kunci tab, restart -> tab pulih dengan sesi baru, buka di browser sistem, zoom/fokus/drag&drop tak berubah) dicatat sebagai `deferredManual` bila app tidak dapat dijalankan.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` (dari root repo; tidak ada perubahan Go, harus tetap lulus).
- `cd frontend && npm run build`; lalu `npm run check` (svelte-check) sebagai informatif: kegagalan yang sudah ada sebelum perubahan tidak dihitung, tetapi tidak boleh menambah galat baru pada file milik epic ini.

## 7. Aturan paralel

- Tiap agen hanya menyentuh ownedPaths fiturnya (bagian 3). Jangan menyentuh path fitur lain maupun file bersama/wiring (`layout/model.ts`, `lib/stores/layout.ts`, `persist/*`, `index.ts`, `client.ts`, `main.ts`).
- Hanya memakai simbol bersama persis seperti bagian 2; jangan mengubah signature. Bila butuh perubahan di berkas milik fitur lain atau berkas bersama, tulis di catatan hasil (diselesaikan Wiring), jangan edit.
- `BrowserTab.svelte` hanya diedit oleh `browser-tab-lifecycle`; `browser-history-nav` tidak menyentuhnya.
- Dilarang untuk semua: `internal/browserproxy/`, `cmd/shikigamid/`, `frontend/src/modules/browser/responsive/`, `emulation/`, `detect/`, `frontend/src/modules/settings/`, `frontend/src/modules/terminal/`.
- Tanpa dependensi baru, tanpa unit test. Pastikan `cd frontend && npm run build` lulus setelah pekerjaan sendiri.

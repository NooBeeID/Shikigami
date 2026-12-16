---
id: internal-browser-ticket-02-browser-tab
title: Browser tab: navigasi, persistensi, penangguhan
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 2
depends_on: [internal-browser-ticket-01-browser-proxy]
---
# Browser tab: navigasi, persistensi, penangguhan

## Tujuan
Tiket 1 (`browser-proxy`) menyediakan reverse proxy loopback, IPC `browser.open`/`browser.close`, pane kind `browser`, dan `BrowserTab.svelte` dasar yang sudah bisa menampilkan halaman lewat iframe. Epic ini menyempurnakan tab itu menjadi tab browser yang layak dipakai sehari-hari: riwayat navigasi dikelola Shikigami (back/forward/reload/stop), alamat selalu mengikuti halaman terkini, tab tahan restart aplikasi, dan iframe tab yang tidak terlihat tidak memakan memori. Tujuannya agar developer bisa membiarkan beberapa tab browser terbuka tanpa membuat Shikigami lambat, dan agar modul lain (deteksi terminal, tiket 4) punya satu pintu aman `openBrowserTab(url)` untuk membuka tab.

## Hasil yang bisa dijalankan
Di atas tiket 1, setelah tiket ini selesai:
- Di tab browser, address bar berisi URL halaman terkini. Klik link di dalam halaman atau navigasi SPA (`pushState`) memperbarui address bar tanpa reload manual.
- Tombol **Back**, **Forward**, **Reload**, **Stop** berfungsi. Back/Forward nonaktif bila riwayat tidak ada. Reload berubah menjadi Stop selama halaman memuat.
- Indikator memuat (spinner tipis atau bar) tampil selama iframe memuat; indikator galat tampil bila `browser.open` gagal, host ditolak proxy (halaman galat proxy), atau iframe gagal memuat, dengan tombol Coba lagi.
- Tombol **Buka di browser sistem** membuka URL asli (bukan `proxyUrl`) di browser default OS.
- Memanggil `openBrowserTab(url)` dua kali dengan URL yang sama tidak menggandakan tab: tab yang sudah ada diaktifkan dan difokuskan.
- Tutup dan buka ulang aplikasi: tab browser kembali dengan URL terakhir (dan `browserConfig` bila ada). `sessionId` baru dibuat otomatis lewat `browser.open`; tidak ada sesi usang.
- Pindah ke tab lain di pane yang sama: iframe tab browser dilepas (memori halaman dibebaskan) dan dimuat ulang saat tab diaktifkan lagi, kecuali tab dikunci lewat tombol **Kunci** (ikon gembok).
- Menutup tab browser memanggil `browser.close` sehingga proxy bisa berhenti saat sesi terakhir tertutup.
- `go build ./...` dan build frontend lulus; aplikasi berjalan; zoom aplikasi, fokus keyboard, dan drag&drop pane/tab tetap seperti sebelumnya.

## Batasan
In scope:
- `history.ts`: store riwayat per tab (murni, tanpa efek samping DOM).
- `messages.ts`: listener `window` `message` dengan verifikasi `event.origin` dan `sessionId`.
- `NavBar.svelte`: back/forward/reload/stop, address bar, buka di browser sistem, kunci, indikator memuat/galat.
- `tabs.ts`: `openBrowserTab(url)` dengan dedupe, normalisasi URL, helper tab.
- `lifecycle.ts`: pembuatan ulang `sessionId` saat hydrate, penangguhan/pemuatan ulang iframe, penutupan sesi.
- Perubahan di `BrowserTab.svelte` (milik tiket 1, diperluas di sini).
- Field `tab.browserConfig` ikut disimpan dan di-hydrate (hanya penyimpanan dan pass-through; isinya diisi tiket 5 dan 6).

Out of scope:
- Isi `browserConfig` (preset/ukuran/zoom/UA): tiket 5 dan 6. Epic ini hanya menjamin objek itu tersimpan utuh dan tidak ditimpa.
- Slot `toolbar-extra` dan `viewport-wrapper`: sudah disediakan tiket 1; epic ini tidak mengubah kontraknya, hanya memastikan `NavBar` tidak menutup slot itu.
- Allowlist host dan halaman pengaturan (tiket 3), deteksi URL dari terminal (tiket 4), responsif (tiket 5), emulasi dan console (tiket 6).
- Perubahan kode Go atau kontrak IPC (`internal/browserproxy/`, `cmd/shikigamid/`).
- Pesan `type:'console'` dan `type:'error'` dari script bantu: pesan itu diabaikan di sini (hanya `type:'nav'` diproses); tiket 6 menanganinya lewat titik ekstensi yang tersedia (lihat Kontrak).
- Penyimpanan cookie/sesi login lintas restart, mode web.
- Unit test.

## Kontrak

### Dipakai dari tiket 1 (jangan ubah)
- IPC (lewat `call` dari `frontend/src/lib/ipc`):
  - `browser.open {url}` -> `{sessionId, proxyUrl}`; hanya `http`/`https`. `proxyUrl = http://127.0.0.1:<port>/p/<sessionId>/<host>/<path>`.
  - `browser.close {sessionId}` -> `{}`.
- Pane kind `'browser'` terdaftar via `registerPaneKind` di `frontend/src/modules/browser/index.ts`; komponen menerima `{pane: Tab, paneId: string, visible: boolean}`.
- Field tab: `url?: string`, `sessionId?: string`, `browserConfig?: BrowserConfig`, dengan
  `BrowserConfig = { viewport?: {preset, width, height, rotated, zoom}, locked?: boolean, profile?: object }`.
  Verifikasi di `frontend/src/modules/layout/model.ts` bahwa tiket 1 sudah menambahkannya; bila ada yang belum, tambahkan hanya itu (lihat Wiring).
- Slot `toolbar-extra` dan `viewport-wrapper` di `BrowserTab.svelte`.
- Pesan `postMessage` dari script bantu: `{src:'shikigami-browser', sessionId, type:'nav', url, title}`. `url` dilaporkan script dalam ruang proxy atau asli; bila `url` berbentuk proxy (`.../p/<sessionId>/<host>/<path>`), `messages.ts` mengonversinya ke URL asli (`scheme://host/path`; scheme diambil dari URL asli tab, default `http` untuk host loopback). Bila tiket 1 sudah menyediakan helper konversi (mis. `proxyToOrigin`), pakai itu; jangan menduplikasi.

### Disediakan epic ini

`frontend/src/modules/browser/history.ts` (murni, tanpa DOM):
```ts
export interface HistoryEntry { url: string; title: string }
export interface TabHistory { entries: HistoryEntry[]; index: number }   // index -1 bila kosong
export function emptyHistory(): TabHistory
export function push(h: TabHistory, e: HistoryEntry): TabHistory       // buang forward, abaikan duplikat berurutan (url sama = replace title)
export function replace(h: TabHistory, e: HistoryEntry): TabHistory
export function back(h: TabHistory): TabHistory
export function forward(h: TabHistory): TabHistory
export function canBack(h: TabHistory): boolean
export function canForward(h: TabHistory): boolean
export function current(h: TabHistory): HistoryEntry | null
export const MAX_ENTRIES = 100  // entri tertua dibuang saat melebihi
// Store Svelte per tab, kunci = tab.id:
export function historyFor(tabId: string): Readable<TabHistory> & { push, replace, back, forward, reset }
export function dropHistory(tabId: string): void   // dipanggil saat tab ditutup
```
Riwayat hanya di memori (tidak ikut disimpan ke layout; layout hanya menyimpan `url` terkini).

`frontend/src/modules/browser/messages.ts`:
```ts
export type NavMessage = { src: 'shikigami-browser'; sessionId: string; type: 'nav'; url: string; title: string }
export function subscribeNav(opts: {
  getSessionId: () => string | undefined;
  getProxyOrigin: () => string | undefined;   // 'http://127.0.0.1:<port>'
  onNav: (m: { url: string; title: string }) => void;
}): () => void   // mengembalikan fungsi unsubscribe
// Hook untuk tiket 6 (tidak diimplementasikan di sini):
export function onBrowserMessage(handler: (m: { sessionId: string; type: string; data: unknown }) => void): () => void
```
Aturan verifikasi: pesan diterima hanya bila `event.origin === proxyOrigin`, `event.source === iframe.contentWindow` bila tersedia, `data` berupa objek dengan `src === 'shikigami-browser'`, `data.sessionId === getSessionId()`, `type` string. Selain itu diam-diam diabaikan (tanpa log berisik). `url` harus string http/https; `title` dipotong 200 karakter.

`frontend/src/modules/browser/tabs.ts`:
```ts
export function normalizeUrl(input: string): string | null
// trim; tanpa scheme -> 'http://' untuk localhost/127.0.0.1/[::1]/host:port, selain itu 'https://'; hanya http/https; null bila tidak valid.
// Kunci dedupe: URL ternormalisasi, tanpa fragment, tanpa '/' penutup pada path kosong.
export function openBrowserTab(url: string, opts?: { workspaceId?: string; projectId?: string }): string | null
// Mengembalikan paneId yang berisi tab; null bila url tidak valid (tampilkan toast galat lewat mekanisme toast yang ada).
// Bila tab 'browser' dengan kunci dedupe sama sudah ada di layout mana pun -> activateTab + setFocus; kalau tidak -> layout.openPane({kind:'browser', url, title: host}).
export function findBrowserTab(url: string): { paneId: string; tabId: string } | null
```
`openBrowserTab` adalah satu-satunya jalan modul lain (tiket 4 dan seterusnya) membuka tab browser; ekspor juga dari `frontend/src/modules/browser/index.ts`.

`frontend/src/modules/browser/lifecycle.ts`:
```ts
export function ensureSession(tab: Tab): Promise<{ sessionId: string; proxyUrl: string }>
// Selalu memanggil browser.open untuk URL tab (mengabaikan tab.sessionId hasil hydrate); menyimpan sessionId & proxyUrl runtime di store modul (kunci tab.id), bukan di layout.
export function releaseSession(tabId: string): Promise<void>   // browser.close + hapus dari store runtime; idempoten
export function sessionFor(tabId: string): Readable<{ sessionId: string; proxyUrl: string } | null>
export function shouldSuspend(visible: boolean, locked: boolean): boolean   // = !visible && !locked
```

Penyimpanan ke layout (`updateTab`, lihat Wiring): `layout.updateTab(paneId, tabId, patch)` untuk `url`, `title`, `browserConfig`. `sessionId` runtime TIDAK ditulis ke layout; field `tab.sessionId` pada layout, bila ada dari hydrate, diabaikan dan boleh dibuang saat serialize untuk kind `browser`.

### Konfigurasi per tab untuk epic berikutnya
`tab.browserConfig` (objek opsional) disimpan utuh dan dibaca epic 5/6. Epic ini hanya mengelola `browserConfig.locked` (tombol kunci). Penulisan `locked` harus merge (`{...browserConfig, locked}`), tidak boleh menimpa `viewport`/`profile`. Hydrate harus menyalin `browserConfig` apa adanya bila berupa objek biasa (JSON-aman), selain itu membuangnya.

## Fitur

### browser-history-nav: Riwayat navigasi dan kontrol back/forward/reload/stop

Deskripsi:
1. `history.ts` seperti pada Kontrak: fungsi murni plus store per tab. `push` memangkas forward, mengabaikan entri dengan URL sama dengan entri aktif (hanya memperbarui `title`), dan membatasi `MAX_ENTRIES`.
2. `messages.ts`: `subscribeNav` memasang satu listener `window.addEventListener('message', ...)` per tab (dilepas saat unsubscribe), dengan aturan verifikasi pada Kontrak. Konversi URL proxy ke URL asli. Pesan valid memanggil `onNav`.
3. `NavBar.svelte` (props: `tabId`, `url`, `loading`, `error`, `canBack`, `canForward`, `locked`, dan callback `onBack`, `onForward`, `onReload`, `onStop`, `onNavigate(url)`, `onOpenExternal`, `onToggleLock`, `onRetry`):
   - Address bar input: Enter memanggil `onNavigate(normalizeUrl(value))`; nilai tidak valid menampilkan galat inline tanpa navigasi. Saat tidak fokus, nilai mengikuti `url` terkini; saat sedang diedit, input tidak ditimpa.
   - Tombol Back/Forward (disabled sesuai `canBack`/`canForward`), Reload (berubah menjadi Stop bila `loading`), Buka di browser sistem, Kunci (toggle, `aria-pressed`).
   - Indikator memuat dan galat dengan tombol Coba lagi.
   - Memberi kontainer tempat slot `toolbar-extra` tetap bisa dirender (jangan menghapus atau menyembunyikannya).
   - Semua teks UI bahasa Indonesia, gaya mengikuti token CSS yang sudah dipakai modul lain; ikon memakai set ikon yang sudah ada di repo.
4. Integrasi di `BrowserTab.svelte` (dikerjakan di fitur lifecycle, lihat di sana): navigasi lewat Back/Forward memuat ulang iframe ke URL entri riwayat (lewat `browser.open` baru bila host berubah atau lewat `src` proxy yang sama); Reload memuat ulang `src` yang sama; Stop menghentikan pemuatan (`iframe.contentWindow.stop()` di dalam try/catch, atau mengosongkan `src` ke `about:blank` bila lintas origin menolak) dan menghapus status memuat.

Acceptance criteria:
- [ ] `history.ts` tidak mengimpor DOM atau modul IPC; semua fungsi murni mengembalikan objek baru, tidak memutasi masukan.
- [ ] `push` setelah `back` membuang entri forward; `push` URL sama berurutan tidak menambah entri; panjang tidak melebihi `MAX_ENTRIES`.
- [ ] `back`/`forward` di batas riwayat mengembalikan riwayat yang sama (tidak melempar).
- [ ] Pesan `message` dengan `origin` selain origin proxy diabaikan.
- [ ] Pesan dengan `sessionId` tidak cocok, `src` salah, atau `url` bukan http/https diabaikan.
- [ ] Pesan `type` selain `'nav'` tidak memanggil `onNav` (hanya diteruskan ke `onBrowserMessage` untuk tiket 6).
- [ ] Listener dilepas saat tab ditutup atau komponen di-destroy (tidak ada kebocoran listener; unsubscribe idempoten).
- [ ] `url` dalam ruang proxy dikonversi ke URL asli sebelum ditaruh di address bar dan riwayat.
- [ ] Address bar mengikuti URL terkini; tidak menimpa teks yang sedang diedit pengguna.
- [ ] Back/Forward nonaktif bila tidak ada entri; Reload berubah menjadi Stop selama memuat.
- [ ] Input URL tanpa scheme dinormalisasi (`localhost:5173` -> `http://localhost:5173`); input tidak valid tidak menavigasi.
- [ ] `NavBar` tidak merusak slot `toolbar-extra`.

ownedPaths:
- `frontend/src/modules/browser/history.ts`
- `frontend/src/modules/browser/messages.ts`
- `frontend/src/modules/browser/NavBar.svelte`

Paralel: fitur ini bisa dikerjakan paralel dengan `browser-tab-lifecycle`. Antarmuka antar keduanya (props `NavBar`, `subscribeNav`, `historyFor`) sudah dibakukan di Kontrak; integrasi akhirnya dilakukan di `BrowserTab.svelte` oleh fitur lifecycle (`BrowserTab.svelte` hanya diedit oleh `browser-tab-lifecycle`).

### browser-tab-lifecycle: Dedupe, persistensi layout, penangguhan iframe, buka di browser sistem

Deskripsi:
1. **Dedupe** (`tabs.ts`): `normalizeUrl`, `findBrowserTab`, `openBrowserTab` seperti Kontrak. Pencarian tab melintasi seluruh pane (`layout.leaves` atau API pencarian tab yang ada; baca `frontend/src/modules/layout/model.ts` dan `lib/stores/layout.ts` untuk bentuk persisnya). Pembandingan memakai `tab.url` (URL terkini yang disimpan), bukan URL awal.
2. **Persistensi** (`lifecycle.ts` + `BrowserTab.svelte`): layout hanya menyimpan `url`, `title`, dan `browserConfig`. Saat komponen dipasang (termasuk setelah hydrate), `ensureSession(tab)` memanggil `browser.open` untuk `tab.url` dan menyimpan `sessionId`/`proxyUrl` runtime; `tab.sessionId` dari layout lama diabaikan. Setiap navigasi yang dilaporkan (`onNav`) memanggil `layout.updateTab(paneId, tabId, { url, title })` (didebounce ringan agar autosave tidak banjir). Bila `url` hasil hydrate kosong/tidak valid, tampilkan keadaan kosong dengan address bar dan fokus ke input. Tab dengan `url` host ditolak allowlist tetap dipulihkan; halaman galat dari proxy tampil di iframe.
   - Daftarkan wrapper pane `browser` lewat titik ekstensi persist yang ada dengan pola `persist/register.ts` (ambil `getPaneKind('browser')`, bungkus `component`) hanya bila diperlukan, atau cukup lakukan di dalam `BrowserTab.svelte` bila itu sudah memadai. Pilih yang paling kecil; tidak boleh mengubah perilaku pane kind lain. Bila wrapper dibutuhkan di luar `modules/browser/`, sebutkan sebagai penambahan minimal di Wiring.
3. **Penangguhan iframe**: `shouldSuspend(visible, locked)`. Saat `visible` menjadi false dan tab tidak dikunci, `src` iframe dikosongkan (`about:blank`) dan status memuat dihapus; `sessionId` proxy tetap hidup (tidak `browser.close`) agar cookie sesi tab tetap ada. Saat `visible` kembali true, iframe dimuat ulang ke URL terkini (`proxyUrl` untuk URL itu). Tab dikunci (`browserConfig.locked === true`) tidak pernah ditangguhkan. Jangan ada reload ganda atau kilatan saat `visible` berubah cepat (debounce kecil ~150 ms sebelum menangguhkan).
4. **Penutupan**: saat komponen di-destroy karena tab ditutup (bukan sekadar pindah pane lewat drag), panggil `releaseSession(tab.id)` dan `dropHistory(tab.id)`. Pindah tab/pane lewat drag&drop tidak boleh menutup sesi (cek bahwa tab masih ada di layout sebelum release; tunda satu tick agar pemasangan ulang di pane baru bisa menggunakan kembali sesi yang ada lewat `sessionFor`).
5. **Buka di browser sistem**: handler `onOpenExternal` memanggil fungsi yang sama dengan `openUrl` di `frontend/src/modules/terminal/links.ts` (impor `openUrl` bila bisa tanpa siklus impor; bila tidak, salin perilaku persisnya: `window.runtime.BrowserOpenURL` bila ada, jika tidak `window.open(url,'_blank','noopener')`). Yang dibuka adalah URL asli tab, bukan `proxyUrl`.
6. **Tombol kunci**: toggle menulis `browserConfig.locked` dengan merge (tidak menimpa `viewport`/`profile`) lewat `layout.updateTab`.
7. **BrowserTab.svelte**: menyatukan semuanya: `NavBar`, `historyFor(tab.id)`, `subscribeNav`, iframe dengan penangguhan, indikator memuat (`iframe` `load` event) dan galat (`browser.open` gagal, timeout muat 30 s menampilkan galat dengan Coba lagi), serta mempertahankan slot `toolbar-extra` dan `viewport-wrapper` dari tiket 1. Pastikan: tidak ada `stopPropagation` atau `tabindex` yang merusak pintasan keyboard pane; iframe tidak menangkap drag&drop pane (saat drag aktif, beri `pointer-events: none` pada iframe lewat mekanisme/kelas drag yang sudah dipakai layout, periksa `layout/dnd.ts`); area iframe tidak mengganggu zoom aplikasi (ikuti cara `TerminalPane`/pane lain menerima zoom dari `modules/zoom`).

Acceptance criteria:
- [ ] `normalizeUrl('localhost:5173')` -> `http://localhost:5173`; `normalizeUrl('example.com')` -> `https://example.com`; `normalizeUrl('javascript:alert(1)')`, `file:///x`, string kosong -> `null`.
- [ ] `openBrowserTab(url)` dengan URL yang sudah dibuka (termasuk beda hanya fragment atau `/` penutup) mengaktifkan dan memfokuskan tab yang ada, tidak membuat tab baru, di pane mana pun ia berada.
- [ ] `openBrowserTab` dengan URL tidak valid mengembalikan `null` dan menampilkan toast galat; tidak ada tab dibuat.
- [ ] Setelah restart aplikasi, tab browser kembali dengan `url` dan `browserConfig` terakhir; `sessionId` baru dibuat lewat `browser.open`; `tab.sessionId` lama tidak pernah dipakai.
- [ ] Layout tersimpan untuk tab `browser` memuat `url` dan `browserConfig` tetapi tidak bergantung pada `sessionId`.
- [ ] `browserConfig.viewport`/`profile` (diisi tiket 5/6) tidak hilang saat `locked` di-toggle atau `url` diperbarui.
- [ ] Iframe di tab non-aktif memiliki `src` kosong (`about:blank`); saat diaktifkan, halaman dimuat ulang ke URL terkini.
- [ ] Tab dikunci tetap memuat halamannya saat tidak aktif (tidak ditangguhkan).
- [ ] Menutup tab memanggil `browser.close` tepat sekali; memindahkan tab antar pane lewat drag tidak memanggil `browser.close`.
- [ ] Tombol buka di browser sistem membuka URL asli lewat `BrowserOpenURL`.
- [ ] Zoom aplikasi, fokus keyboard (pintasan pane), dan drag&drop pane/tab tidak berubah perilakunya; iframe tidak menelan event drag.
- [ ] Tab browser tanpa URL/URL rusak dari layout lama tidak membuat error tak tertangani; tampil keadaan kosong.
- [ ] Pane kind lain (terminal, file, dst.) tidak terpengaruh.

ownedPaths:
- `frontend/src/modules/browser/tabs.ts`
- `frontend/src/modules/browser/lifecycle.ts`
- `frontend/src/modules/browser/BrowserTab.svelte`

Paralel: bisa dikerjakan paralel dengan `browser-history-nav` berkat antarmuka di Kontrak. Fitur ini pemilik tunggal `BrowserTab.svelte` dan merangkai `NavBar`, `history`, `messages` ke dalamnya; bila `browser-history-nav` belum selesai, gunakan stub sementara yang sesuai Kontrak dan ganti saat Wiring.

## Path yang dimiliki
Hanya path berikut yang boleh disentuh (di luar penambahan minimal yang disebut di Wiring):
- `frontend/src/modules/browser/history.ts`
- `frontend/src/modules/browser/messages.ts`
- `frontend/src/modules/browser/NavBar.svelte`
- `frontend/src/modules/browser/tabs.ts`
- `frontend/src/modules/browser/lifecycle.ts`
- `frontend/src/modules/browser/BrowserTab.svelte`
- `frontend/src/modules/browser/index.ts` (hanya menambah ekspor `openBrowserTab`, `historyFor`, dan tipe; jangan mengubah pendaftaran pane kind dari tiket 1)

Dilarang: `internal/browserproxy/`, `cmd/shikigamid/`, `frontend/src/modules/browser/responsive/`, `frontend/src/modules/browser/emulation/`, `frontend/src/modules/browser/detect/`, `frontend/src/modules/settings/`, `frontend/src/modules/terminal/`.

## Wiring
Langkah penutup tiket ini; semua lewat titik ekstensi tiket 1 sehingga hasilnya terlihat tanpa tiket lain:
1. Baca keadaan nyata setelah tiket 1 merge: `frontend/src/modules/browser/index.ts`, `BrowserTab.svelte`, dan `frontend/src/modules/layout/model.ts`. Sesuaikan nama persis di tiket ini dengan kode yang ada.
2. `BrowserTab.svelte` merakit `NavBar`, `historyFor`, `subscribeNav`, `ensureSession`/`releaseSession`, dan penangguhan iframe; slot `toolbar-extra` dan `viewport-wrapper` tetap utuh.
3. `index.ts` modul browser menambah ekspor `openBrowserTab` (tidak mengubah `registerPaneKind('browser', ...)`).
4. Penambahan minimal pada file bersama (semuanya aditif, tanpa mengubah perilaku tab lain; lewati yang sudah ada dari tiket 1 dan laporkan):
   - `frontend/src/modules/layout/model.ts`: pastikan `Tab` dan `NewLeaf` memuat `url?: string` dan `browserConfig?: BrowserConfig` (tipe `BrowserConfig` sesuai Kontrak, diekspor).
   - `frontend/src/modules/persist/hydrate.ts`: `hydrateTab` menyalin `url` (string) dan `browserConfig` (objek biasa JSON-aman, selain itu dibuang) bila `kind === 'browser'`; untuk `kind === 'browser'`, `sessionId` hasil hydrate dibuang. Cabang kind lain tidak diubah.
   - `frontend/src/lib/stores/layout.ts` dan `frontend/src/modules/layout/model.ts`: tambah `updateTab(paneId, tabId, patch)` (patch terbatas pada `url`, `title`, `browserConfig`) bila belum ada; hanya penambahan fungsi, tidak mengubah yang lama.
   - `frontend/src/modules/persist/register.ts`: hanya bila wrapper pane diperlukan (lihat fitur lifecycle butir 2), tambah pembungkusan pane kind `browser` dengan pola yang sama seperti terminal; jangan menyentuh pembungkusan terminal.
5. Verifikasi manual di aplikasi: buka `http://localhost:<port>` lewat `openBrowserTab` (mis. dari konsol dev atau tombol uji dari tiket 1), navigasi lewat link, uji back/forward/reload/stop, pindah tab (iframe ditangguhkan lalu dimuat ulang), kunci tab, restart aplikasi (tab pulih dengan sesi baru), buka di browser sistem, dan pastikan zoom/fokus/drag&drop pane tidak berubah.

Tiket ini tidak bergantung pada tiket 3 sampai 6: tanpa allowlist kustom, host non-localhost menampilkan halaman galat proxy dan itu sudah ditangani sebagai keadaan galat.

## Guard
Cukup build berhasil; tanpa unit test:
- `go build ./...` (tidak ada perubahan Go di tiket ini; harus tetap lulus)
- build frontend (`cd frontend && npm run build`, atau perintah build yang dipakai repo) lulus, termasuk `svelte-check`/tsc bila bagian dari build.

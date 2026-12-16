# Plan: Pemilih profil dan panel console

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-06-browser-emulation.md`
- Fitur: `emulation-console-ui` (Pemilih profil dan panel console)
- Desain bersama: `overview.md` (bagian 2.3 dan 2.4 adalah kontrak fitur ini; plan ini tidak mengulangnya)
- ownedPaths:
  - `frontend/src/modules/browser/emulation/EmulationControls.svelte`
  - `frontend/src/modules/browser/emulation/ConsolePanel.svelte`
  - `frontend/src/modules/browser/emulation/index.ts`
  - `frontend/src/modules/browser/emulation/types.ts`
  - `frontend/src/modules/browser/emulation/profile.ts`
  - `frontend/src/modules/browser/emulation/consoleStore.ts`
- Depends on foundation: ya (`00-foundation.md`, bagian B). Foundation sudah membuat `extensions.ts` (tambahan `addToolbarExtra`, `addBelowViewport`, `registerSessionHook`, `requestBrowserReload`, `onBrowserReloadRequest`), edit `lifecycle.ts`/`BrowserTab.svelte`, dan stub semua berkas folder `emulation/` bertanda `// STUB: ditimpa oleh emulation-console-ui`. Fitur ini MENIMPA seluruh isi stub itu. Bila `extensions.ts` belum memuat simbol Foundation, hentikan dan laporkan (jangan menambahkannya sendiri).

## Tujuan

Menyediakan sisi frontend emulasi: pemilih/penerap profil perangkat (UA, touch, DPR) yang mengikuti preset responsif plus toggle manual, panel console lipat di bawah viewport (log/warn/error dan galat halaman dari `postMessage` terverifikasi), tooltip keterbatasan emulasi, serta `registerEmulation()` yang mendaftarkan semuanya dan session hook untuk menerapkan `browserConfig.profile` sebelum iframe memuat. Memenuhi acceptance criteria fitur `emulation-console-ui` pada tiket.

## Path yang dimiliki

HANYA enam berkas di folder `frontend/src/modules/browser/emulation/` pada ownedPaths di atas yang boleh dibuat/diubah. Jangan menyentuh:

- File wiring/bersama: `browser/index.ts`, `extensions.ts`, `lifecycle.ts`, `BrowserTab.svelte`, `NavBar.svelte`, `messages.ts`, `client.ts`, `responsive/*`, `detect/*`, `layout/*` (termasuk `model.ts`), `lib/stores/layout.ts`, `lib/ipc`, `persist/*`, `main.ts`.
- Path fitur lain: seluruh `internal/` dan `cmd/` (Go, milik `emulation-proxy-helper`/wiring).
- Tanpa dependensi baru, tanpa unit test. Kebutuhan perubahan di luar ownedPaths dicatat di catatan hasil, bukan diedit.

## Kontrak

Disediakan (signature persis `overview.md` 2.3; jangan diubah):

- `types.ts`: `EmulationProfile = { userAgent?: string; touch?: boolean; dpr?: number }`, `ConsoleEntry = { level: 'log'|'warn'|'error'; text: string; ts: number }`.
- `profile.ts`: `isEmptyProfile(p)`, `normalizeProfile(raw: unknown)`, `profileFromPreset(presetId: string | undefined)`.
- `consoleStore.ts`: `MAX_ENTRIES = 500`, `interface ConsoleStore { entries; errorCount; open; push(e); clear() }`, `consoleFor(tabId)`, `dropConsole(tabId)`.
- `EmulationControls.svelte` dan `ConsolePanel.svelte`: props `{ pane: Tab; paneId: string }` (`$props`).
- `index.ts`: ekspor komponen, tipe, `export * from './profile'`, `applyProfile(sessionId, p): Promise<void>` (memanggil IPC `browser.profile.set { sessionId, ...p }`, galat dilempar), `registerEmulation(): void` (idempoten).

Dipakai (baca saja, jangan diubah):

- `../responsive/presets`: `findPreset(id)` mengembalikan `DevicePreset { id, dpr, userAgent?, touch, ... }`; parameter bertipe `ViewportPresetId`, jadi di `profileFromPreset` lakukan cast `presetId as ViewportPresetId` (impor tipe saja). `laptop`/`responsive` tanpa UA, touch false, dpr 1.
- `../messages`: `onBrowserMessage(handler): () => void`, handler menerima `{ sessionId, type, data }` yang sudah diverifikasi origin/sumber/sessionId tab oleh `subscribeNav`.
- `../lifecycle`: `sessionFor(tabId): Readable<{sessionId, proxyUrl} | null>`.
- `../extensions`: `requestBrowserReload(tabId)`, `addToolbarExtra(c)`, `addBelowViewport(c)`, `registerSessionHook(h)`.
- `../../../lib/ipc`: `call<T>(method, params)`.
- `../../../lib/stores/layout`: `layout` (`layout.updateTab(paneId, tabId, { browserConfig })` MENGGANTIKAN objek `browserConfig` utuh).
- `../../layout/model`: `findTab(doc, predicate)` (mengembalikan objek yang memuat tab; lihat pemakaian `BrowserTab.svelte` baris impor `findTab` untuk bentuk hasilnya, dan `ResponsiveToolbar.svelte` untuk pola `layout.updateTab`), tipe `Tab`, `BrowserConfig`.
- IPC `browser.profile.set` (Go, dikerjakan fitur lain): galat server (sesi tak dikenal, dpr/UA tidak valid) datang sebagai exception dari `call`.
- Pesan helper: `{type:'console', level, args:string[]}` dan `{type:'error', message, stack}` (lihat overview 2.2).

## Langkah

Kerjakan berurutan. Semua teks UI Indonesia; identifier Inggris; Svelte 5 runes; TS ketat (tanpa `any`); gaya dengan variabel CSS `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent` dengan fallback (mis. `var(--border, #333)`).

### 1. `types.ts`

Tulis ulang dengan dua tipe final persis kontrak (hapus penanda STUB).

### 2. `profile.ts` (fungsi murni; tanpa Svelte/DOM)

Impor `type EmulationProfile` dari `./types`, `findPreset` dan `type ViewportPresetId` dari `../responsive/presets`.

- Konstanta: `MAX_UA = 512`, `MAX_DPR = 5`.
- `isEmptyProfile(p: EmulationProfile | undefined | null): boolean`: true bila `!p`, atau (UA kosong/undefined) dan `!p.touch` dan (`!p.dpr || p.dpr <= 0`).
- `normalizeProfile(raw: unknown): EmulationProfile`: bila bukan objek non-null -> `{}`. Salin field hanya bila valid: `userAgent` string non-kosong, panjang rune (`[...s].length`) <= 512, tanpa karakter kontrol (`/[\x00-\x1f\x7f]/`); `touch` hanya bila `=== true` (disimpan `true`); `dpr` hanya bila `typeof number`, `Number.isFinite`, `> 0` dan `<= 5`. Field tak valid dibuang diam-diam. Hasil tidak memuat key `undefined`.
- `profileFromPreset(presetId: string | undefined): EmulationProfile`: bila `!presetId` -> `{}`; `findPreset(presetId as ViewportPresetId)`; bila undefined -> `{}`; bangun `{}` lalu isi `userAgent` bila ada, `touch: true` bila `preset.touch`, `dpr` hanya bila `preset.dpr !== 1`; kembalikan lewat `normalizeProfile` agar konsisten. Laptop/responsive/undefined/tak dikenal -> `{}`.
- Tambahan kecil ekspor (boleh, karena `export * from './profile'`): `profilesEqual(a, b): boolean` (bandingkan tiga field setelah normalisasi) untuk mencegah tulis ulang yang tidak perlu.

### 3. `consoleStore.ts`

Impor `writable, derived, get` dan tipe dari `svelte/store`; `type ConsoleEntry` dari `./types`.

- `export const MAX_ENTRIES = 500;` dan `export interface ConsoleStore` persis kontrak.
- Peta modul `const stores = new Map<string, ConsoleStore>()`.
- `consoleFor(tabId)`: buat malas. Internal: `const list = writable<ConsoleEntry[]>([])`, `const open = writable(false)`. `entries` = `{ subscribe: list.subscribe }`; `errorCount = derived(list, (l) => l.filter((e) => e.level === 'error').length)`. `push(e)`: `list.update((l) => { const n = l.length >= MAX_ENTRIES ? l.slice(l.length - MAX_ENTRIES + 1) : l.slice(); n.push(e); return n; })` sehingga maksimum 500 dan yang tertua dibuang. `clear()`: `list.set([])`.
- `dropConsole(tabId)`: `stores.delete(tabId)`. Catatan: dipanggil siapa pun yang perlu (Wiring tidak wajib); `ConsolePanel` TIDAK memanggilnya di `onDestroy` (komponen bisa ter-unmount saat tab non-aktif sementara log harus bertahan), cukup tercatat sebagai ekspor.
- Pesan hitung galat harus tetap benar setelah buang entri tertua (derived dari list, sudah otomatis).

### 4. `index.ts`

Tulis ulang:

```ts
import { call } from '../../../lib/ipc';
import { addToolbarExtra, addBelowViewport, registerSessionHook } from '../extensions';
import EmulationControls from './EmulationControls.svelte';
import ConsolePanel from './ConsolePanel.svelte';
import { normalizeProfile, isEmptyProfile } from './profile';
import type { EmulationProfile } from './types';

export { default as EmulationControls } from './EmulationControls.svelte';
export { default as ConsolePanel } from './ConsolePanel.svelte';
export type { EmulationProfile, ConsoleEntry } from './types';
export * from './profile';

export async function applyProfile(sessionId: string, p: EmulationProfile): Promise<void> {
  const n = normalizeProfile(p);
  await call('browser.profile.set', { sessionId, ...n });   // profil kosong -> hanya {sessionId} = hapus emulasi
}
```

`registerEmulation()`: guard modul `let registered = false; if (registered) return; registered = true;` lalu `addToolbarExtra(EmulationControls)`, `addBelowViewport(ConsolePanel)`, `registerSessionHook(async (tab, s) => { const p = normalizeProfile(tab.browserConfig?.profile); if (!isEmptyProfile(p)) await applyProfile(s.sessionId, p); })`. Jangan mengimpor `consoleStore` dari sini kecuali perlu. Perhatikan: field yang tidak ada dikirim sebagai hilang (bukan `undefined` eksplisit) agar JSON bersih. Galat hook ditelan oleh `runSessionHooks` (Foundation), jadi tidak perlu try/catch tambahan.

### 5. `ConsolePanel.svelte`

Props `{ pane, paneId }: { pane: Tab; paneId: string }`. `const tabId = untrack(() => pane.id)` (ikuti pola `ResponsiveToolbar`). `const store = consoleFor(tabId)`; `const sess = sessionFor(tabId)`.

- State: `$store.entries` via `$entries`-style (`const entries = store.entries;` lalu `$entries`), `$open` via `store.open`. State lokal `levels = $state<Record<'log'|'warn'|'error', boolean>>({ log: true, warn: true, error: true })`.
- `onMount` (atau langsung di skrip, dilepas di `onDestroy`): `const off = onBrowserMessage(handleMessage)`; `onDestroy(() => off())` (simpan di variabel `let off: (() => void) | undefined`, panggil `off?.()`). Tidak ada `window.addEventListener` sendiri (origin sudah diverifikasi `subscribeNav`).
- `handleMessage({ sessionId, type, data })`:
  1. Abaikan bila `type` bukan `'console'`/`'error'`.
  2. Abaikan bila `sessionId !== get(sess)?.sessionId` (pemeriksaan ulang sessionId milik tab ini).
  3. `type === 'console'`: `level` harus salah satu `log|warn|error`, `data.args` harus `Array` (batasi 20 elemen); tiap elemen hanya string (non-string dibuang/ditolak seluruh pesan), potong 2000 karakter; `text = args.join(' ')`.
  4. `type === 'error'`: `message` string (default `''`, potong 2000), `stack` string opsional (potong 4000); `level='error'`, `text = message + (stack ? '\n' + stack : '')`.
  5. `store.push({ level, text, ts: Date.now() })`. Bentuk tak valid -> abaikan tanpa melempar.
- Render: markup hanya bila `$open` (blok `{#if $open}`); bila false tidak menggambar apa pun. Isi panel: header kecil dengan tiga tombol filter level (toggle `aria-pressed`, multi-pilih; label Log/Warn/Error dengan warna berbeda), tombol "Bersihkan" (`store.clear()`), lalu daftar `{#each visible as e (…)}` dengan `visible = $derived($entries.filter((x) => levels[x.level]))`. Setiap baris: waktu `HH:MM:SS` dari `ts`, teks dengan `{e.text}` (teks polos; DILARANG `{@html}`), `white-space: pre-wrap; word-break: break-word`, warna berdasar level. Kunci each: indeks gabungan `e.ts + ':' + i` (hindari kunci duplikat). Tinggi panel tetap ~180px, `overflow: auto`, `border-top: 1px solid var(--border,#333)`, `flex: 0 0 auto`. Pesan kosong "Belum ada log." bila daftar terfilter kosong.
- Opsional auto-scroll ke bawah bila pengguna sudah di dasar (`$effect` dengan `untrack`); jangan mengorbankan kesederhanaan.
- Komponen selalu ter-mount (agar log terkumpul walau panel tertutup) tetapi menggambar tidak lebih dari kerangka kosong saat tertutup.

### 6. `EmulationControls.svelte`

Props sama. Impor `untrack`, `get` dari `svelte/store`, `layout` dari `../../../lib/stores/layout`, `findTab` dari `../../layout/model`, `sessionFor` dari `../lifecycle`, `requestBrowserReload` dari `../extensions`, `call` dari `../../../lib/ipc`, serta `./profile`, `./consoleStore`, `./types`. JANGAN mengimpor dari `./index` (siklik, karena `index.ts` mengimpor komponen ini): komponen memanggil `call('browser.profile.set', { sessionId, ...profile })` langsung lewat helper lokal; ini setara dengan `applyProfile` di `index.ts`.

State dan logika:

- `const tabId = untrack(() => pane.id)`; `const sess = sessionFor(tabId)`; `const store = consoleFor(tabId)`; `const errCount = store.errorCount`; `const open = store.open`.
- `const currentPreset = $derived(pane.browserConfig?.viewport?.preset)`; `const profile = $derived(normalizeProfile(pane.browserConfig?.profile))`.
- `let lastPreset: string | undefined = untrack(() => currentPreset)` (nilai awal saat mount; TIDAK memicu apa pun saat mount awal). `let error = $state('')`; `let dprText = $state('')`, disinkronkan dari `profile.dpr` lewat `$effect` (`dprText = profile.dpr ? String(profile.dpr) : ''`) hanya bila input tidak sedang difokus (cukup update bila nilai profil berubah).
- Helper `latestBrowserConfig()`: `findTab(get(layout), (t) => t.id === tabId)?.tab.browserConfig` (`findTab` mengembalikan `{ pane, tab } | null`). Dibaca dari layout terbaru, bukan dari props yang mungkin basi.
- `saveProfile(next: EmulationProfile)`: `const base = latestBrowserConfig() ?? {}; const bc = { ...base }; if (isEmptyProfile(next)) delete bc.profile; else bc.profile = next; layout.updateTab(paneId, tabId, { browserConfig: bc });` (menyimpan `viewport`/`locked` utuh).
- `async function applyAndReload(next: EmulationProfile)`: `error = ''; saveProfile(next); const s = get(sess); if (s) { try { await call('browser.profile.set', { sessionId: s.sessionId, ...next }); } catch (e) { error = 'Gagal menerapkan profil: ' + (e instanceof Error ? e.message : String(e)); } } requestBrowserReload(tabId);`. Reload tetap dipanggil bila sesi belum ada (tidak berbahaya) atau setelah galat (supaya UI konsisten dengan profil tersimpan); jangan melempar. Tab tidak boleh crash.
- Pemantau preset: `$effect(() => { const p = currentPreset; untrack(() => { if (p === lastPreset) return; lastPreset = p; void applyAndReload(profileFromPreset(p)); }); });`. Menimpa profil manual dengan profil preset penuh (preset kosong untuk laptop/responsive menghapus emulasi).
- Toggle Touch: `onTouch(e)`: `next = { ...profile }; if (checked) next.touch = true; else delete next.touch; void applyAndReload(next)`.
- Input DPR (`type="number"`, `min 0.5`, `max 5`, `step 0.25`, placeholder "DPR"): `onDprChange` (event `change`, bukan tiap ketukan): parse `Number(dprText)`; kosong -> hapus `dpr`; di luar (0, 5] atau NaN -> `error = 'DPR harus lebih dari 0 dan paling besar 5.'` dan kembalikan `dprText` ke nilai profil; selain itu `next = { ...profile, dpr }` -> `applyAndReload(next)`.
- Tombol toggle console: `<button onclick={() => open.update((v) => !v)} aria-pressed={$open}>` berikon terminal kecil SVG inline + label "Console"; bila `$errCount > 0` tampilkan lencana angka (`99+` bila > 99) berwarna merah.
- Ikon info (SVG inline) dengan `title` DAN `aria-label` tepat: `Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi.` (tooltip native; boleh ditambah tooltip CSS ringan, tetapi teks harus persis).
- Pesan galat kecil: `{#if error}<span class="err" role="alert" title={error}>{error}</span>{/if}` dengan `max-width` dan `text-overflow: ellipsis`, huruf kecil, warna merah; hilang saat aksi berikutnya berhasil (di awal `applyAndReload` direset).
- Tata letak: satu baris `display: inline-flex; align-items: center; gap: 6px; font-size: 12px`, kontrol kecil konsisten dengan toolbar responsif (tinggi ~22px, `border: 1px solid var(--border,#333)`, `background: var(--bg-elev,#222)`, `color: var(--fg,#ddd)`).
- Tidak ada timer/listener global; bila `onDestroy` dibutuhkan hanya untuk hal lokal, lepaskan di sana.

### 7. Verifikasi bersih diri

- Tidak ada `{@html}` di folder emulation (`grep -rn "@html" frontend/src/modules/browser/emulation` kosong).
- Tidak ada penanda `STUB` tersisa di enam berkas.
- Tidak ada impor dari `./index` oleh komponen (hindari siklus).
- `cd frontend && npm run build` lulus. `npm run check` (informatif): tidak ada galat baru pada folder `emulation/`.

## Perubahan

Ditimpa (stub Foundation -> implementasi penuh), semuanya di `frontend/src/modules/browser/emulation/`:

- `types.ts`
- `profile.ts`
- `consoleStore.ts`
- `EmulationControls.svelte`
- `ConsolePanel.svelte`
- `index.ts`

Tidak ada berkas lain yang dibuat atau diubah.

## Wiring

Fitur ini hanya mengekspos; JANGAN menyambungkan sendiri. Untuk langkah Wiring:

- `registerEmulation()` dari `emulation/index.ts`: dipanggil oleh `frontend/src/modules/browser/index.ts` SETELAH `registerResponsive();` (satu impor + satu pemanggilan). Fitur ini tidak memanggilnya.
- Efek `registerEmulation()`: `EmulationControls` lewat `addToolbarExtra` (dirender `toolbarExtras` di `NavBar.extra`), `ConsolePanel` lewat `addBelowViewport` (di bawah `.viewport`), dan session hook yang menerapkan `browserConfig.profile` sebelum iframe memuat (Foundation memanggil `runSessionHooks` di `openFor`).
- Ketergantungan runtime pada sisi Go: RPC `browser.profile.set` (`emulation-proxy-helper`) dan pesan `console`/`error` dari `helper_emulation.js`. Verifikasi end-to-end dilakukan di Wiring (atau dicatat `deferredManual`).
- `dropConsole(tabId)` tersedia bila Wiring ingin membersihkan store saat tab ditutup; tidak wajib.
- Bila ditemukan ketidakcocokan dengan `extensions.ts`/`findTab`/`layout.updateTab` yang nyata, catat di hasil untuk diselesaikan Wiring; jangan edit file itu.

## Selesai bila

- Keenam berkas ownedPaths terisi implementasi penuh, tanpa `STUB`, tanpa `{@html}`, tanpa sentuhan di luar ownedPaths (cek `git status`: hanya enam path itu).
- Semua simbol kontrak overview 2.3 tersedia dengan signature tepat (`applyProfile`, `registerEmulation`, `profileFromPreset`, `normalizeProfile`, `isEmptyProfile`, `consoleFor`, `dropConsole`, `MAX_ENTRIES`).
- Perilaku sesuai acceptance criteria: preset berubah (bukan saat mount) -> simpan profil (hapus bila kosong) -> `browser.profile.set` bila sesi ada -> `requestBrowserReload`; galat IPC tampil kecil tanpa crash; maksimum 500 entri; filter level multi-pilih; tombol Bersihkan; hitungan galat pada tombol toggle; tooltip persis; listener `onBrowserMessage` dilepas di `onDestroy`; panel tertutup tidak menggambar daftar.
- Guard: `cd frontend && npm run build` sukses (path fitur ini). `npm run check` informatif tanpa galat baru di folder `emulation/`. Tanpa unit test.

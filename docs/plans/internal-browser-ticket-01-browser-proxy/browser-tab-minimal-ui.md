# Plan: Tab browser minimal di UI + aksi palette

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-01-browser-proxy.md` (fitur `browser-tab-minimal-ui`)
- Fitur: Tab browser minimal di UI + aksi palette
- ownedPaths:
  - `frontend/src/modules/browser/index.ts`
  - `frontend/src/modules/browser/BrowserTab.svelte`
  - `frontend/src/modules/browser/client.ts`
- Depends on foundation: tidak (Go `proxy-foundation` tidak dipakai saat kompilasi frontend; hanya bergantung pada nama method IPC `browser.open`/`browser.close` di `overview.md` bagian 2.2).

## Tujuan

Menambah modul frontend `frontend/src/modules/browser/` yang mendaftarkan jenis tab `browser` (address bar + tombol Go + iframe ber-sandbox ke `proxyUrl`) dan aksi palette "Open URL in Browser". Tab memanggil `browser.open` saat mount/Go, menutup sesi lama saat URL diganti, memanggil `browser.close` saat tab dihancurkan, menampilkan galat, dan menyediakan dua titik ekstensi (snippet `toolbarExtra`, `viewportWrapper`) untuk tiket berikutnya. Pesan `nav` dari script bantu hanya dipakai untuk memperbarui judul tab, bukan address bar.

## Path yang dimiliki

HANYA tiga berkas ini yang boleh dibuat/diubah:

- `frontend/src/modules/browser/client.ts`
- `frontend/src/modules/browser/index.ts`
- `frontend/src/modules/browser/BrowserTab.svelte`

Dilarang menyentuh: `frontend/src/modules/layout/model.ts` (milik Wiring), `main.ts`, `TerminalTab.svelte`, `settings/pages.ts`, file Go apa pun, `package.json`, dan berkas fitur lain. Jangan menambah dependensi baru.

## Kontrak

Disediakan (rujuk `overview.md` bagian 2.5 dan 2.4):

- `client.ts`:
  - `export interface BrowserSession { sessionId: string; proxyUrl: string }`
  - `export function openBrowser(url: string): Promise<BrowserSession>` = `call<BrowserSession>('browser.open', { url })`
  - `export function closeBrowser(sessionId: string): Promise<void>` = `call('browser.close', { sessionId })` lalu abaikan hasil `{}`.
- `index.ts`: `registerPaneKind({ kind: 'browser', component: BrowserTab, titleFor })` dan `registerPaletteAction({ id: 'browser.open-url', title: 'Open URL in Browser', keywords: ['browser','url','web','localhost','preview'], run })`.
- `BrowserTab.svelte`: props `{ pane, paneId, visible }` ditambah snippet opsional `toolbarExtra?: Snippet` dan `viewportWrapper?: Snippet<[Snippet]>`.

Dipakai (sudah ada, diverifikasi di kode):

- `call<T>(method, params?)` dari `frontend/src/lib/ipc.ts` (impor relatif `../../lib/ipc`).
- `registerPaneKind` dan tipe `PaneKindSpec` dari `../layout/registry` (komponen bertipe `Component<{ pane: Tab; paneId: string; visible: boolean }>`; `titleFor?: (tab: Tab) => string`).
- `registerPaletteAction` dari `../palette/registry` (`PaletteAction { id; title; hint?; keywords?; run }`).
- `layout` dari `../../lib/stores/layout`: `layout.openPane(leaf: NewLeaf)` dan `layout.renameTab(paneId, tabId, title)`.
- Tipe `Tab` dari `../layout/model` (impor `import type`).
- Pesan masuk dari script bantu: `{ src: 'shikigami-browser', sessionId, type: 'nav', url, title }`. Verifikasi wajib: `event.origin === new URL(proxyUrl).origin`, `data.src === 'shikigami-browser'`, `data.sessionId === sessionId` (sessionId lokal saat ini).

Catatan tipe sementara: `PaneKind` belum memuat `'browser'` dan `Tab`/`NewLeaf` belum punya `url` (Wiring yang menambahnya di `model.ts`). Karena itu fitur ini memakai cast sementara dan HARUS memberi komentar `// TODO(wiring): hapus cast setelah model.ts memuat 'browser'/url` pada setiap cast:
- Membaca url awal: `(pane as Tab & { url?: string }).url`.
- Pada `openPane`: `layout.openPane({ kind: 'browser', url, title } as unknown as NewLeaf)` (impor `type NewLeaf` dari `../layout/model`).
- Pada `titleFor`: `(tab as Tab & { url?: string }).url`.
- Pada `registerPaneKind`: bila `kind` ditolak tipe, cast spec dengan `as unknown as PaneKindSpec` (jangan ubah registry).

## Langkah

1. Baca dulu (tanpa mengubah) `frontend/src/modules/docker/index.ts`, `docker/client.ts`, `docker/ContainerPane.svelte` (pola `$props`, `untrack`, `$effect`, impor `layout`), `layout/registry.ts`, `palette/registry.ts`, `lib/ipc.ts`.

2. Buat `client.ts`:
   ```ts
   import { call } from '../../lib/ipc';
   export interface BrowserSession { sessionId: string; proxyUrl: string }
   export function openBrowser(url: string): Promise<BrowserSession> { return call<BrowserSession>('browser.open', { url }); }
   export async function closeBrowser(sessionId: string): Promise<void> { await call('browser.close', { sessionId }); }
   ```
   Tambahkan juga helper murni yang diekspor di berkas ini (dipakai index.ts dan BrowserTab): 
   - `export function normalizeUrl(input: string): string`: `trim`; kosong -> `''`; bila cocok `/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//` biarkan; bila cocok skema tanpa `//` selain `host:port` (mis. `javascript:`, `data:`, `mailto:`) biarkan apa adanya agar server menolaknya sebagai URL tidak valid (jangan diberi `http://`); selain itu awali `http://`. Aturan praktis: bila `^[a-zA-Z][a-zA-Z0-9+.-]*:` cocok DAN bagian setelah `:` bukan angka-port (`/^\d+(\/|\?|#|$)/`), anggap sudah berskema; jika tidak, tambah `http://`. Contoh: `localhost:5173` -> `http://localhost:5173`; `https://x.dev` tetap; `javascript:alert(1)` tetap (ditolak server).
   - `export function hostOf(url: string | undefined): string`: `try { return new URL(url).host } catch { return '' }`.

3. Buat `BrowserTab.svelte` (Svelte 5, `<script lang="ts">`):
   - Impor: `onDestroy, untrack` dari `svelte`; `type { Snippet }`; `type { Tab }`; `layout`; `openBrowser, closeBrowser, normalizeUrl, hostOf` dari `./client`.
   - Props: `let { pane, paneId, visible, toolbarExtra, viewportWrapper }: { pane: Tab; paneId: string; visible: boolean; toolbarExtra?: Snippet; viewportWrapper?: Snippet<[Snippet]> } = $props();`
   - Komentar dokumentasi di atas props, dua butir: `toolbar-extra` (snippet tanpa argumen, dirender di toolbar tepat setelah address bar/tombol Go) dan `viewport-wrapper` (snippet yang menerima snippet iframe sebagai argumen dan membungkusnya; default render iframe polos). Konsumen tiket 02/05/06 mengisinya tanpa mengubah struktur dasar.
   - State: `let input = $state(untrack(() => (pane as Tab & { url?: string }).url ?? ''))`, `let sessionId = $state('')`, `let proxyUrl = $state('')`, `let error = $state('')`, `let loading = $state(false)`. Variabel non-reaktif `let seq = 0` untuk membatalkan respons usang, dan `let destroyed = false`.
   - `async function load(raw: string)`:
     1. `const url = normalizeUrl(raw)`; bila kosong -> `error = 'Masukkan URL terlebih dahulu.'`, return. `input = url`.
     2. `const my = ++seq`; `loading = true`; `error = ''`.
     3. Tutup sesi lama dulu: `const old = sessionId; if (old) { sessionId = ''; proxyUrl = ''; await closeBrowser(old).catch(() => {}); }` (urutan: tutup lama sebelum membuka baru sesuai tiket).
     4. `try { const s = await openBrowser(url); if (my !== seq || destroyed) { void closeBrowser(s.sessionId).catch(() => {}); return; } sessionId = s.sessionId; proxyUrl = s.proxyUrl; } catch (e) { if (my === seq) error = messageOf(e); } finally { if (my === seq) loading = false; }`
     - `messageOf(e)`: `e instanceof Error ? e.message : String(e)`; bila kosong, `'Gagal membuka URL.'`. Galat IPC (URL tidak valid, proxy gagal) tampil apa adanya.
   - Muat awal: `$effect` yang berjalan sekali: `$effect(() => { untrack(() => { if (input) void load(input); }); });` (tanpa membaca state reaktif di luar `untrack` agar tidak berulang). Jangan membuka sesi bila `input` kosong (tab dibuat tanpa url).
   - `onDestroy(() => { destroyed = true; seq++; if (sessionId) void closeBrowser(sessionId).catch(() => {}); });` (sessionId dibaca saat destroy; bila `load` sedang berlangsung, cabang `my !== seq || destroyed` di atas menutup sesi yatim).
   - Listener `message`: `$effect` yang bergantung pada `proxyUrl` dan `sessionId`:
     ```ts
     $effect(() => {
       if (!proxyUrl || !sessionId) return;
       let origin = '';
       try { origin = new URL(proxyUrl).origin; } catch { return; }
       const sid = sessionId;
       const onMsg = (ev: MessageEvent) => {
         if (ev.origin !== origin) return;
         const d = ev.data as { src?: unknown; sessionId?: unknown; type?: unknown; title?: unknown } | null;
         if (!d || typeof d !== 'object' || d.src !== 'shikigami-browser' || d.sessionId !== sid) return;
         if (d.type === 'nav' && typeof d.title === 'string' && d.title.trim()) layout.renameTab(paneId, pane.id, d.title.trim().slice(0, 120));
       };
       window.addEventListener('message', onMsg);
       return () => window.removeEventListener('message', onMsg);
     });
     ```
     Hanya `title` yang dipakai; `url` dari pesan DIABAIKAN (address bar/riwayat milik tiket 02). Pastikan `pane.id` ada di `Tab` (cek `model.ts`; bila bukan `id`, pakai field id tab yang benar). Hindari `layout.renameTab` berulang bila judul sama (bandingkan dengan `pane.title`).
   - Markup: wadah `.browser-tab` (`display:flex; flex-direction:column; height:100%; min-height:0`). Toolbar `.toolbar` berisi: `<input class="address" type="text" bind:value={input} placeholder="http://localhost:5173" spellcheck="false" autocomplete="off" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void load(input); } }} />`, tombol `Go` (`onclick={() => void load(input)}`, `disabled={loading}`), lalu `{@render toolbarExtra?.()}`. Bila `error`, tampilkan `<div class="error" role="alert">{error}</div>` (teks biasa, tanpa `{@html}`).
   - Viewport `.viewport` (`flex:1; min-height:0; position:relative`). Definisikan snippet lokal:
     ```svelte
     {#snippet frame()}
       {#if proxyUrl}
         <iframe class="frame" title="Browser" src={proxyUrl}
           sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals"
           referrerpolicy="no-referrer"></iframe>
       {:else if loading}<div class="hint">Memuat...</div>
       {:else if !error}<div class="hint">Masukkan URL lalu tekan Enter.</div>{/if}
     {/snippet}
     {#if viewportWrapper}{@render viewportWrapper(frame)}{:else}{@render frame()}{/if}
     ```
   - Perilaku `visible`: pada fitur minimal ini iframe tidak ditangguhkan (penangguhan milik tiket 02). Cukup `style:pointer-events` tidak diubah dan `class:hidden={!visible}` pada wadah akar bila pola pane lain melakukannya (cek `ContainerPane.svelte`/`TerminalTab.svelte`; ikuti pola yang sama, jangan mengarang). Iframe tidak boleh memanggil `focus()` otomatis dan tidak menambah listener keyboard global.
   - Gaya `<style>`: pakai variabel CSS tema yang sudah dipakai pane lain (cek nama variabel di `ContainerPane.svelte`; jangan hard-code warna bila ada variabel). `.frame { width:100%; height:100%; border:0; background:#fff; display:block }`. `.error` warna galat dengan variabel tema bila ada.

4. Buat `index.ts`:
   ```ts
   import { registerPaneKind } from '../layout/registry';
   import { registerPaletteAction } from '../palette/registry';
   import { layout } from '../../lib/stores/layout';
   import type { Tab, NewLeaf } from '../layout/model';
   import BrowserTab from './BrowserTab.svelte';
   import { hostOf, normalizeUrl } from './client';
   ```
   - `registerPaneKind({ kind: 'browser', component: BrowserTab, titleFor: (t) => t.title || hostOf((t as Tab & {url?: string}).url) || 'Browser' })` (urutan `title` dahulu agar judul dari pesan `nav` tampil; `index.ts` mengisi `title` awal dengan host). Cast sementara sesuai bagian Kontrak.
   - `registerPaletteAction({ id: 'browser.open-url', title: 'Open URL in Browser', hint: 'Browser', keywords: ['browser','url','web','localhost','preview'], run })` dengan `run`: `const raw = window.prompt('Buka URL di browser internal:', 'http://localhost:'); if (raw === null) return; const url = normalizeUrl(raw); if (!url || url === 'http://localhost:') return; layout.openPane({ kind: 'browser', url, title: hostOf(url) || 'Browser' } as unknown as NewLeaf);`
   - Satu komentar singkat: modul dimuat otomatis lewat `import.meta.glob('./modules/*/index.ts')`; tidak ada edit di `main.ts`.

5. Verifikasi: dari `frontend/` jalankan `npm run build`; lalu `npm run check` (svelte-check). Perbaiki galat tipe/Svelte yang berasal dari tiga berkas ini (kegagalan `check` yang sudah ada sebelum perubahan, atau galat yang hanya muncul karena `model.ts` belum diubah Wiring dan tidak bisa ditutup dengan cast, dicatat di hasil, jangan edit `model.ts`). Jalankan `git status` untuk memastikan hanya tiga berkas di `frontend/src/modules/browser/` yang berubah.

## Perubahan

Dibuat (baru; folder `frontend/src/modules/browser/` belum ada):
- `frontend/src/modules/browser/client.ts`
- `frontend/src/modules/browser/index.ts`
- `frontend/src/modules/browser/BrowserTab.svelte`

Tidak ada berkas yang diubah.

## Wiring

Yang diekspos untuk langkah Wiring (jangan disambungkan sendiri):
- Modul dimuat otomatis oleh `import.meta.glob('./modules/*/index.ts', { eager: true })` di `main.ts`; tidak perlu edit.
- Wiring harus mengedit `frontend/src/modules/layout/model.ts` (checklist `overview.md` bagian 5 butir 3): literal `'browser'` pada `PaneKind`, `url?: string` pada `Tab` dan `NewLeaf`, salinan `url` di `makeLeaf`, dan baris dedupe `sameContent`; periksa juga hydrate/persist agar `url` tidak hilang.
- Setelah itu cast sementara bertanda `TODO(wiring)` di `index.ts` dan `BrowserTab.svelte` (`as Tab & { url?: string }`, `as unknown as NewLeaf`, `as unknown as PaneKindSpec`) dapat dihapus; keberadaannya tidak memblokir build.
- Titik ekstensi untuk tiket berikutnya: prop snippet `toolbarExtra` dan `viewportWrapper` di `BrowserTab.svelte`. Pesan `nav` hanya dipakai untuk judul; penerapan ke address bar/riwayat dikerjakan tiket 02.
- Bergantung pada daemon (fitur `browser-rpc-wiring`) untuk method `browser.open`/`browser.close`.

## Selesai bila

- Tiga berkas di `frontend/src/modules/browser/` ada dan tidak ada berkas lain yang berubah.
- `npm run build` di `frontend/` lulus (guard utama; tanpa unit test); `npm run check` tidak menambah galat baru dari berkas fitur ini.
- Palette memiliki aksi "Open URL in Browser" (id `browser.open-url`) yang membuka tab `kind: 'browser'` dengan `url` ternormalisasi.
- `BrowserTab` memanggil `openBrowser` saat mount/Go, menutup sesi lama sebelum membuka baru, memanggil `closeBrowser` pada `onDestroy`, menampilkan galat sebagai teks, dan merender iframe dengan sandbox `allow-scripts allow-same-origin allow-forms allow-popups allow-modals`.
- Pesan `message` dengan origin, `src`, atau `sessionId` yang tidak cocok diabaikan; pesan valid hanya memperbarui judul.
- Snippet `toolbarExtra` dan `viewportWrapper` ada dan terdokumentasi lewat komentar `toolbar-extra` / `viewport-wrapper` di komponen.

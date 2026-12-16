# Plan: Pintasan Open in Browser di tab terminal

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-04-browser-detect.md`
- Fitur: `detect-shortcut-ui`
- ownedPaths: `frontend/src/modules/terminal/OpenInBrowser.svelte`
- Depends on foundation: tidak (`hasFoundation=false`; lihat overview.md bagian 4)

## Tujuan

Membuat komponen Svelte 5 `OpenInBrowser.svelte` yang, selama tab terminal aktif, berlangganan output sesi, memakai `createDevServerDetector` (dikerjakan fitur paralel `detect-parser`) untuk mendeteksi URL dev server lokal, lalu menampilkan chip "Open in Browser" di pojok kanan atas. Klik chip membuka tab browser lewat `openBrowserTab(url)`. Komponen tidak mencuri fokus xterm dan tidak memproses output saat tidak aktif.

## Path yang dimiliki

HANYA ini yang boleh disentuh:

- `frontend/src/modules/terminal/OpenInBrowser.svelte` (dibuat baru)

Dilarang menyentuh: `TerminalTab.svelte` (pemasangan dilakukan langkah Wiring), `devserver-detect.ts` (milik `detect-parser`; jangan dibuat, jangan diubah), `terminal-client.ts`, berkas lain di `frontend/src/modules/browser/`, `layout/model.ts`, overview.md, tiket, dan plan lain.

## Kontrak

Kontrak lengkap ada di overview.md bagian 2; jangan didefinisikan ulang. Yang dipakai fitur ini:

- Dari `./devserver-detect` (dibuat `detect-parser`): `createDevServerDetector(opts: { onDetect: (url: DetectedUrl) => void; flushMs?: number; maxBuffer?: number }): DevServerDetector`, tipe `DetectedUrl` (= `string`), dan `DevServerDetector` dengan `push(chunk)`, `dismiss(url)`, `reset()`, `dispose()`.
- Dari `./terminal-client`: `subscribeOutput(id: string, fn: (ev: OutputEvent) => void): () => void`, `base64ToBytes(s: string): Uint8Array`; `OutputEvent` memuat `data: string` (base64) dan `offset: number`.
- Dari `../browser` (`frontend/src/modules/browser/index.ts`): `openBrowserTab(url: string)`.

Yang disediakan:

- Komponen default-export `OpenInBrowser.svelte` dengan props `{ sessionId: string; active: boolean }`. Tanpa event keluar. Efek samping: `openBrowserTab(url)`.

Tidak ada pesan IPC/RPC baru.

## Langkah

1. Pastikan `frontend/src/modules/terminal/devserver-detect.ts` ada. Bila belum (parser paralel belum selesai), pakai stub sementara LOKAL di dalam `OpenInBrowser.svelte` (fungsi `createDevServerDetector` dengan tanda tangan kontrak, no-op), bukan berkas baru. Impor final harus `import { createDevServerDetector, type DetectedUrl } from './devserver-detect';`. Hapus stub dan ganti impor begitu berkas parser ada; sebelum selesai, cek ulang keberadaan berkas itu.

2. Buat `frontend/src/modules/terminal/OpenInBrowser.svelte` dengan `<script lang="ts">` (gaya sama dengan `PromptBar.svelte`: `$props()` bertipe, CSS di `<style>` memakai variabel tema dengan fallback):
   - Impor: `onDestroy` dari `svelte`; `subscribeOutput`, `base64ToBytes` dari `./terminal-client`; `openBrowserTab` dari `../browser`; `createDevServerDetector`, `type DetectedUrl` dari `./devserver-detect`.
   - Props: `let { sessionId, active }: { sessionId: string; active: boolean } = $props();`
   - State: `let offeredUrl = $state<string | null>(null);`
   - Satu detector untuk umur komponen: `const detector = createDevServerDetector({ onDetect: (url: DetectedUrl) => { offeredUrl = url; } });` (default `flushMs` 300 dan `maxBuffer` 4096). Jangan reset detector saat `active` berganti.
   - `onDestroy(() => detector.dispose());` Jangan memanggil `dispose` di cleanup `$effect` `active`.
   - Langganan: 
     ```ts
     $effect(() => {
       if (!active) return;
       const decoder = new TextDecoder('utf-8');
       const off = subscribeOutput(sessionId, (ev) => {
         detector.push(decoder.decode(base64ToBytes(ev.data), { stream: true }));
       });
       return () => off();
     });
     ```
     Decoder baru per langganan (sendiri per komponen/aktivasi) dengan `stream: true`; tidak ada pemrosesan lain di jalur callback selain decode dan `push`.
   - Handler:
     - `function openOffered() { const url = offeredUrl; if (!url) return; openBrowserTab(url); detector.dismiss(url); offeredUrl = null; }`
     - `function closeOffered() { const url = offeredUrl; if (!url) return; detector.dismiss(url); offeredUrl = null; }`
     - `function stop(e: PointerEvent) { e.stopPropagation(); }`
   - Markup: `{#if active && offeredUrl}` membungkus `<div class="oib" onpointerdown={stop}>` berisi dua `<button type="button">`: `.open` (`onclick={openOffered}`, `title={offeredUrl}`, berisi `<span class="label">Open in Browser</span><span class="url">{offeredUrl}</span>`) dan `.close` (`onclick={closeOffered}`, `aria-label="Tutup saran Open in Browser"`, isi `×`). Tanpa `autofocus`, tanpa `tabindex` positif. Untuk mencegah tombol mengambil fokus dari xterm, tambahkan `onmousedown={(e) => e.preventDefault()}` pada kedua tombol (klik tetap terkirim).
   - CSS (di `<style>`):
     - `.oib { position: absolute; top: 6px; right: 44px; z-index: 34; display: flex; align-items: center; max-width: min(360px, calc(100% - 64px)); background: var(--bg-elev, #24242a); border: 1px solid var(--border, #35353d); border-radius: 6px; color: var(--fg, #e6e6ea); font-size: 12px; overflow: hidden; }` (right 44px agar tidak menutupi `.bar-toggle` di right 14px lebar 24px; z-index 34 di bawah `.bar-toggle` 35 dan menu 9000).
     - `button { font: inherit; color: inherit; background: transparent; border: 0; cursor: pointer; }`; `button:hover { background: var(--bg-hover, #2f2f37); }`
     - `.open { display: flex; gap: 6px; align-items: center; min-width: 0; padding: 4px 8px; }`; `.label { flex: none; color: var(--accent, #5b94ff); }`; `.url { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }`
     - `.close { flex: none; padding: 4px 8px; border-left: 1px solid var(--border, #35353d); }`
     - Tanpa warna hard-coded selain fallback variabel tema.
   - Chip memakai pembungkus absolute sendiri; tidak membutuhkan perubahan CSS `TerminalTab` (`.term-wrap` sudah `position: relative`).

3. Hapus stub sementara bila dipakai (langkah 1), pastikan tidak ada impor tak terpakai.

4. Jalankan guard (lihat Selesai bila). Bila `devserver-detect.ts` belum ada saat build, build akan gagal pada impor tersebut; itu diharapkan dan bukan alasan membuat berkas itu. Dalam kasus itu verifikasi tipe dengan stub lokal, lalu laporkan bahwa impor final menunggu parser.

## Perubahan

- Baru: `frontend/src/modules/terminal/OpenInBrowser.svelte`
- Tidak ada berkas lain diubah.

## Wiring

Fitur ini hanya mengekspos komponen `OpenInBrowser.svelte` (props `{ sessionId: string; active: boolean }`). JANGAN menyambungkannya sendiri. Langkah wiring (overview.md bagian 5) nanti menambah di `TerminalTab.svelte`:
- impor `import OpenInBrowser from './OpenInBrowser.svelte';`
- pemakaian `<OpenInBrowser {sessionId} active={visible} />` di dalam `.term-wrap`.

## Selesai bila

- `OpenInBrowser.svelte` ada, tanpa stub tersisa kecuali parser memang belum ada (dilaporkan), dan mengimpor `createDevServerDetector` dari `./devserver-detect`, `openBrowserTab` dari `../browser`, `subscribeOutput`/`base64ToBytes` dari `./terminal-client`.
- Satu instance detector seumur komponen; `$effect` hanya bergantung `active` dan meng-unsubscribe di cleanup; `dispose` hanya di `onDestroy`.
- Chip hanya dirender saat `active && offeredUrl`; klik chip memanggil `openBrowserTab`, `dismiss`, lalu `offeredUrl = null`; tombol tutup berlabel `aria-label` hanya `dismiss` + menyembunyikan chip; `pointerdown` di-stopPropagation; tidak ada autofocus.
- Guard (tanpa unit test): `npm run build` di `frontend/` sukses (dan `npm run check` tanpa galat baru pada berkas ini) setelah parser tersedia; `go build ./...` tetap lulus (tidak ada perubahan Go).
- `git status` menunjukkan hanya `OpenInBrowser.svelte` yang berubah/baru dari fitur ini.

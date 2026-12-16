# Plan: Riwayat navigasi dan kontrol back/forward/reload/stop

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-02-browser-tab.md` (epic `internal-browser-ticket-02-browser-tab`)
- Overview (kontrak bersama, bagian 2.2 s.d. 2.4): `docs/plans/internal-browser-ticket-02-browser-tab/overview.md`
- Fitur: `browser-history-nav`
- ownedPaths:
  - `frontend/src/modules/browser/history.ts`
  - `frontend/src/modules/browser/messages.ts`
  - `frontend/src/modules/browser/NavBar.svelte`
- Bergantung pada foundation: ya. Foundation (`00-foundation.md`) sudah membuat STUB ketiga berkas ini (diawali komentar `// STUB foundation: ...`) dan `npm run build` sudah lulus. Fitur ini MENIMPA seluruh isi stub, termasuk menghapus komentar `STUB`.

## Tujuan

Menyediakan tiga bagian frontend murni untuk tab browser:

1. `history.ts`: riwayat navigasi per tab (fungsi murni + store Svelte per tab, hanya memori).
2. `messages.ts`: listener pesan `postMessage` dari script bantu proxy dengan verifikasi ketat, konversi URL ruang-proxy ke URL asli, dan hook `onBrowserMessage` untuk tiket 6.
3. `NavBar.svelte`: toolbar navigasi (Back, Forward, Reload/Stop, address bar, Buka di browser sistem, Kunci), indikator memuat, baris galat + Coba lagi, dan container slot `extra`.

Semua acceptance criteria fitur `browser-history-nav` di tiket harus terpenuhi. Perakitan ke `BrowserTab.svelte` BUKAN bagian fitur ini.

## Path yang dimiliki

HANYA tiga berkas ini yang boleh diubah:

- `frontend/src/modules/browser/history.ts`
- `frontend/src/modules/browser/messages.ts`
- `frontend/src/modules/browser/NavBar.svelte`

Dilarang menyentuh: `BrowserTab.svelte`, `tabs.ts`, `lifecycle.ts` (milik `browser-tab-lifecycle`), `index.ts`, `client.ts`, `layout/model.ts`, `lib/stores/layout.ts`, `persist/*`, `main.ts`, `internal/`, `cmd/`, `modules/terminal/`, `modules/settings/`, `browser/responsive|emulation|detect/`. Jangan mengubah `overview.md`. Jika butuh perubahan di luar tiga berkas ini, catat di hasil akhir (diselesaikan Wiring), jangan edit. Tanpa dependensi baru, tanpa unit test.

## Kontrak

Signature persis sesuai overview bagian 2.2 s.d. 2.4; jangan diubah.

### Disediakan

`history.ts`: `HistoryEntry`, `TabHistory`, `MAX_ENTRIES = 100`, `emptyHistory`, `push`, `replace`, `back`, `forward`, `canBack`, `canForward`, `current`, `historyFor(tabId)` (store `Readable<TabHistory>` + `push/replace/back/forward/reset`), `dropHistory(tabId)`.

`messages.ts`: tipe `NavMessage`, `subscribeNav(opts)` dengan `getSessionId`, `getProxyOrigin`, `getSource?`, `onNav`; `onBrowserMessage(handler)`.

`NavBar.svelte`: props `{ tabId, url, loading, error, canBack, canForward, locked, onBack, onForward, onReload, onStop, onNavigate, onOpenExternal, onToggleLock, onRetry, extra? }`.

### Dipakai

- `normalizeUrl(input: string): string | null` dari `./tabs` (impor HANYA ini ke NavBar; versi lama di `./client` JANGAN dipakai). `tabs.ts` tidak boleh mengimpor `NavBar`.
- `svelte/store` (`writable`, `Readable`), `svelte` (`Snippet`).
- `history.ts` tidak mengimpor DOM, IPC (`lib/ipc`, `client.ts`), maupun modul lain di repo.

## Langkah

### 1. `history.ts` (tulis ulang penuh)

Murni, tanpa efek samping DOM/IPC; semua fungsi mengembalikan objek baru dan tidak memutasi masukan (salin array dengan `slice`/spread).

```ts
import { writable, type Readable } from 'svelte/store';
export interface HistoryEntry { url: string; title: string }
export interface TabHistory { entries: HistoryEntry[]; index: number }   // index -1 bila kosong
export const MAX_ENTRIES = 100;
```

Fungsi:

- `emptyHistory(): TabHistory` -> `{ entries: [], index: -1 }`.
- `current(h)`: `h.entries[h.index] ?? null` (aman untuk index -1).
- `push(h, e)`:
  - Bila ada entri aktif dan `entries[index].url === e.url`: kembalikan riwayat baru dengan entri aktif diganti `{ url, title: e.title }` (forward TIDAK dibuang; hanya title yang diperbarui). Bila title kosong dan entri lama punya title, pertahankan title lama.
  - Selain itu: `entries = [...entries.slice(0, index + 1), { ...e }]` (buang forward), `index = entries.length - 1`; bila panjang > `MAX_ENTRIES`, buang entri tertua dengan `slice(entries.length - MAX_ENTRIES)` lalu `index = entries.length - 1`.
- `replace(h, e)`: bila kosong (`index < 0`) setara `push` ke riwayat kosong; selain itu ganti entri aktif dengan `{ ...e }`.
- `back(h)`: bila `!canBack(h)` kembalikan `h` yang sama; selain itu `{ entries: h.entries, index: h.index - 1 }`.
- `forward(h)`: simetris (`index + 1`), batas -> `h` yang sama.
- `canBack(h)`: `h.index > 0`. `canForward(h)`: `h.index >= 0 && h.index < h.entries.length - 1`.

Store per tab:

- `const stores = new Map<string, ReturnType<typeof create>>()` di level modul. `create()` memakai `writable<TabHistory>(emptyHistory())` dan mengembalikan `{ subscribe, push: (e) => update(h => push(h, e)), replace, back, forward, reset: () => set(emptyHistory()) }`. Hati-hati pada nama: di dalam objek store, panggil fungsi murni lewat alias impor lokal (mis. `const pushPure = push`) agar tidak rekursif.
- `historyFor(tabId)`: ambil dari Map, buat bila belum ada, kembalikan objek yang SAMA untuk `tabId` yang sama. Tipe kembalian sesuai overview 2.2.
- `dropHistory(tabId)`: `stores.delete(tabId)` (idempoten).

### 2. `messages.ts` (tulis ulang penuh)

Impor hanya tipe/utilitas bawaan; tanpa log (`console.*`) pada jalur pesan.

```ts
export type NavMessage = { src: 'shikigami-browser'; sessionId: string; type: 'nav'; url: string; title: string }
```

Helper internal (tidak diekspor kecuali perlu):

- `verify(ev: MessageEvent, o: { sessionId: string | undefined; proxyOrigin: string | undefined; source: Window | null | undefined }): { sessionId: string; type: string; data: Record<string, unknown> } | null`:
  1. `sessionId` dan `proxyOrigin` harus terisi (tidak undefined/kosong); jika tidak -> `null`.
  2. `ev.origin === proxyOrigin` (banding string persis).
  3. Bila `source` adalah objek Window (truthy), `ev.source === source`; bila `getSource` mengembalikan `null`/`undefined`, aturan source dilewati.
  4. `ev.data` objek non-null, `data.src === 'shikigami-browser'`, `data.sessionId === sessionId`, `typeof data.type === 'string'`.
  5. Gagal di langkah mana pun -> `null` diam-diam.
- `proxyToOrigin(url: string, proxyOrigin: string, sessionId: string): string | null`:
  - `new URL(url)` dalam try/catch (gagal -> `null`).
  - Bila `u.origin === proxyOrigin` dan `u.pathname` diawali `/p/<sessionId>/`: potong prefix itu; sisanya `seg` = bagian sampai `/` berikutnya (atau seluruh sisa), `rest` = sisanya mulai dari `/` (atau `/` bila tidak ada). `seg` kosong -> `null`. Skema: bila `seg` diawali `https~` -> `https` dan host = `seg.slice(6)`; selain itu `http` dan host = `seg`. Hasil: `` `${scheme}://${host}${rest}${u.search}${u.hash}` ``.
  - Bila `u.origin === proxyOrigin` tetapi path tidak cocok pola proxy -> `null` (jangan menaruh alamat proxy ke address bar).
  - Selain itu (URL asli) -> kembalikan `url` apa adanya.
  - Validasi akhir: protokol hasil `http:`/`https:` (parse ulang), jika tidak -> `null`.
- Registri hook: `const browserHandlers = new Set<(m: { sessionId: string; type: string; data: unknown }) => void>()`.

Ekspor:

- `onBrowserMessage(handler)`: tambah ke Set; kembalikan fungsi unsubscribe idempoten (`delete`). Pembungkus handler dipanggil di try/catch agar galat satu handler tidak mengganggu yang lain atau `onNav`.
- `subscribeNav(opts)`:
  - Pasang SATU `window.addEventListener('message', listener)`. Listener: `const v = verify(ev, { sessionId: opts.getSessionId(), proxyOrigin: opts.getProxyOrigin(), source: opts.getSource?.() })`; `null` -> return.
  - Teruskan SEMUA pesan lolos verifikasi dasar ke semua handler `onBrowserMessage` dengan `{ sessionId: v.sessionId, type: v.type, data: v.data }`.
  - Hanya bila `v.type === 'nav'`: `typeof data.url === 'string'`; konversi via `proxyToOrigin`; hasil `null` -> abaikan. `title = typeof data.title === 'string' ? data.title.slice(0, 200) : ''`. Panggil `opts.onNav({ url, title })`.
  - Kembalikan `unsubscribe` idempoten: flag `active`, panggil `window.removeEventListener` sekali, panggilan berikutnya no-op.
  - Catatan: handler `onBrowserMessage` hanya menerima pesan dari listener `subscribeNav` yang aktif (tidak ada listener terpisah), sehingga tidak ada pesan ganda per tab selain dari tab yang memverifikasinya.

### 3. `NavBar.svelte` (tulis ulang penuh)

`<script lang="ts">` Svelte 5 runes. Impor: `import type { Snippet } from 'svelte'` dan `import { normalizeUrl } from './tabs'`. Ambil semua props lewat satu `$props()` dengan anotasi tipe persis overview 2.4 (`tabId` dipakai untuk `id`/atribut, mis. `data-tab-id`, agar tidak ada peringatan unused).

State lokal:

- `let value = $state(url)`, `let focused = $state(false)`, `let inlineError = $state<string | null>(null)`.
- `$effect` sinkron: bila `!focused`, `value = url` (baca `url` dan `focused` sebagai dependensi). Saat `focused === true` perubahan `url` TIDAK menimpa `value`. Saat fokus hilang (blur) tanpa submit: `focused = false; inlineError = null;` dan `value = url`.
- `onfocus`: `focused = true`, `select()` isi input (`(e.currentTarget as HTMLInputElement).select()`).
- `onkeydown`: `Enter` -> `preventDefault`, panggil `submit()`; `Escape` -> `value = url; inlineError = null;` lalu `blur()` input.
- `submit()`: `const n = normalizeUrl(value)`; `null` -> `inlineError = 'URL tidak valid'` dan RETURN tanpa `onNavigate`; selain itu `inlineError = null; value = n; onNavigate(n);` lalu blur input (sehingga `focused = false` dan address bar kemudian mengikuti `url` dari prop begitu halaman melapor). Ganti `inlineError = null` saat pengguna mengetik (`oninput`).

Markup (urutan wajib):

```
<div class="navbar" data-tab-id={tabId}>
  <div class="toolbar">
    Back button (disabled={!canBack}, aria-label="Kembali", title="Kembali", onclick={onBack})
    Forward button (disabled={!canForward}, aria-label="Maju")
    {#if loading} Stop button (aria-label="Hentikan", onclick={onStop}) {:else} Reload button (aria-label="Muat ulang", onclick={onReload}) {/if}
    <input class="address" type="text" bind:value ... aria-invalid={inlineError ? 'true' : undefined} aria-label="Alamat" placeholder="http://localhost:5173" spellcheck="false" autocomplete="off" />
    Open external button (aria-label="Buka di browser sistem", onclick={onOpenExternal})
    Lock button (aria-label={locked ? 'Buka kunci tab' : 'Kunci tab'}, aria-pressed={locked}, class:active={locked}, onclick={onToggleLock})
    {@render extra?.()}
  </div>
  {#if loading}<div class="progress" role="progressbar" aria-label="Memuat"></div>{/if}
  {#if inlineError}<div class="inline-error" role="alert">{inlineError}</div>{/if}
  {#if error}<div class="error" role="alert"><span>{error}</span><button class="retry" onclick={onRetry}>Coba lagi</button></div>{/if}
</div>
```

Aturan:

- `{@render extra?.()}` HARUS dirender di dalam `.toolbar`, setelah tombol Kunci, dan container toolbar tidak boleh `overflow: hidden`/menyembunyikan konten slot.
- Semua tombol `type="button"`. Jangan pakai `stopPropagation` pada event keyboard/pointer dan jangan beri `tabindex` positif (agar pintasan keyboard pane tetap jalan). Tidak ada `pointer-events` kustom pada elemen yang menutupi viewport.
- Ikon: SVG inline kecil `<svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true">` (panah kiri/kanan, panah melingkar untuk reload, X untuk stop, kotak+panah keluar untuk buka eksternal, gembok untuk kunci: badan persegi + busur; tampilan gembok terbuka/tertutup boleh dibedakan lewat busur). Tanpa pustaka ikon baru.
- Indikator memuat: `.progress` bar tipis (tinggi 2px, warna `var(--accent, #6aa8e8)`) dengan animasi CSS indeterminate (gerak kiri-kanan via `@keyframes`); hormati `@media (prefers-reduced-motion: reduce)` (animasi dimatikan, bar statis).
- Gaya mengikuti `BrowserTab.svelte` lama: `.toolbar { flex: none; display: flex; gap: 6px; align-items: center; padding: 6px 8px; border-bottom: 1px solid var(--border, #333); background: var(--bg-elev, #222); }`; `.address` flex:1, min-width:0, font monospace 13px, border `var(--border)`; tombol ikon 26x26, hover `var(--bg-hover, #2c2c2c)`, disabled opacity 0.4; `.active` (kunci) memakai warna `var(--accent)`; focus-visible outline `2px solid var(--accent, #6aa8e8)`; `.error`/`.inline-error` memakai `var(--danger, #e49a9a)`, `overflow-wrap: anywhere`. Root `.navbar { flex: none; }`.
- Teks UI Indonesia: "Kembali", "Maju", "Muat ulang", "Hentikan", "Buka di browser sistem", "Kunci tab", "Buka kunci tab", "Coba lagi", "URL tidak valid".

### 4. Verifikasi lokal

- Grep sendiri: tidak ada `STUB` tersisa di tiga berkas; `history.ts` tidak punya `import` selain `svelte/store`; NavBar hanya mengimpor `normalizeUrl` dari `./tabs`.
- `cd frontend && npm run build` lulus.
- `cd frontend && npm run check` (informatif): tidak boleh ada galat baru pada tiga berkas ini.
- `go build ./...` tetap lulus (tidak ada perubahan Go).

## Perubahan

Diubah (menimpa stub foundation):

- `frontend/src/modules/browser/history.ts`
- `frontend/src/modules/browser/messages.ts`
- `frontend/src/modules/browser/NavBar.svelte`

Tidak ada berkas dibuat/dihapus lainnya.

## Wiring

Yang diekspos untuk disambungkan nanti (JANGAN disambungkan di fitur ini):

- `browser-tab-lifecycle` (`BrowserTab.svelte`) memakai: `historyFor(pane.id)`/`dropHistory`; `subscribeNav({ getSessionId, getProxyOrigin, getSource: () => iframeEl?.contentWindow, onNav })`; `<NavBar tabId url loading error canBack canForward locked onBack onForward onReload onStop onNavigate onOpenExternal onToggleLock onRetry extra={toolbarExtra} />`.
- `index.ts` (langkah Wiring) menambah ekspor `historyFor` dan tipe `TabHistory`, `HistoryEntry`; fitur ini tidak mengubah `index.ts`.
- `onBrowserMessage` disiapkan untuk tiket 6 (pesan `console`/`error`); tidak ada konsumen di epic ini.
- Catatan untuk Wiring: `NavBar` menyalurkan nilai ternormalisasi ke `onNavigate`; `onNavigate` yang menyebabkan pemuatan ulang/`browser.open` ditangani `BrowserTab.svelte`.

## Selesai bila

- Ketiga berkas ditulis penuh sesuai signature overview 2.2 s.d. 2.4; tidak ada komentar `STUB`.
- `history.ts`: murni, tanpa impor DOM/IPC (selain `svelte/store`); `push` setelah `back` membuang forward; `push` URL sama berurutan hanya mengganti title; panjang <= `MAX_ENTRIES`; `back`/`forward` di batas mengembalikan riwayat yang sama tanpa melempar; `historyFor` mengembalikan store sama per `tabId`; `dropHistory` idempoten.
- `messages.ts`: pesan dengan origin lain, `sessionId`/`src` salah, `event.source` tidak cocok (bila `getSource` mengembalikan Window), atau `url` bukan http/https diabaikan; tipe selain `'nav'` hanya diteruskan ke `onBrowserMessage`; URL proxy dikonversi ke URL asli (`https~` -> `https`); `title` dipotong 200; unsubscribe idempoten dan melepas listener.
- `NavBar.svelte`: Back/Forward disabled sesuai prop; Reload berubah menjadi Stop saat `loading`; address bar mengikuti `url` namun tidak menimpa teks saat fokus; input tanpa scheme dinormalisasi (`localhost:5173` -> `http://localhost:5173`) dan input tidak valid hanya menampilkan galat inline tanpa `onNavigate`; tombol Kunci memakai `aria-pressed`; indikator memuat, baris galat + "Coba lagi", dan `{@render extra?.()}` di toolbar.
- Tidak ada berkas di luar tiga ownedPaths yang berubah (`git status` bersih di luar itu).
- Guard: `cd frontend && npm run build` sukses (dan `go build ./...` tetap lulus); tanpa unit test.

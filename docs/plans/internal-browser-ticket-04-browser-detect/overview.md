# Overview plan: internal-browser-ticket-04-browser-detect

Tiket: `docs/tickets/internal-browser-ticket-04-browser-detect.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

## 1. Ringkasan epic dan urutan eksekusi

Epic ini mendeteksi URL dev server lokal dari output terminal sesi aktif dan menampilkan chip "Open in Browser" di pojok tab terminal. Klik chip memanggil `openBrowserTab(url)` (tiket 02). Hanya frontend; tidak ada perubahan Go/daemon.

Urutan eksekusi:

1. **Foundation: tidak ada** (`hasFoundation=false`). Kontrak tipe cukup ditulis di dokumen ini; kedua fitur hanya berbagi tipe `DetectedUrl` dan `createDevServerDetector`, dan tiap fitur membuat berkasnya sendiri. Tidak ada `00-foundation.md`.
2. **Fitur paralel**: `detect-parser` dan `detect-shortcut-ui`.
3. **Wiring**: satu impor + satu pemakaian di `TerminalTab.svelte`, verifikasi build dan manual.

Keadaan kode saat ini (sudah dicek):
- `frontend/src/modules/browser/index.ts` sudah ada dan mengekspor `openBrowserTab(url: string)` (juga `findBrowserTab`, `normalizeUrl`). Modul dimuat otomatis lewat `import.meta.glob('./modules/*/index.ts')`.
- `frontend/src/modules/terminal/terminal-client.ts` sudah mengekspor `OutputEvent { data: string; offset: number }`, `base64ToBytes(s): Uint8Array`, dan `subscribeOutput(id, fn): () => void`.
- `TerminalTab.svelte` punya props `sessionId`, `visible`; `.term-wrap` bersifat `position: relative` dengan grid dua baris (terminal + prompt bar); `.bar-toggle` berada `position:absolute; top:6px; right:14px; width:24px; z-index:35`.
- Skrip: `npm run build` (vite build) dan `npm run check` (svelte-check) di `frontend/`.

## 2. Kontrak bersama

### Tipe dan API (`frontend/src/modules/terminal/devserver-detect.ts`)

```ts
export type DetectedUrl = string; // URL ternormalisasi, mis. "http://localhost:5173"
export function stripAnsi(s: string): string;
export function extractLocalUrls(text: string): DetectedUrl[]; // murni, urut kemunculan, unik dalam satu panggilan
export interface DevServerDetector {
  push(chunk: string): void;        // murah: hanya concat + potong + jadwalkan SATU timer
  dismiss(url: DetectedUrl): void;  // tandai sudah ditawarkan/ditutup
  reset(): void;                    // kosongkan buffer dan daftar offered
  dispose(): void;                  // batalkan timer; push berikutnya no-op
}
export function createDevServerDetector(opts: {
  onDetect: (url: DetectedUrl) => void;
  flushMs?: number;    // default 300
  maxBuffer?: number;  // default 4096 (ekor terakhir)
}): DevServerDetector;
```

Aturan perilaku yang harus dipatuhi bersama:
- Pola URL: `http(s)://localhost:PORT[/path]`, `127.0.0.1`, `[::1]`, `0.0.0.0` (dinormalisasi ke `localhost`). Port wajib. Hanya http/https. Buang tanda baca akhir (`.`, `,`, `)`/`]` tak berpasangan, kutip). Hasil normalisasi = kunci dedupe.
- Detector berstatus per sesi: `offered` dipertahankan seumur instance. `onDetect` dipanggil sekali per URL baru.

### Komponen (`frontend/src/modules/terminal/OpenInBrowser.svelte`)

- Props: `{ sessionId: string; active: boolean }`. Tanpa event keluar. Efek samping: `openBrowserTab(url)`.
- Memakai dari luar epic (jangan didefinisikan ulang):
  - `openBrowserTab` dari `../browser` (`frontend/src/modules/browser/index.ts`).
  - `subscribeOutput`, `base64ToBytes` dari `./terminal-client`.
- Pemakaian di `TerminalTab.svelte`: `<OpenInBrowser {sessionId} active={visible} />`.

### Pesan IPC / RPC

Tidak ada pesan IPC atau RPC baru. Satu-satunya aliran data adalah `subscribeOutput` yang sudah ada.

### Konvensi

- Paket/folder: `frontend/src/modules/terminal/` (dua berkas baru). Folder `frontend/src/modules/browser/detect/` milik epic ini tetapi dibiarkan kosong/tidak dibuat bila tidak perlu.
- Svelte 5 runes, gaya sama dengan `PromptBar.svelte`. Komentar dan teks UI boleh Indonesia/Inggris sesuai berkas sekitar; identifier Inggris.
- CSS memakai variabel tema yang sudah ada (`--bg-elev`, `--border`, `--fg`, `--accent`, `--bg-hover`) dengan fallback seperti di `PromptBar.svelte`; tanpa warna hard-coded baru.

## 3. Daftar fitur

### detect-parser
- Scope: buat `devserver-detect.ts` berisi `stripAnsi` (CSI, OSC berakhir BEL/`ESC \`, escape dua karakter), `extractLocalUrls`, dan `createDevServerDetector` (buffer ekor `maxBuffer`, satu timer flush `flushMs`, saat flush strip ANSI + ekstrak + `onDetect` untuk URL belum offered, lalu kosongkan buffer menyisakan ekor ~256 karakter). `push` tidak boleh regex/strip sinkron. File murni: tanpa impor Svelte, xterm, atau modul browser. Acceptance lengkap ada di tiket.
- ownedPaths:
  - `frontend/src/modules/terminal/devserver-detect.ts`

### detect-shortcut-ui
- Scope: buat `OpenInBrowser.svelte` (props `{sessionId, active}`). Satu instance detector seumur komponen (jangan reset saat `active` berganti); `$effect` yang bergantung `active` melakukan `subscribeOutput` dengan `TextDecoder` `{stream:true}` sendiri dan cleanup unsubscribe (jangan `dispose` detector di cleanup `active`; dispose hanya saat komponen dilepas, mis. lewat `onDestroy`/cleanup efek terpisah). State `offeredUrl: string | null` (hanya URL terbaru). Chip dirender bila `active && offeredUrl`, pojok kanan atas, `position:absolute` dengan `right` sekitar 44px agar tidak menutupi `.bar-toggle` (right 14px, lebar 24px), z-index di atas xterm tapi di bawah menu konteks (mis. 34; `.bar-toggle` 35, menu 9000), teks "Open in Browser" + URL ellipsis, tombol tutup ber-`aria-label`, `onpointerdown` stopPropagation, tanpa autofocus. Klik chip: `openBrowserTab(url)`, `detector.dismiss(url)`, `offeredUrl = null`. Klik tutup: `dismiss` + `offeredUrl = null`. Chip memakai pembungkus absolute sendiri sehingga tidak perlu mengubah CSS `TerminalTab`. Boleh memakai stub sementara untuk `createDevServerDetector` selama parser belum selesai; hapus stub setelah berkas parser ada (jangan membuat berkas `devserver-detect.ts`; impor saja dari `./devserver-detect`).
- ownedPaths:
  - `frontend/src/modules/terminal/OpenInBrowser.svelte`

Catatan: `TerminalTab.svelte` ada di Path yang dimiliki tiket tetapi pemasangannya adalah langkah Wiring (bagian 5), bukan milik fitur mana pun.

## 4. Foundation

Tidak ada. Alasan: kedua fitur hanya berbagi tipe kecil yang sudah dikunci di bagian 2, dan semua dependensi luar (`openBrowserTab`, `subscribeOutput`, `base64ToBytes`) sudah ada di repo. `hasFoundation=false`, tidak ada `00-foundation.md`.

## 5. Wiring checklist

Dikerjakan agen wiring setelah kedua fitur selesai, dan hanya ini:

1. Di `frontend/src/modules/terminal/TerminalTab.svelte` tambahkan tepat satu baris impor setelah impor `PromptBar`:
   `import OpenInBrowser from './OpenInBrowser.svelte';`
2. Tambahkan tepat satu pemakaian di dalam `<div class="term-wrap">`, sebelum `</div>` penutup, dekat blok `PromptBar` (sebelum/sesudah baris `{#if vaultMenu}`):
   `<OpenInBrowser {sessionId} active={visible} />`
3. Tidak ada perubahan lain di berkas itu (logika, gaya, grid). Periksa dengan `git diff` bahwa hanya dua baris bertambah.
4. Pastikan `OpenInBrowser.svelte` mengimpor `openBrowserTab` dari `../browser` (titik ekspor tiket 02). Tidak ada pendaftaran pane kind, tidak ada perubahan `layout/model.ts`, tidak ada RPC, tidak ada entri `main.ts`.
5. Stub sementara (bila ada) di `OpenInBrowser.svelte` sudah dihapus.
6. Jalankan Build guard (bagian 6).
7. Verifikasi manual (dicatat, bila lingkungan memungkinkan): jalankan
   `node -e "console.log('  \u001b[32m➜\u001b[39m  Local:   \u001b[36mhttp://localhost:\u001b[1m5173\u001b[22m/\u001b[39m')"`
   di terminal: chip muncul, klik membuka tab browser, ulangi perintah: chip tidak muncul lagi; `yes`/`cat` file besar: CPU/memori tidak melonjak.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` (di root repo; tidak ada perubahan Go, harus tetap lulus)
- `npm run build` di `frontend/` (vite build). Disarankan juga `npm run check` (svelte-check) di `frontend/` untuk galat tipe, bila sebelumnya bersih.

## 7. Aturan paralel

- Tiap agent hanya menyentuh `ownedPaths` fiturnya. `detect-parser` hanya `devserver-detect.ts`; `detect-shortcut-ui` hanya `OpenInBrowser.svelte`.
- Dilarang menyentuh: `TerminalTab.svelte` (wiring), `terminal-client.ts`, `links.ts`, `links-detect.ts`, berkas lain di `frontend/src/modules/browser/` di luar `detect/`, `internal/`, `cmd/`, `layout/model.ts`, dan tiket/plan lama.
- Patuhi kontrak tipe di bagian 2; jangan mengubah tanda tangan tanpa memperbarui overview ini.
- Jangan menambah tes unit; jangan melakukan commit di luar alur skill implement-feature.

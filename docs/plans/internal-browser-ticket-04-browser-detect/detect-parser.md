# Plan: Parser URL lokal dengan throttle

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-04-browser-detect.md` (`internal-browser-ticket-04-browser-detect`)
- Fitur: `detect-parser` (Parser URL lokal dengan throttle)
- ownedPaths:
  - `frontend/src/modules/terminal/devserver-detect.ts`
- Depends on foundation: tidak (`hasFoundation=false`, lihat overview bagian 4)

## Tujuan

Menyediakan modul murni `devserver-detect.ts` yang membersihkan kode ANSI dari output terminal, mengekstrak URL dev server lokal, dan membungkusnya dalam detector berstatus dengan throttle sehingga `push` murah dan memori konstan di bawah banjir output. Konteks epic dan perilaku bersama ada di `overview.md` (bagian 2); jangan diulang di sini.

## Path yang dimiliki

HANYA berkas ini yang boleh dibuat/disentuh:

- `frontend/src/modules/terminal/devserver-detect.ts`

Jangan menyentuh `OpenInBrowser.svelte` (fitur lain), `TerminalTab.svelte` (wiring), `terminal-client.ts`, `links.ts`, `links-detect.ts`, `frontend/src/modules/browser/**`, `overview.md`, atau berkas lain. Jangan menambah unit test.

## Kontrak

Disediakan (signature terkunci di overview bagian 2, jangan diubah):

```ts
export type DetectedUrl = string;
export function stripAnsi(s: string): string;
export function extractLocalUrls(text: string): DetectedUrl[];
export interface DevServerDetector {
  push(chunk: string): void;
  dismiss(url: DetectedUrl): void;
  reset(): void;
  dispose(): void;
}
export function createDevServerDetector(opts: {
  onDetect: (url: DetectedUrl) => void;
  flushMs?: number;    // default 300
  maxBuffer?: number;  // default 4096
}): DevServerDetector;
```

Dipakai: tidak ada. Berkas ini tidak boleh mengimpor apa pun dari Svelte, xterm, `../browser`, atau `terminal-client` (tanpa pernyataan `import` sama sekali). Konsumen satu-satunya adalah `OpenInBrowser.svelte` (fitur paralel), yang mengimpor `createDevServerDetector` dan `DetectedUrl` dari `./devserver-detect`. Tidak ada pesan IPC/RPC.

## Langkah

1. Buat `frontend/src/modules/terminal/devserver-detect.ts` (ESM TypeScript, strict, tanpa impor). Beri komentar kepala singkat bahwa berkas ini murni dan throttled.

2. Konstanta modul:
   - `DEFAULT_FLUSH_MS = 300`, `DEFAULT_MAX_BUFFER = 4096`, `TAIL_KEEP = 256`.
   - Regex ANSI (non-global-state aman; pakai `g` hanya pada `replace`):
     - OSC: `/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g`
     - CSI: `/\x1b\[[0-?]*[ -/]*[@-~]/g`
     - Escape dua karakter: `/\x1b[@-Z\\-_a-z=>0-9]/g` (cukup `/\x1b[^\[\]]/g` bila lebih sederhana; pastikan tidak memakan `[`/`]` yang diproses regex lain).
   - Urutan strip: OSC dulu, lalu CSI, lalu escape dua karakter.
   - Regex URL (dibuat baru atau `lastIndex` direset tiap panggilan agar tidak membawa state):
     `/\bhttps?:\/\/(?:localhost|127\.0\.0\.1|\[::1\]|0\.0\.0\.0):\d{1,5}(?:[^\s"'<>`]*)/gi`
     Host harus diikuti `:` + port (port wajib). Path diambil sampai spasi/kutip/`<>`/backtick.

3. `export function stripAnsi(s: string): string`: terapkan tiga regex di atas berurutan; kembalikan hasil. Cek mental: `http://localhost:\x1b[1m5173\x1b[22m/` menjadi `http://localhost:5173/`; `\x1b]0;title\x07` hilang.

4. `export function extractLocalUrls(text: string): DetectedUrl[]`:
   - Iterasi `matchAll` regex URL pada `text` (fungsi ini tidak menyetrip ANSI sendiri; caller memanggil `stripAnsi` dahulu. Dokumentasikan di komentar).
   - Untuk tiap match: buang tanda baca akhir dengan loop: selama karakter terakhir ada di `.,;:!?'"` atau `)`/`]`/`}` yang tidak berpasangan (hitung pembuka vs penutup pada string match, mis. `)` dibuang bila jumlah `)` > jumlah `(`), potong satu karakter. Jangan membuang `]` penutup bagian host `[::1]` (loop berhenti sebelum masuk ke host karena port selalu ada setelahnya).
   - Normalisasi: ganti host `0.0.0.0` dengan `localhost` (case-insensitive); lowercase skema dan host; pertahankan port dan path apa adanya. Hasil `http://localhost:5173/` tetap berakhiran `/` bila ada di sumber.
   - Validasi port 1..65535 (`Number(port)`); lewati yang di luar rentang.
   - Dedupe dalam satu panggilan memakai `Set` sambil menjaga urutan kemunculan; kembalikan array.
   - Tidak terdeteksi: `http://localhost` tanpa port, `https://example.com`, `ftp://localhost:21`, `ws://localhost:3000`. Pastikan `\b` sebelum `https?` tidak cocok di tengah kata skema lain (mis. `xhttp://`: terima kecil kemungkinan; yang penting `ws://`/`ftp://` tidak cocok).

5. `export interface DevServerDetector` sesuai kontrak (empat metode).

6. `export function createDevServerDetector(opts)`:
   - State closure: `buf = ''`, `timer: ReturnType<typeof setTimeout> | null = null`, `disposed = false`, `offered = new Set<string>()`, `flushMs = opts.flushMs ?? DEFAULT_FLUSH_MS`, `maxBuffer = opts.maxBuffer ?? DEFAULT_MAX_BUFFER`.
   - `push(chunk)`: bila `disposed` atau `chunk` kosong, return. `buf += chunk`; bila `buf.length > maxBuffer` maka `buf = buf.slice(buf.length - maxBuffer)` (ekor). Bila `timer === null`, `timer = setTimeout(flush, flushMs)`. DILARANG: regex, `stripAnsi`, `extractLocalUrls`, atau loop apa pun di jalur ini.
   - `flush()` (fungsi dalam): `timer = null`; bila `disposed` return. Ambil `text = stripAnsi(buf)`; `urls = extractLocalUrls(text)`; kosongkan buffer menyisakan ekor: `buf = buf.length > TAIL_KEEP ? buf.slice(buf.length - TAIL_KEEP) : buf`. Lalu untuk tiap `url` dalam `urls` yang tidak ada di `offered`: `offered.add(url)` lalu `opts.onDetect(url)`. Pastikan `offered.add` dilakukan sebelum `onDetect` dan `disposed` dicek ulang di tiap iterasi (callback bisa memanggil `dispose`/`reset`). Catatan: ekor yang disisakan bisa memuat URL yang sama pada flush berikutnya; itu aman karena `offered` mencegah duplikat. Ekor sisa disimpan mentah (belum di-strip), sehingga escape ANSI terpotong tetap bisa dirangkai dengan chunk berikutnya.
   - Potensi masalah ekor mentah: potongan 256 karakter mentah dapat mengandung ESC terpotong di awal; stripAnsi aman karena regex tidak cocok pada fragmen tak lengkap dan sisanya hanya teks. Terima.
   - `dismiss(url)`: `offered.add(url)`. Normalisasi input secara ringan dengan `extractLocalUrls(url)[0] ?? url` agar kunci sama dengan hasil deteksi.
   - `reset()`: `buf = ''`, `offered.clear()`, batalkan timer bila ada (`clearTimeout`, `timer = null`). Detector tetap hidup.
   - `dispose()`: `disposed = true`, `clearTimeout` bila ada, `timer = null`, `buf = ''`, `offered.clear()`.
   - Kembalikan `{ push, dismiss, reset, dispose }`.

7. Verifikasi mandiri tanpa menambah berkas tes: baca ulang kode terhadap tiap acceptance criteria (tabel di Selesai bila). Boleh menjalankan one-off di luar repo (mis. skrip sementara di direktori scratchpad, bukan di repo) untuk mengecek contoh `Local:   http://localhost:5173/`, `http://127.0.0.1:3000`, `http://[::1]:8080/app`, `ready on http://0.0.0.0:3000`, URL berwarna ANSI, serta kasus negatif; jangan meninggalkan berkas tambahan di repo.

8. Jalankan guard: di `frontend/` jalankan `npm run build`, dan `npm run check` bila sebelumnya bersih; pastikan tidak ada galat yang berasal dari `devserver-detect.ts`. Galat dari `OpenInBrowser.svelte` (belum ada/stub fitur paralel) bukan tanggung jawab fitur ini.

## Perubahan

- Dibuat: `frontend/src/modules/terminal/devserver-detect.ts`
- Diubah: tidak ada.

## Wiring

Yang diekspos untuk disambungkan nanti (jangan menyambungkan sendiri):

- `createDevServerDetector({ onDetect, flushMs?, maxBuffer? })` mengembalikan `DevServerDetector` (`push`, `dismiss`, `reset`, `dispose`), dan tipe `DetectedUrl`, dari `frontend/src/modules/terminal/devserver-detect.ts`.
- `stripAnsi` dan `extractLocalUrls` sebagai fungsi murni.
- Fitur `detect-shortcut-ui` mengimpor `./devserver-detect`; pemasangan `OpenInBrowser` di `TerminalTab.svelte` dikerjakan agen wiring (overview bagian 5). Fitur ini tidak menyentuh keduanya.

## Selesai bila

- [ ] Berkas `frontend/src/modules/terminal/devserver-detect.ts` ada, tanpa `import` apa pun, hanya ekspor sesuai Kontrak.
- [ ] `stripAnsi` bersih untuk warna, bold, OSC title (BEL dan `ESC \`), dan escape dua karakter.
- [ ] `extractLocalUrls` mengenali `Local:   http://localhost:5173/`, `http://127.0.0.1:3000`, `http://[::1]:8080/app`, `ready on http://0.0.0.0:3000` menjadi `http://localhost:3000`, dan URL berwarna ANSI (setelah `stripAnsi`); menolak URL tanpa port, host non-lokal, dan skema non-http; tanda baca akhir tidak ikut; unik berurutan.
- [ ] `push` hanya concat + potong ekor + jadwalkan satu timer (tanpa regex/strip sinkron); paling banyak satu timer aktif; buffer tidak melebihi `maxBuffer` setelah push.
- [ ] `onDetect` sekali per URL; `dismiss`, `reset`, `dispose` sesuai kontrak; URL terpotong di batas dua chunk tetap terdeteksi.
- [ ] Hanya `devserver-detect.ts` yang berubah (`git status` tidak menunjukkan berkas lain dari fitur ini).
- [ ] Guard: `npm run build` di `frontend/` sukses untuk path fitur ini (tanpa unit test).

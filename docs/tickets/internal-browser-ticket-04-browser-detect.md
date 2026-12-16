---
id: internal-browser-ticket-04-browser-detect
title: Deteksi URL dev server dari terminal
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 3
depends_on: [internal-browser-ticket-02-browser-tab]
---
# Deteksi URL dev server dari terminal

## Tujuan

Developer yang menjalankan dev server (Vite, Next, Go, dan lainnya) di terminal Shikigami hampir selalu langsung membuka URL-nya. Epic ini mendeteksi URL lokal dari output terminal sesi aktif dan menawarkan pintasan "Open in Browser" yang membuka tab browser internal, sehingga pengguna tidak perlu menyalin URL secara manual. Deteksi memakai aliran output yang sudah ada dan wajib dibatasi throttle agar tidak mengulang masalah banjir output (commit `056f37d`, fix terminal-output-flood).

## Hasil yang bisa dijalankan

Di atas tiket 01 (proxy) dan tiket 02 (tab browser):

1. Pengguna menjalankan `npm run dev` (atau perintah lain) di tab terminal. Saat output memuat `Local:   http://localhost:5173/`, muncul chip kecil "Open in Browser: http://localhost:5173" di sudut tab terminal tersebut.
2. Klik chip membuka (atau mengaktifkan, bila sudah ada) tab browser untuk URL itu lewat `openBrowserTab(url)`, lalu chip hilang.
3. Chip bisa ditutup dengan tombol tutup tanpa membuka tab. URL yang sudah ditawarkan (dibuka atau ditutup) tidak ditawarkan lagi pada sesi yang sama.
4. Terminal yang tidak aktif/tidak terlihat tidak menampilkan chip dan tidak memproses output. Perilaku terminal lain (zoom, fokus, drag&drop, tempel, prompt bar) tidak berubah.
5. `go build ./...` dan build frontend lulus; aplikasi berjalan.

## Batasan

In scope:
- Parser murni URL lokal dengan pembersihan kode ANSI, throttle/batching, batas panjang buffer, dan dedupe per sesi.
- Komponen `OpenInBrowser.svelte` yang berlangganan output sesi, memakai parser, dan memanggil `openBrowserTab(url)`.
- Satu titik pemasangan minimal di `TerminalTab.svelte` (perluasan file milik tiket terminal).
- Folder `frontend/src/modules/browser/detect/` disediakan sebagai milik epic ini untuk modul pendukung bila diperlukan (mis. konstanta atau tipe bersama), boleh kosong bila tidak dipakai.

Out of scope:
- Mengubah `terminal-client.ts`, `links.ts`, `links-detect.ts`, atau alur render xterm. Epic ini hanya memakai `subscribeOutput` yang sudah diekspor.
- Perubahan Go/daemon apa pun, allowlist, proxy, atau navigasi tab browser.
- Mendeteksi host non-lokal (hanya `localhost`, `127.0.0.1`, `[::1]`; `0.0.0.0` dinormalisasi ke `localhost`).
- Tes unit (guard hanya build).
- Pintasan di sidebar atau palette (pertanyaan terbuka di spec, tidak dikerjakan).

## Kontrak

Dipakai (dari epic lain, jangan didefinisikan ulang):
- `openBrowserTab(url: string): void` dari `frontend/src/modules/browser/` (tiket 02; satu-satunya jalan membuka tab browser, dedupe per url). Impor dari titik ekspor modul browser (`../browser` atau path yang diekspor tiket 02; periksa `frontend/src/modules/browser/index.ts` saat implementasi).
- `subscribeOutput(id: string, fn: (ev: OutputEvent) => void): () => void` dari `frontend/src/modules/terminal/terminal-client.ts`. `OutputEvent` memuat `data: string` (base64) dan `offset: number`. Gunakan `base64ToBytes` dari berkas yang sama lalu dekode UTF-8 (`TextDecoder` dengan `stream: true` per komponen agar karakter multibyte tidak terpotong antar chunk).
- Props `sessionId: string` dan `visible: boolean` yang sudah ada di `TerminalTab.svelte`.

Disediakan:
- `frontend/src/modules/terminal/devserver-detect.ts`:
  ```ts
  export type DetectedUrl = string; // URL ternormalisasi, mis. "http://localhost:5173"
  export function stripAnsi(s: string): string;
  export function extractLocalUrls(text: string): DetectedUrl[]; // murni, urut kemunculan, tanpa duplikat dalam satu panggilan
  export interface DevServerDetector {
    push(chunk: string): void;   // dipanggil tiap chunk output; murah, tidak memproses langsung
    dismiss(url: DetectedUrl): void; // tandai sudah ditawarkan/ditutup
    reset(): void;               // kosongkan buffer dan daftar ditawarkan
    dispose(): void;             // batalkan timer
  }
  export function createDevServerDetector(opts: {
    onDetect: (url: DetectedUrl) => void;
    flushMs?: number;    // default 300
    maxBuffer?: number;  // default 4096 karakter (ekor terakhir)
  }): DevServerDetector;
  ```
- `frontend/src/modules/terminal/OpenInBrowser.svelte`: props `{ sessionId: string; active: boolean }`. Tidak ada event keluar; efek sampingnya memanggil `openBrowserTab(url)`.
- Pola URL yang dikenali: `http(s)://localhost:PORT[/path]`, `http(s)://127.0.0.1:PORT[/path]`, `http(s)://[::1]:PORT[/path]`, `http(s)://0.0.0.0:PORT` (dinormalisasi ke `localhost`), termasuk yang didahului `Local:`/`Network:` dan sejenisnya. Port wajib ada. Hanya skema http/https. Normalisasi: buang tanda baca akhir (`.`, `,`, `)`, `]` yang tidak berpasangan, kutip), pertahankan path; hasil kunci dedupe adalah URL ternormalisasi.

## Fitur

### detect-parser: Parser URL lokal dengan throttle

Deskripsi:
Buat `frontend/src/modules/terminal/devserver-detect.ts` berisi fungsi murni dan detector berstatus.

- `stripAnsi`: buang urutan CSI (`ESC [ ... final`), OSC (`ESC ] ... BEL` atau `ESC \`), dan escape dua karakter. Penting karena Vite mewarnai URL dan menyisipkan bold di sekitar port (`http://localhost:\x1b[1m5173\x1b[22m/`); setelah strip URL harus utuh.
- `extractLocalUrls(text)`: regex untuk host lokal + port wajib, ambil path sampai spasi/kutip/`<>`; normalisasi seperti dijelaskan di Kontrak. Kembalikan unik berurutan.
- `createDevServerDetector`: `push` hanya menambahkan chunk ke buffer string yang dipotong ke `maxBuffer` karakter terakhir (ekor, supaya URL yang terpotong di batas chunk tetap bisa terbaca pada flush berikutnya) dan menjadwalkan SATU timer flush (`flushMs`) bila belum ada. Saat flush: strip ANSI, ekstrak URL, panggil `onDetect` untuk URL yang belum pernah ditawarkan (set `offered` per detector/sesi), lalu kosongkan buffer tetapi sisakan ekor pendek (mis. 256 karakter) untuk URL yang terpotong. Tidak ada pemrosesan per-chunk di jalur `push` selain concat dan pemotongan; tidak ada loop yang tumbuh tanpa batas; memori tetap konstan di bawah banjir output.
- `onDetect` boleh dipanggil berkali-kali (satu per URL baru). `dismiss(url)` menambahkan ke `offered`; `reset()` mengosongkan keduanya; `dispose()` membatalkan timer dan membuat `push` berikutnya no-op.
- Tidak boleh mengimpor Svelte, xterm, atau modul browser (file murni, mudah diuji manual).

Acceptance criteria:
- [ ] `stripAnsi` menghasilkan teks bersih untuk warna, bold, dan OSC title.
- [ ] `extractLocalUrls` mengenali `Local:   http://localhost:5173/`, `http://127.0.0.1:3000`, `http://[::1]:8080/app`, `ready on http://0.0.0.0:3000` (menjadi `http://localhost:3000`), dan URL yang berwarna ANSI.
- [ ] URL tanpa port, host non-lokal (`https://example.com`), dan skema non-http tidak terdeteksi; tanda baca akhir tidak ikut URL.
- [ ] `push` tidak melakukan regex/strip secara sinkron; hanya satu timer flush aktif pada satu waktu; buffer tidak pernah melebihi `maxBuffer` (+ sisa ekor) sekalipun input jutaan karakter.
- [ ] URL yang sama tidak memanggil `onDetect` dua kali (termasuk setelah muncul ulang di output); `dismiss` dan `reset` bekerja seperti kontrak; `dispose` menghentikan semuanya.
- [ ] URL yang terpotong di batas dua chunk tetap terdeteksi.
- [ ] File lolos typecheck/build frontend.

ownedPaths:
- `frontend/src/modules/terminal/devserver-detect.ts`

Paralel: bisa dikerjakan paralel dengan `detect-shortcut-ui` bila kontrak tipe di atas dipatuhi; UI hanya mengimpor `createDevServerDetector` dan `DetectedUrl`.

### detect-shortcut-ui: Pintasan Open in Browser di tab terminal

Deskripsi:
Buat `frontend/src/modules/terminal/OpenInBrowser.svelte` (Svelte 5 runes, gaya sama dengan `PromptBar.svelte`/`TerminalTab.svelte`) dengan props `{ sessionId, active }`.

- Saat `active` true: dalam `$effect`, buat `createDevServerDetector` dan `subscribeOutput(sessionId, ev => detector.push(decoder.decode(base64ToBytes(ev.data), { stream: true })))`. Cleanup `$effect`: unsubscribe dan `detector.dispose()`. Saat `active` false atau komponen dilepas, langganan dilepas sehingga tidak ada pemrosesan.
- Detector dan daftar `offered` dipertahankan selama komponen hidup (per sesi), tidak direset saat `active` berganti, agar URL yang sudah ditawarkan/ditutup tidak muncul lagi saat tab kembali aktif. Gunakan satu instance detector untuk umur komponen dan hanya mengatur langganan lewat `active`.
- State `offeredUrl: string | null` (URL terbaru yang terdeteksi dan belum ditutup). `onDetect` mengisinya; chip menampilkan URL terbaru saja (bukan tumpukan).
- UI: chip kecil di pojok kanan atas area terminal (position absolute, z-index di atas xterm tapi di bawah menu konteks; tidak menutupi tombol `bar-toggle`, geser ke kiri bila perlu), berisi teks "Open in Browser" + URL dipotong dengan ellipsis, dan tombol tutup (x) dengan `aria-label`. Gunakan variabel CSS tema yang sudah dipakai di komponen terminal lain; hindari warna hard-coded baru.
- Klik chip: `openBrowserTab(url)`, `detector.dismiss(url)`, `offeredUrl = null`. Klik tutup: `detector.dismiss(url)`, `offeredUrl = null`.
- Chip hanya dirender bila `active && offeredUrl`. Komponen tidak boleh menangkap fokus keyboard dari xterm (tombol tanpa autofocus; `onpointerdown` stopPropagation agar tidak memicu handler pane/terminal).
- Pemasangan di `TerminalTab.svelte` (file milik tiket terminal, perluasan minimal): tambah satu baris impor `import OpenInBrowser from './OpenInBrowser.svelte';` dan satu pemakaian `<OpenInBrowser {sessionId} active={visible} />` di dalam `.term-wrap` (sebelum penutup `</div>`, dekat `PromptBar`). Jangan ubah logika lain, gaya lain, atau struktur grid di file itu. Bila `.term-wrap` bukan konteks posisi relatif, chip memakai pembungkus sendiri (`position:absolute`) di dalam komponennya sehingga tidak perlu mengubah CSS `TerminalTab`.

Acceptance criteria:
- [ ] Menjalankan server yang mencetak `Local: http://localhost:PORT/` di terminal aktif memunculkan chip dalam kisaran satu detik.
- [ ] Klik chip membuka tab browser (via `openBrowserTab`, dedupe bila sudah ada) dan chip hilang; tombol tutup hanya menyembunyikan chip.
- [ ] URL yang sama tidak muncul lagi di sesi yang sama setelah dibuka atau ditutup; URL baru (port lain) muncul.
- [ ] Terminal non-aktif/tersembunyi tidak berlangganan output dan tidak menampilkan chip; kembali aktif tidak memunculkan ulang URL yang sudah ditawarkan.
- [ ] Tidak ada regresi perilaku terminal lain (zoom, fokus, drag&drop, tempel, prompt bar, menu klik kanan, scrollback replay); chip tidak mencuri fokus xterm.
- [ ] Perubahan di `TerminalTab.svelte` terbatas pada satu impor dan satu pemakaian (periksa `git diff`).
- [ ] Build frontend lulus.

ownedPaths:
- `frontend/src/modules/terminal/OpenInBrowser.svelte`
- `frontend/src/modules/terminal/TerminalTab.svelte` (hanya satu impor + satu pemakaian)

Paralel: bisa dikerjakan paralel dengan `detect-parser` selama tipe `createDevServerDetector`/`DetectedUrl` pada Kontrak dipatuhi (boleh memakai stub sementara, lalu diganti implementasi nyata saat file parser selesai). Integrasi akhir diverifikasi di bagian Wiring.

## Path yang dimiliki

Hanya path berikut yang boleh disentuh oleh tiket ini:
- `frontend/src/modules/terminal/devserver-detect.ts`
- `frontend/src/modules/terminal/OpenInBrowser.svelte`
- `frontend/src/modules/browser/detect/` (opsional, hanya bila perlu modul pendukung)
- `frontend/src/modules/terminal/TerminalTab.svelte` (perluasan minimal: satu impor + satu pemakaian, lihat Wiring)

Tidak boleh menyentuh: `frontend/src/modules/terminal/terminal-client.ts`, file lain di `frontend/src/modules/browser/` di luar `detect/`, `internal/`, `cmd/`, `layout/model.ts`, tiket lama di `docs/tickets/`.

## Wiring

Langkah penutup tiket ini; tidak bergantung pada tiket 03/05/06.

1. Di `frontend/src/modules/terminal/TerminalTab.svelte` tambahkan tepat satu impor `OpenInBrowser` dan tepat satu pemakaian `<OpenInBrowser {sessionId} active={visible} />` di dalam `.term-wrap`. Ini adalah perluasan eksplisit atas file milik tiket terminal; tidak ada perubahan lain di file tersebut.
2. Pastikan `openBrowserTab` diimpor dari titik ekspor modul browser tiket 02 (tiket ini tidak mendaftarkan pane kind, tidak menyentuh `layout/model.ts`, dan tidak menambah RPC).
3. Verifikasi manual: jalankan aplikasi, buka terminal, jalankan `node -e "console.log('  \u001b[32m➜\u001b[39m  Local:   \u001b[36mhttp://localhost:\u001b[1m5173\u001b[22m/\u001b[39m')"` (atau dev server nyata); chip muncul, klik membuka tab browser; ulangi perintah yang sama dan pastikan chip tidak muncul lagi; jalankan `yes` atau `cat` file besar dan pastikan CPU/memori terminal tidak melonjak akibat detektor.

## Guard

Cukup build berhasil, tanpa unit test:
- `go build ./...` (tidak ada perubahan Go; harus tetap lulus)
- Build frontend (`npm run build` di `frontend/`, atau perintah build/typecheck yang dipakai repo) lulus tanpa galat tipe.

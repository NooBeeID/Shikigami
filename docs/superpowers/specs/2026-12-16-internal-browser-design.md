# Internal browser — design

Status: draft, menunggu persetujuan. Tanggal: 2026-12-16.

## Intent

Developer yang bekerja dengan agent di Shikigami hampir selalu menjalankan dev server (Vite, Next, Go, dan lainnya) lalu berpindah ke browser luar untuk melihat hasilnya. Yang diminta: **browser internal sebagai tab di pane**, seperti Orca, supaya hasil kerja agent dilihat tanpa meninggalkan Shikigami, ditambah simulasi layar mobile/responsif.

Keputusan pengguna (dari diskusi):
- Pendekatan **reverse proxy di Go + `<iframe>`** (opsi 2). Edge headless via CDP (opsi 4) tidak dikerjakan sekarang.
- Simulasi mobile/responsif termasuk cakupan.

Alasan: Shikigami berjalan di Wails v2 (WebView2), yang tidak punya API untuk webview kedua. Iframe tidak menambah proses atau ukuran installer, dan RAM tambahan hanya sebesar halaman yang dimuat.

## Goals

- Jenis tab baru `browser` yang bisa dibuka di pane mana pun, dengan semua perilaku tab yang sudah ada (dedupe, drag, simpan layout, tutup).
- Address bar, back, forward, reload, dan stop. Riwayat navigasi dikelola Shikigami.
- Halaman dimuat lewat proxy loopback milik Shikigami sehingga header yang melarang iframe (`X-Frame-Options`, CSP `frame-ancestors`) tidak menghalangi, dan script bantu bisa disuntik.
- `localhost` / `127.0.0.1` / `[::1]` diizinkan secara default. Host lain hanya bila ditambahkan pengguna ke allowlist.
- Deteksi otomatis port dev server dari output terminal sesi aktif, ditawarkan sebagai pintasan membuka tab browser.
- Toolbar responsif: preset device, ukuran custom (width x height), rotate, zoom-to-fit, dan gagang seret untuk mengubah ukuran.
- Fase 2: spoof User-Agent, emulasi touch, override `devicePixelRatio` di JS, dan penangkapan console log halaman yang ditampilkan di panel kecil.

## Non-goals (versi pertama)

- Browsing web umum yang pasti kompatibel (login OAuth, service worker, dan sejenisnya). Itu wilayah opsi 4.
- DevTools penuh dan kontrol browser oleh agent (klik, baca DOM). Dicatat sebagai jalur lanjutan via CDP.
- Emulasi media query hardware (`pointer`, `hover`, `resolution`), `<meta name="viewport">`, safe area, dan keyboard virtual.
- Mode web (`shikigamid --web`). Proxy hanya aktif di aplikasi desktop pada fase ini.
- Penyimpanan cookie atau sesi login lintas restart.

## Anti-goals

- Proxy tidak boleh menjadi open proxy: tidak boleh meneruskan ke host di luar allowlist, dan tidak boleh bisa dipakai dari proses atau situs lain di mesin yang sama tanpa token.
- Halaman yang diproksi tidak boleh punya akses ke bridge Wails (`window.go`, `window.runtime`) atau ke IPC Shikigami. Origin-nya harus berbeda dari origin aplikasi.
- Tab browser tidak boleh membuat Shikigami lambat atau memakan memori saat tidak terlihat: iframe di tab non-aktif ditangguhkan atau dilepas.
- Tidak boleh mengganggu perilaku zoom, fokus keyboard, atau drag&drop yang sudah ada di pane lain.

## Approaches

- **A. Proxy Go di port loopback terpisah + iframe (dipilih).** Origin iframe (`127.0.0.1:<port>`) berbeda dari origin aplikasi, sehingga halaman yang diproksi terisolasi dari bridge Wails. Cookie dan storage halaman terpisah dari aplikasi.
- B. Proxy di path yang sama dengan asset server Wails. Ditolak: iframe jadi same-origin dengan UI aplikasi, sehingga halaman target bisa membaca `window.parent` dan memanggil bridge.
- C. Iframe langsung ke `http://localhost:PORT` tanpa proxy. Berhasil untuk dev server biasa, tetapi tidak bisa menyuntik script dan tidak bisa membuang header pemblokir. Dipakai hanya sebagai fallback bila proxy gagal start.

## Desain

### Proxy (`internal/browserproxy`)

- `Server` mendengarkan di `127.0.0.1:0` (port acak), dimulai malas saat tab browser pertama dibuka dan dihentikan saat tab browser terakhir ditutup.
- Setiap tab mendapat `sessionId` acak. URL yang dimuat iframe berbentuk `http://127.0.0.1:<port>/p/<sessionId>/<host>/<path>`; `sessionId` bertindak sebagai token. Permintaan tanpa `sessionId` valid ditolak 403. Cookie halaman di-scope ke path `/p/<sessionId>/` agar tab tidak saling berbagi.
- `Host` header dan `Origin` permintaan masuk divalidasi (hanya `127.0.0.1:<port>`), untuk mencegah DNS rebinding.
- Permintaan keluar hanya ke host dalam allowlist: default `localhost`, `127.0.0.1`, `[::1]`; sisanya dari konfigurasi pengguna. Penolakan menampilkan halaman galat yang menjelaskan host belum diizinkan.
- Respons: buang `X-Frame-Options`, ganti/hapus CSP `frame-ancestors`, tulis ulang `Location` redirect dan `Set-Cookie` (Path/Domain) ke ruang proxy. HTML disisipi satu tag `<script>` bantu di awal `<head>` dan `<base>`; URL absolut-root (`/assets/x.js`) ditulis ulang oleh script bantu serta rewrite sederhana pada atribut `src`/`href`/`action`.
- WebSocket (HMR Vite dan sejenisnya) diteruskan (upgrade) ke target.
- Ukuran respons yang disunting dibatasi (mis. 10 MB untuk HTML); konten non-HTML dialirkan tanpa buffer penuh.
- RPC ke frontend: `browser.open({url}) -> {sessionId, proxyUrl}`, `browser.close({sessionId})`, `browser.allowlist.get/set`. Dipasang lewat registry method yang ada.

### Tab (`frontend/src/modules/browser`)

- `PaneKind` baru `browser`; field tab: `url`, `sessionId`. Dedupe: tab dengan `url` sama diaktifkan, bukan digandakan.
- Komponen `BrowserTab.svelte`: address bar, tombol back/forward/reload/stop, tombol membuka di browser sistem, indikator galat. Riwayat disimpan di store tab; navigasi dalam iframe dilaporkan script bantu lewat `postMessage` (diverifikasi `event.origin` dan `sessionId`).
- Layout tersimpan menyimpan `url` saja; `sessionId` dibuat ulang saat dimuat.
- Iframe di tab non-aktif dilepas (`src` dikosongkan) dan dimuat ulang saat aktif, kecuali pengguna mengunci tab.
- Pintasan "Open in Browser" muncul di terminal saat output mengandung URL lokal (`http://localhost:\d+`, `Local: http://...`). Deteksi memakai aliran output yang sudah ada, dibatasi throttle supaya tidak mengulang masalah banjir output.

### Responsif (`frontend/src/modules/browser/responsive`)

- Toolbar tambahan: dropdown preset (iPhone SE, iPhone 15, Pixel, iPad, Laptop, Responsive), input width/height, tombol rotate, dan zoom (Fit/50/75/100).
- Iframe diberi ukuran persis `width x height` dan diskalakan dengan `transform: scale()` di dalam kontainer; viewport iframe nyata sehingga media query berbasis lebar bekerja benar.
- Preset dan ukuran terakhir disimpan di konfigurasi tab.

### Emulasi (fase 2)

- Script bantu menimpa `navigator.userAgent`, `navigator.maxTouchPoints`, `window.devicePixelRatio`, dan menerjemahkan mouse event menjadi touch event. Proxy menimpa header `User-Agent` pada permintaan keluar sesuai profil.
- Console (log/warn/error) dan galat tak tertangani dikirim lewat `postMessage` ke panel log di tab.
- Keterbatasan dicatat di UI (tooltip): media query hardware, `meta viewport`, dan safe area tidak diemulasi.

## Keamanan

- Proxy hanya di loopback, token per tab, validasi `Host`/`Origin`, allowlist host, dan origin terpisah dari aplikasi.
- Script bantu hanya berkomunikasi lewat `postMessage` dengan pesan terstruktur; frontend mengabaikan pesan dari origin atau `sessionId` yang tidak cocok.
- Menambah host ke allowlist menampilkan peringatan bahwa respons dari host itu dilepas dari header keamanannya.

## Epic dan urutan (usulan)

1. **browser-proxy** — paket Go, RPC, allowlist, tes (tanpa UI).
2. **browser-tab** — jenis tab `browser`, address bar dan navigasi, persistensi layout, penutupan/penangguhan (bergantung 1).
3. **browser-detect** — deteksi URL lokal dari terminal dan pintasan buka (bergantung 2).
4. **browser-responsive** — toolbar preset, ukuran, rotate, zoom (bergantung 2).
5. **browser-emulation** — UA, touch, DPR, panel console (bergantung 1 dan 4).

Epic 3 dan 4 bisa dikerjakan paralel setelah epic 2.

## Pengujian

- Go: tes tabel untuk allowlist, validasi Host/Origin, penulisan ulang header/redirect/cookie, penyisipan script pada HTML berbagai bentuk, dan upgrade WebSocket.
- Frontend (vitest): model tab `browser` (dedupe, hydrate layout lama dan baru), riwayat navigasi, parsing URL dari output terminal, perhitungan zoom-to-fit.
- Manual: Vite dengan HMR, halaman yang mengirim `X-Frame-Options: DENY`, redirect, dan ukuran preset pada 100% DPI dan zoom aplikasi berbeda.

## Pertanyaan terbuka

- Apakah mode web (`shikigamid --web`) perlu proxy lewat daemon pada fase berikutnya?
- Perlu pintasan di sidebar atau palette untuk "Open URL in Browser"?
- Untuk host non-localhost: cukup allowlist global, atau per-workspace?

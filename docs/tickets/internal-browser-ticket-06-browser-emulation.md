---
id: internal-browser-ticket-06-browser-emulation
title: Browser emulation: UA, touch, DPR, console (fase 2)
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 5
depends_on: [internal-browser-ticket-05-browser-responsive]
---
# Browser emulation: UA, touch, DPR, console (fase 2)

## Tujuan

Epic ini menambahkan emulasi perangkat pada halaman yang diproksi di tab browser: spoof User-Agent (header keluar dan `navigator.userAgent`), emulasi touch, override `devicePixelRatio`, dan panel console yang menampilkan log serta galat halaman. Tujuannya agar developer yang sudah bisa mengubah ukuran viewport (tiket 05) juga mendapat perilaku perangkat yang lebih nyata saat memeriksa hasil kerja agent, tanpa meninggalkan Shikigami. Profil emulasi mengikuti preset responsif (UA, touch, DPR) dan berlaku per sesi browser.

## Hasil yang bisa dijalankan

Di atas tiket sebelumnya (tab browser, proxy, toolbar responsif), setelah tiket ini selesai pengguna dapat:

- Memilih preset device di toolbar responsif (mis. iPhone 15); profil UA/touch/DPR preset itu otomatis diterapkan ke sesi dan halaman dimuat ulang. Halaman melihat `navigator.userAgent` mobile, `navigator.maxTouchPoints > 0`, dan `window.devicePixelRatio` sesuai preset; server dev melihat header `User-Agent` yang sama.
- Mengeklik/menyeret dengan mouse di halaman dan halaman menerima touch event (`touchstart`, `touchmove`, `touchend`) selain mouse event.
- Membuka panel console kecil di tab browser, melihat `console.log/warn/error` dan galat tak tertangani dari halaman, memfilter berdasarkan level, dan menekan tombol bersihkan.
- Melihat tooltip keterbatasan emulasi (media query hardware, `meta viewport`, safe area tidak diemulasi).

`go build ./...` dan build frontend harus lulus, dan aplikasi harus berjalan.

## Batasan

In scope:
- RPC `browser.profile.set` dan penyimpanan profil per sesi di proxy.
- Penimpaan header `User-Agent` pada permintaan keluar proxy sesuai profil.
- Perluasan script bantu: override `navigator.userAgent`, `navigator.maxTouchPoints`, `window.devicePixelRatio`, terjemahan mouse ke touch event, penerusan console dan galat via `postMessage`.
- UI: pemilih/penerap profil, panel console, tooltip keterbatasan.

Out of scope:
- Emulasi media query hardware (`pointer`, `hover`, `resolution`), `<meta name="viewport">`, safe area, keyboard virtual.
- DevTools penuh, kontrol browser oleh agent, CDP.
- Menyimpan log console lintas restart; menyimpan cookie/sesi.
- Mengubah kode tiket 01-05 di luar titik ekstensi (lihat Wiring), termasuk definisi preset di `frontend/src/modules/browser/responsive/` (hanya dibaca).

## Kontrak

Disediakan epic ini:

- IPC daemon `browser.profile.set {sessionId: string, userAgent?: string, touch?: boolean, dpr?: number} -> {}`. Error bila `sessionId` tidak dikenal. Profil kosong (semua field dihilangkan) berarti menghapus emulasi pada sesi. `dpr` harus > 0 dan <= 5; `userAgent` maksimal 512 karakter tanpa karakter kontrol (CR/LF ditolak, mencegah header injection).
- Go (paket `internal/browserproxy`, file `emulation.go`):
  ```go
  type Profile struct {
      UserAgent string  // kosong = tidak menimpa
      Touch     bool
      DPR       float64 // 0 = tidak menimpa
  }
  func (s *Server) SetProfile(sessionId string, p Profile) error
  func (s *Server) profileFor(sessionId string) (Profile, bool)
  ```
  Profil disimpan di struktur sesi (dilindungi mutex yang sudah dipakai sesi) dan dibuang saat `browser.close`.
- Frontend (`frontend/src/modules/browser/emulation/index.ts`): ekspor `EmulationControls`, `ConsolePanel`, dan tipe:
  ```ts
  export type EmulationProfile = { userAgent?: string; touch?: boolean; dpr?: number };
  export type ConsoleEntry = { level: 'log'|'warn'|'error'; text: string; ts: number };
  export function applyProfile(sessionId: string, p: EmulationProfile): Promise<void>; // memanggil browser.profile.set
  ```
- Field `browserConfig.profile?: EmulationProfile` (sudah dicadangkan di kontrak tab; epic ini mengisinya). Disimpan di layout bersama `url` dan `viewport`.

Dipakai epic ini:

- `browser.open {url} -> {sessionId, proxyUrl}` dan `browser.close {sessionId}` (tiket 01).
- `browserConfig.viewport` dan preset dari modul responsive (tiket 05): tiap preset menyediakan `ua` dan `dpr` (dan penanda touch untuk perangkat mobile/tablet). Bila preset belum memiliki field itu, `EmulationControls` memakai tabel cadangan lokal berkunci nama preset di `emulation/` (tanpa mengubah modul responsive).
- Script bantu dan pesan `postMessage` terverifikasi (tiket 01): `{src:'shikigami-browser', sessionId, type:'console', level:'log'|'warn'|'error', args:string[]}` dan `{src:'shikigami-browser', sessionId, type:'error', message, stack}`; frontend wajib memverifikasi `event.origin` = origin proxy dan `sessionId` sesuai tab. (Bentuk console dalam kontrak: `type:'console'` dengan `level` dan `args:string[]`.)
- Slot `toolbar-extra` dan `viewport-wrapper` dari `BrowserTab.svelte`.

## Fitur

### emulation-proxy-helper: Profil emulasi di proxy dan script bantu

Deskripsi detail:

1. `emulation.go`: tambahkan tipe `Profile`, penyimpanan per sesi, `SetProfile`, dan handler RPC `browser.profile.set` (didaftarkan lewat fungsi daftar-metode paket, lihat Wiring). Validasi parameter sesuai Kontrak.
2. Pada jalur permintaan keluar proxy (director/`Rewrite` reverse proxy), bila sesi punya `UserAgent` non-kosong, set header `User-Agent` permintaan keluar ke nilai itu. Berlaku juga untuk upgrade WebSocket. Satu titik panggilan kecil `applyProfileHeaders(r *http.Request, sessionId string)` yang dipanggil dari handler proxy; ini satu-satunya sentuhan pada kode handler (lihat Wiring).
3. `helper_emulation.js`: potongan script yang digabung ke script bantu yang disuntik ke HTML (di-embed lewat `//go:embed` dan disisipkan setelah script bantu dasar, atau dikembalikan oleh `emulation.go` sebagai string untuk digabung). Profil dikirim ke halaman lewat objek konfigurasi yang diserialisasi JSON aman (escape `</script>`, `<!--`, U+2028/2029) di dalam tag script yang disuntik, sehingga tersedia sebelum script halaman berjalan. Perilaku:
   - Bila `userAgent`: `Object.defineProperty(Navigator.prototype, 'userAgent', {get})`, plus `appVersion` dan `platform` yang konsisten secara wajar.
   - Bila `touch`: `maxTouchPoints` = 5; definisikan `ontouchstart` pada `window`/`document` agar deteksi fitur (`'ontouchstart' in window`) benar; terjemahkan `mousedown/mousemove/mouseup` (tombol kiri) menjadi `TouchEvent` (`touchstart/touchmove/touchend`) dengan `touches`/`changedTouches`/`targetTouches` yang valid pada target yang sama, dan tekan `click` tetap berjalan normal. Hanya dispatch bila `TouchEvent`/`Touch` konstruktor tersedia; selain itu gagal diam-diam.
   - Bila `dpr`: `Object.defineProperty(window, 'devicePixelRatio', {get: () => dpr})`.
   - Pembungkus `console.log/warn/error`: panggil fungsi asli, lalu `parent.postMessage({src:'shikigami-browser', sessionId, type:'console', level, args}, '*')` dengan `args` dikonversi ke string (objek via `JSON.stringify` aman terhadap sirkular, `Error` via `stack`/`message`), dipotong (mis. 2000 karakter per argumen, maksimal 20 argumen), dan dibatasi laju (mis. maksimal 100 pesan/detik; kelebihan dibuang dengan satu entri `warn` ringkasan) agar tidak mengulang masalah banjir output.
   - `window.addEventListener('error')` dan `'unhandledrejection'` mengirim `{type:'error', message, stack}`.
   - Semua override dibungkus try/catch; kegagalan tidak boleh merusak halaman.
4. Pastikan script bantu tidak membuka jalan ke bridge Wails dan hanya berbicara lewat `postMessage` terstruktur.

Acceptance criteria:
- [ ] `browser.profile.set` dengan `sessionId` valid mengembalikan `{}`; `sessionId` tak dikenal mengembalikan error; `dpr` di luar (0, 5] dan UA dengan CR/LF ditolak.
- [ ] Dengan profil UA, permintaan keluar (HTML, aset, WebSocket) ke target membawa header `User-Agent` profil; tanpa profil, header klien asli tetap.
- [ ] Setelah memuat ulang, halaman membaca `navigator.userAgent`, `navigator.maxTouchPoints`, dan `window.devicePixelRatio` sesuai profil, sebelum script halaman berjalan.
- [ ] Klik-seret mouse di halaman menghasilkan urutan `touchstart/touchmove/touchend` saat `touch` aktif; tidak ada saat nonaktif.
- [ ] `console.log/warn/error` dan galat tak tertangani menghasilkan pesan `postMessage` terstruktur sesuai kontrak; log asli di konsol halaman tetap muncul.
- [ ] Laju pesan dibatasi; argumen sirkular tidak melempar.
- [ ] Profil dibuang saat `browser.close`; tidak ada kebocoran goroutine/memori.
- [ ] `go build ./...` lulus.

ownedPaths:
- `internal/browserproxy/emulation.go`
- `internal/browserproxy/helper_emulation.js`

Fitur ini bisa dikerjakan paralel dengan `emulation-console-ui`; keduanya hanya bertemu pada kontrak pesan di atas.

### emulation-console-ui: Pemilih profil dan panel console

Deskripsi detail:

1. `EmulationControls.svelte` (dirender di slot `toolbar-extra`): saat preset berubah (atau pengguna mengubah toggle), hitung profil dari preset (UA, touch, DPR), panggil `applyProfile(sessionId, profile)` (`browser.profile.set`), simpan ke `browserConfig.profile`, lalu muat ulang iframe agar header dan script bantu memakai profil baru. Preset "Responsive"/"Laptop" menghapus emulasi (profil kosong). Sediakan toggle manual kecil untuk Touch dan input DPR opsional bila pengguna ingin menyimpang dari preset. Saat tab dihydrate dari layout, terapkan `browserConfig.profile` ke sesi baru sebelum iframe memuat (sessionId dibuat ulang). Ikon info dengan tooltip: "Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi."
2. `ConsolePanel.svelte`: panel lipat kecil di bawah viewport (tombol toggle di toolbar-extra, tertutup secara default). Mendengarkan `window.addEventListener('message')`; terima hanya bila `event.origin` sama dengan origin proxy (diturunkan dari `proxyUrl`), `event.data.src === 'shikigami-browser'`, `sessionId` sama dengan tab ini, dan `type` adalah `console` atau `error`. Entri `error` ditampilkan sebagai level `error` (pesan + stack). Simpan paling banyak 500 entri (buang yang tertua), teks dirender sebagai teks biasa (tanpa `{@html}`). Filter level (log/warn/error, multi-pilih) dan tombol Bersihkan. Penghitung entri galat pada tombol toggle.
3. `index.ts`: ekspor komponen, tipe, dan `applyProfile`.
4. Dinonaktifkan dengan sopan bila `browser.profile.set` gagal: tampilkan pesan galat kecil, jangan crash tab.

Acceptance criteria:
- [ ] Memilih preset mobile menerapkan profil dan memuat ulang halaman; UA, touch, DPR halaman sesuai.
- [ ] Memilih Laptop/Responsive menghapus profil (UA asli kembali setelah muat ulang).
- [ ] Profil tersimpan di `browserConfig.profile` dan diterapkan ulang setelah restart/hydrate tanpa aksi pengguna.
- [ ] Panel console menampilkan log/warn/error dan galat tak tertangani dari halaman; pesan dengan origin atau `sessionId` salah diabaikan.
- [ ] Filter level dan tombol Bersihkan bekerja; batas 500 entri ditegakkan.
- [ ] Tooltip keterbatasan emulasi terlihat.
- [ ] Panel tertutup tidak menyimpan/menggambar berlebihan ketika tab non-aktif; listener dilepas saat komponen dihancurkan.
- [ ] Build frontend lulus (`svelte-check` bila tersedia di proyek).

ownedPaths:
- `frontend/src/modules/browser/emulation/EmulationControls.svelte`
- `frontend/src/modules/browser/emulation/ConsolePanel.svelte`
- `frontend/src/modules/browser/emulation/index.ts`

Fitur ini bisa dikerjakan paralel dengan `emulation-proxy-helper`; pengujian end-to-end penuh baru mungkin setelah keduanya digabung pada langkah Wiring.

## Path yang dimiliki

Hanya path ini yang boleh disentuh oleh tiket ini:

- `internal/browserproxy/emulation.go`
- `internal/browserproxy/helper_emulation.js`
- `frontend/src/modules/browser/emulation/` (termasuk `EmulationControls.svelte`, `ConsolePanel.svelte`, `index.ts`)

Titik ekstensi yang disebut di Wiring dikerjakan sebagai penambahan minimal dan harus dicatat eksplisit.

## Wiring

Langkah penutup tiket ini, dikerjakan setelah kedua fitur selesai, hanya memakai titik ekstensi yang sudah disediakan tiket 01/02/05:

1. Go: daftarkan `browser.profile.set` pada registry method browser. Pola di `cmd/shikigamid/wire_browser.go` (RegisterModule/Deps) dan pola `wire_docker.go`. Sentuhan minimal (penambahan saja): satu baris pendaftaran method yang memanggil fungsi daftar di `emulation.go`, dan satu pemanggilan `applyProfileHeaders` di handler proxy serta satu titik penggabungan script `helper_emulation.js` ke penyuntikan HTML. Bila tiket 01 menyediakan hook (daftar method tambahan/penyunting HTML yang dapat diperluas), pakai hook itu agar tidak mengubah handler; bila tidak, ubah seminimal mungkin dan sebut di catatan commit.
2. Frontend: dari `frontend/src/modules/browser/index.ts` (atau `BrowserTab.svelte`) render `EmulationControls` dan tombol toggle `ConsolePanel` di slot `toolbar-extra`, dan `ConsolePanel` di bawah `viewport-wrapper`. Penambahan satu impor dan satu elemen per slot; tidak ada perubahan lain pada file bersama. Tidak mengubah `layout/model.ts` karena `browserConfig.profile?` sudah ada pada kontrak tab; bila tipe `profile` belum dideklarasikan, tambah satu baris opsional pada tipe `browserConfig` dan sebut eksplisit.
3. Hubungkan perubahan preset dari modul responsive ke `EmulationControls` lewat store/prop `browserConfig` yang sudah ada (baca saja, tanpa mengedit `responsive/`).
4. Verifikasi manual cepat: jalankan app, buka tab browser ke dev server lokal, pilih preset iPhone, periksa UA/touch/DPR lewat `console.log` di halaman dan lihat hasilnya di panel; buka lagi preset Laptop dan pastikan emulasi hilang.

Tiket ini tidak bergantung pada tiket lain selain tiket 05 (dan secara transitif 01-02) yang sudah selesai.

## Guard

Cukup build berhasil, tanpa unit test:

- `go build ./...`
- Build frontend (mis. `npm run build` di `frontend/`, dan `svelte-check` bila tersedia).

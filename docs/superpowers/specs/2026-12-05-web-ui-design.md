# Web UI: Shikigami lewat browser

Status: fase 1 (W1–W4) diimplementasi di branch yang sama dengan spec ini; fase 2 (W5, layar kecil) belum. Tanggal: 2026-12-05.

Keputusan pertanyaan terbuka saat implementasi: (1) ukuran PTY mengikuti klien yang terakhir mengirim resize (perilaku daemon yang ada, tanpa perubahan); (2) konfigurasi app di mode web disimpan di `localStorage` browser, karena sifatnya per perangkat (zoom dan sejenisnya), jadi daemon tidak perlu `app.config.*`; (3) unggah file dari browser ditunda; (4) satu token untuk semua perangkat. Dokumen pemakaian: [docs/web.md](../../web.md).

## Tujuan

Membuka Shikigami dari browser mana pun (laptop, iPad, HP) tanpa memasang aplikasi, dengan UI yang **sama** dengan aplikasi desktop. Komputer yang menjalankan `shikigamid` menyajikan UI-nya sendiri; browser hanya menjadi layar. Aksesnya lewat Tailscale (`tailscale serve`), bukan port publik.

Bukan tujuan (fase ini):

- Menulis ulang UI. Frontend Svelte yang ada dipakai apa adanya.
- Layout khusus layar sentuh. Itu fase 2.
- Pengganti Remote (SSH). Remote tetap untuk GUI desktop yang berada di mesin lain; Web UI untuk perangkat tanpa aplikasi.
- Akses dari internet publik tanpa Tailscale.

## Gambaran

```
Browser (Tailscale aktif)
   │  https://shikigami.<tailnet>.ts.net      (tailscale serve, sertifikat otomatis)
   ▼
tailscaled ──► http://127.0.0.1:8787   shikigamid --web
                 ├─ GET /           UI statis (frontend/dist, di-embed)
                 ├─ POST /login     tukar token dengan cookie sesi
                 └─ GET  /ws        WebSocket: JSON-RPC 2.0, satu pesan per baris
                                    (protokol dan dispatcher sama dengan unix socket)
```

Daemon hanya mendengarkan di loopback. Yang menghadap tailnet adalah `tailscaled`, jadi tidak ada port yang terbuka ke LAN atau internet.

## Mengapa murah

Frontend hanya lewat satu celah ke dunia luar, `frontend/src/lib/ipc.ts`: `call(method, params)` dan `onEvent(prefix, fn)`. Di aplikasi desktop keduanya diteruskan Wails ke `Bridge.Call`, yang menggandakan JSON-RPC ke daemon. Di web, celah yang sama diisi WebSocket. Kode modul (terminal, file, git, grimoire, dan lainnya) tidak berubah.

Yang tidak lewat celah itu dan perlu pengganti (daftar lengkap, dari `grep` kode saat ini):

| Fungsi desktop | Di web |
|---|---|
| `Bridge.OpenDirectoryDialog` (dialog folder native) | Pemilih folder milik server yang sudah ada dari fitur Remote (`RemoteFolderPicker`, `fs.browse`) |
| `AppConfigGet` / `AppConfigSet` | `localStorage` browser (konfigurasi ini per perangkat) |
| `AppPID` (monitor resource per proses app) | Tidak ada baris "App" di mode web; daemon dan sesi tetap tampil |
| `runtime.BrowserOpenURL` | `window.open(url, '_blank', 'noopener')` |
| `runtime.EventsOn` untuk event menu, `host:state`, `host:install` | Menu native tidak ada; `host:*` tidak berlaku (lihat di bawah) |
| Kontrol jendela frameless (`WindowControls`) | Disembunyikan |
| `SetPageZoom`, `WindowSaveState` | Dilewati; zoom memakai browser |
| Host switcher dan Settings → Remote (SSH) | Disembunyikan: web berbicara dengan satu daemon, yaitu mesin yang menyajikannya |
| Drag and drop file lokal ke terminal | Dinonaktifkan (path lokal tidak ada artinya bagi server) |

Pemisahan itu dibuat satu lapisan, `lib/native.ts`, yang punya dua implementasi (Wails dan web). Modul memanggil `native.pickDirectory()`, `native.openURL()`, dan seterusnya, tidak lagi menyentuh `window.runtime` langsung.

## Komponen

### 1. Server web di daemon (`internal/webui`)

- Flag `shikigamid --web <addr>` (default mati). Contoh: `--web 127.0.0.1:8787`.
- Menolak alamat non-loopback kecuali ada `--web-allow-nonloopback` yang eksplisit, dengan peringatan di log. Tujuannya mencegah salah ketik membuka UI ke LAN.
- Menyajikan `frontend/dist` lewat `go:embed`. Biner daemon membesar sebesar ukuran dist; ukur dulu, dan bila terlalu besar sajikan dari direktori yang dikonfigurasi.
- `/ws`: tiap koneksi WebSocket adalah satu klien IPC. Pesan teks berisi satu objek JSON-RPC (sama dengan satu baris di unix socket). Dispatcher dan penyiaran event memakai kode `internal/ipc` yang ada; hanya lapisan transport yang baru. Daemon sudah melayani beberapa klien, jadi desktop dan browser bisa terhubung bersamaan.
- Ping/pong berkala dan batas ukuran pesan. Saat koneksi putus, sesi PTY tetap hidup (perilaku daemon yang sekarang).
- WebSocket memakai `github.com/gorilla/websocket`, yang sudah ada di modul sebagai dependensi tidak langsung (dari Wails), jadi tanpa dependensi jaringan baru.

### 2. Otentikasi (wajib, bukan opsional)

Daemon bisa menjalankan perintah apa pun sebagai pengguna, jadi siapa pun yang lolos otentikasi setara dengan shell. Tailscale membatasi siapa yang bisa menjangkau, bukan siapa yang boleh masuk.

- Token acak 256-bit dibuat saat `--web` pertama kali jalan, disimpan di `<DataDir>/web-token` (mode 0600). `shikigamictl web token` mencetaknya, `shikigamictl web rotate` menggantinya dan memutus semua sesi web.
- Halaman login meminta token; `POST /login` memverifikasi dengan perbandingan waktu-konstan lalu memberi cookie `HttpOnly; SameSite=Strict` (`Secure` bila diakses lewat HTTPS). Cookie berisi ID sesi acak yang disimpan di memori daemon, kedaluwarsa dapat diatur (default 30 hari, geser saat dipakai).
- `/ws` hanya menerima cookie yang valid, dan **header `Origin` harus sama dengan `Host`** (mencegah cross-site WebSocket hijacking).
- Pembatasan laju untuk percobaan login gagal per alamat sumber, dengan jeda yang naik.
- Tanpa HTTPS selain loopback: bila permintaan datang dengan `X-Forwarded-Proto: http` dari bukan loopback, ditolak. Browser juga mewajibkan HTTPS untuk clipboard dan PWA, jadi `tailscale serve` adalah jalur yang direkomendasikan.
- Opsional, kemudian: percayai header identitas `Tailscale-User-Login` dari `tailscale serve` sebagai faktor tambahan, atau sebagai pengganti token dengan daftar izin akun.

### 3. Frontend

- `lib/ipc.ts`: pilih transport saat memuat. Ada `window.go` berarti Wails; selain itu WebSocket ke `/ws` di origin yang sama. `inWails` diganti `transport: 'wails' | 'web'`. Bentuk `call` dan `onEvent` tidak berubah.
- Sambung ulang WebSocket dengan backoff 2 → 30 detik. Banner terputus yang ada (`ConnectionBanner`) dipakai ulang; setelah tersambung, UI memuat ulang state dan sesi di-attach ulang dengan scrollback.
- `lib/native.ts` seperti di atas; modul-modul yang menyentuh `window.runtime` dipindahkan ke sana.
- Halaman login sederhana yang ditampilkan saat `/ws` ditolak (401).
- Build web memakai `frontend/dist` yang sama; tidak ada build kedua.

### 4. CLI dan dokumentasi

- `shikigamictl web token|rotate|status`.
- `docs/web.md`: mengaktifkan `--web`, `tailscale serve --bg 8787`, mengganti nama mesin jadi `shikigami` (MagicDNS), mengaktifkan HTTPS certificates di admin console, memasang ke Home Screen. Catatan keamanan: token setara akses shell; jangan bagikan; putar bila ragu.
- README: satu paragraf dan tautan.

### 5. Fase 2: layar kecil (setelah fase 1 terbukti)

Fase 1 memakai UI desktop apa adanya. Itu nyaman di iPad dan browser laptop, sempit di HP. Fase 2, tanpa menulis ulang:

- Breakpoint: di bawah lebar tertentu, sidebar dan panel kanan menjadi laci; satu pane terminal tampil sekaligus.
- Bar tombol tambahan untuk terminal: Esc, Ctrl, Tab, panah, `|`, `~`.
- Target sentuh minimal 44 px, tanpa hover-only.
- Manifest PWA dan ikon.

## Pertanyaan terbuka

1. ~~**Dua klien pada satu sesi**~~: diputuskan: resize terakhir menang (perilaku daemon yang ada). Efek sampingnya, klien lain bisa melihat terminal terpotong atau berongga sampai mengubah ukuran sendiri.
2. ~~**Konfigurasi app**~~: diputuskan: `localStorage` per browser.
3. **Unggah file ke server**: drag and drop dinonaktifkan di fase 1. Perlu unggahan dari browser?
4. **Satu token atau banyak**: satu token per perangkat (bisa dicabut satu per satu) lebih aman, tapi lebih banyak UI. Fase 1 cukup satu token.

## Tiket (usulan)

| # | Tiket | Bergantung |
|---|---|---|
| W1 | `internal/webui`: HTTP, embed dist, `/ws` jembatan ke dispatcher IPC, `--web` | — |
| W2 | Otentikasi: token, login, cookie, cek Origin, pembatasan laju, `shikigamictl web` | W1 |
| W3 | Frontend: transport WebSocket di `ipc.ts`, `lib/native.ts`, halaman login, sembunyikan fitur desktop-only, `app.config.*` ke daemon | W1 |
| W4 | `docs/web.md`, README, uji end-to-end (klien WebSocket Go dan satu uji browser) | W2, W3 |
| W5 | Fase 2: responsif dan PWA | W4 |

## Pengujian

- Go: `httptest` + klien WebSocket untuk alur login, penolakan tanpa cookie, `Origin` salah, pembatasan laju, JSON-RPC bolak-balik, event, dan sambung ulang ke sesi PTY yang sama.
- Frontend: `npm run check`; uji bahwa modul tidak lagi mengakses `window.runtime` langsung.
- Manual: `tailscale serve` ke iPad dan HP, termasuk putus-sambung jaringan.

## Risiko

- **Akses setara shell.** Satu-satunya pertahanan nyata adalah token dan batas jangkauan Tailscale. Itu sebabnya otentikasi masuk fase 1, bukan belakangan.
- **Perangkat di tailnet yang hilang** bisa menjangkau UI. Token tetap dibutuhkan; putar bila perlu.
- **Nama `*.ts.net` tercatat di log transparansi sertifikat publik** (hanya nama, bukan isi). Domain sendiri menghindari ini.
- **Belum teruji di Safari iOS** untuk xterm.js, WebSocket yang ditangguhkan saat app di latar, dan keyboard virtual.

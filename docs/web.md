# Web UI: Shikigami lewat browser

Buka Shikigami dari browser mana pun (laptop, iPad, HP) tanpa memasang aplikasi. UI-nya sama dengan aplikasi desktop; komputer yang menjalankan `shikigamid` menyajikan halaman dan terminalnya, browser hanya menjadi layar. Aksesnya lewat [Tailscale](https://tailscale.com), tanpa port publik.

![Shikigami di browser, ukuran iPad](images/web-ipad.png)

```
Browser (Tailscale aktif)
   │  https://shikigami.<tailnet>.ts.net        (tailscale serve, sertifikat otomatis)
   ▼
tailscaled ──► http://127.0.0.1:8787   shikigamid --web
                 ├─ GET /          UI (di-embed di biner daemon)
                 ├─ POST /api/login  token → cookie sesi
                 └─ GET  /ws       WebSocket: JSON-RPC (protokol sama dengan unix socket)
```

Daemon hanya mendengarkan di `127.0.0.1`. Yang menghadap tailnet adalah `tailscaled`.

## Peringatan keamanan

**Akses ke UI web setara akses shell** di komputer ini: siapa pun yang login bisa menjalankan perintah apa pun sebagai akun Anda. Karena itu:

- Daemon menolak `--web` di alamat selain loopback, kecuali Anda beri `--web-allow-nonloopback` (jangan, kecuali paham risikonya).
- Setiap koneksi wajib login dengan token acak 256-bit. Token disimpan di `<DataDir>/web-token` (mode 0600).
- Cookie sesi `HttpOnly`, `SameSite=Strict`, dan `Secure` saat lewat HTTPS. WebSocket menolak `Origin` yang tidak sama dengan host (mencegah pembajakan lintas situs).
- Percobaan login gagal dibatasi: 5 percobaan pertama per sumber bebas, lalu jeda yang naik (maksimum 5 menit), plus batas global 60 gagal per menit.
- Jangan membagikan token. Ganti dengan `shikigamictl web rotate` bila ragu; semua sesi browser yang sedang login langsung diputus.
- Tailscale hanya membatasi siapa yang bisa menjangkau, bukan siapa yang boleh masuk. Perangkat di tailnet Anda yang hilang atau dipinjam tetap butuh token.

## Menyalakan

```
shikigamid --web 127.0.0.1:8787
shikigamictl web token        # cetak token login
```

Atau lewat environment variable (berguna bila daemon dinyalakan oleh aplikasi atau `shikigamid proxy`):

```
SHIKIGAMI_WEB=127.0.0.1:8787 shikigamid
```

Bila daemon sudah berjalan tanpa `--web`, hentikan dulu (`shikigamid stop`), lalu jalankan ulang dengan `--web`.

Buka `http://127.0.0.1:8787` di komputer itu sendiri, masukkan token, selesai.

![Halaman login](images/web-login.png)

## Dari HP atau iPad lewat Tailscale

1. Pasang Tailscale di komputer dan di perangkat Anda, login ke tailnet yang sama.
2. Di [admin console](https://login.tailscale.com/admin/dns) aktifkan **MagicDNS** dan **HTTPS Certificates**.
3. Opsional: ganti nama mesin menjadi `shikigami` (`tailscale set --hostname=shikigami`) agar alamatnya `shikigami.<tailnet>.ts.net`.
4. Di komputer: `tailscale serve --bg 8787`. Tailscale menyajikan HTTPS di port 443, khusus tailnet, dan meneruskannya ke `127.0.0.1:8787`.
5. Di perangkat: buka `https://shikigami.<tailnet>.ts.net`, masukkan token. Di iPad/iPhone Anda bisa memilih Bagikan → Tambah ke Layar Utama.

Gunakan HTTPS: browser mewajibkan konteks aman untuk clipboard dan fitur PWA.

> Nama `*.ts.net` yang mendapat sertifikat tercatat di log transparansi sertifikat publik (hanya nama mesin dan tailnet, bukan isi). Bila itu masalah, pakai domain sendiri yang A record-nya menunjuk ke IP Tailscale komputer, dengan sertifikat lewat reverse proxy seperti Caddy.

## Tampilan mobile

Di layar sempit (lebar <= 768 px, atau HP landscape) UI otomatis berganti ke tata letak satu panel. Aplikasi desktop tidak berubah.

- **Navigasi bawah**: Sesi, Terminal, File, dan Lainnya (Lark, Thread, Grimoire, Dashboard, Pengaturan).
- **Bar tombol terminal**: Esc, Tab, Ctrl (tempel sekali, lalu ketik huruf), panah (tahan untuk mengulang), `| ~ / -`, `^C`, dan Tempel. Tombol paling kiri menyembunyikan keyboard.
- **Keyboard virtual**: tinggi aplikasi mengikuti visual viewport, jadi terminal dan bar tombol tidak tertutup keyboard.
- **Mode fokus saat mengetik**: begitu keyboard terbuka, bar atas, tab, dan navigasi bawah disembunyikan supaya terminal (dan sesi Claude) mendapat baris sebanyak mungkin. Tutup keyboard (tombol "Tutup" yang besar di kiri bar tombol) untuk menampilkannya lagi.
- **Zoom terminal**: tombol **A−** / **A+** di bar tombol, atau cubit dua jari di atas terminal. Ukurannya diingat per browser (50%–180%). Perkecil font untuk melihat lebih banyak baris dan kolom. Tombol **80** memilih font terbesar yang masih memuat 80 kolom, cocok untuk Claude dan TUI lain yang dirancang untuk 80 kolom (di portrait HP hasilnya kecil; landscape jauh lebih lega).
- **Satu pane terlihat**: pane yang fokus. Split dan drag pane dimatikan di layar kecil.
- **Dialog penuh layar**, input 16 px (iOS tidak memperbesar halaman), dan area aman untuk poni dan indikator beranda.
- **Pasang sebagai aplikasi**: di Safari pilih Bagikan, lalu Tambah ke Layar Utama. Di Chrome Android pilih Instal aplikasi. Berjalan tanpa bar alamat.

## Menyalakan dari aplikasi desktop

Tanpa flag apa pun, server web bisa diatur dari **Pengaturan, Server web** di aplikasi desktop:

- Tombol **Jalankan** atau **Hentikan**, dan ganti port.
- **Publikasikan lewat Tailscale** menjalankan `tailscale serve --bg <port>` untuk Anda (dan mematikannya saat dihentikan). Nama perangkat Anda di tailnet ditampilkan.
- **Tanpa token** dan daftar **Host yang diizinkan** (lihat bagian di bawah). Tombol "Pakai nama ini" menambahkan nama Tailscale perangkat ini.
- Bila memakai token: tampilkan, salin, atau ganti token dari sana.

Pengaturan disimpan di `<DataDir>/web.json` dan server menyala otomatis saat daemon mulai bila terakhir Anda biarkan aktif. Flag `--web` tetap berlaku dan menang atas pengaturan tersimpan; pada mode itu halaman pengaturan hanya-baca. Halaman ini hanya ada di aplikasi desktop, bukan di browser, supaya Anda tidak mematikan akses Anda sendiri.

## Tanpa token (`--web-no-auth`)

Bila Anda sudah mengandalkan Tailscale untuk membatasi siapa yang bisa menjangkau mesin ini, token bisa dimatikan:

```sh
shikigamid --web 127.0.0.1:8787 --web-no-auth     # atau SHIKIGAMI_WEB_NO_AUTH=1
tailscale serve --bg 8787
```

Perangkat mana pun di tailnet Anda langsung masuk tanpa layar login. Yang perlu dipahami:

- Daemon bisa menjalankan shell. Siapa pun yang bisa membuka alamatnya punya akses setara akun Anda di mesin ini.
- Karena `tailscale serve` meneruskan lewat loopback, daemon tidak bisa membedakan perangkat Anda dari perangkat lain di tailnet. Pastikan tailnet hanya berisi perangkat Anda sendiri, atau batasi lewat ACL Tailscale.
- Jangan pakai `tailscale funnel` (internet publik) bersama opsi ini.
- Host dibatasi (anti DNS rebinding). Bawaan: `localhost`, `127.0.0.1`, `::1`, dan `*.ts.net`. Lebih ketat: `--web-allow-host noobee.tailxxxx.ts.net` (env `SHIKIGAMI_WEB_ALLOW_HOST`, pisahkan koma); bila diisi, hanya host itu dan localhost yang diterima.
- Tidak bisa digabung dengan `--web-allow-nonloopback`.

## Perbedaan dengan aplikasi desktop

UI-nya sama, dengan penyesuaian ini:

| Hal | Di browser |
|---|---|
| Dialog pilih folder | Pemilih folder milik komputer yang menyajikan UI (folder di komputer itu, bukan di perangkat Anda) |
| Host switcher dan Settings → Remote (SSH) | Tidak ada. Web berbicara dengan satu daemon, yaitu komputer yang menyajikannya. Untuk server lain pakai Remote (SSH) di aplikasi desktop |
| Zoom | Memakai zoom browser (Ctrl +/-); konfigurasi aplikasi disimpan di `localStorage` browser |
| Kontrol jendela, baris "App" di monitor resource | Tidak ada |
| Link eksternal | Dibuka di tab baru |
| Drag and drop file lokal ke terminal | Tidak tersedia |
| Koneksi putus | Banner muncul dan browser menyambung ulang otomatis (jeda 2 → 30 detik). Setelah tersambung, halaman dimuat ulang dan workspace yang sedang dibuka dibuka lagi; klik sesi di sidebar untuk attach ulang dengan scrollback utuh. Sesi di komputer tetap berjalan |

Desktop dan browser boleh terhubung ke daemon yang sama bersamaan. Bila keduanya membuka sesi terminal yang sama, ukuran terminal mengikuti klien yang terakhir mengubah ukuran.

Pintasan keyboard memakai kombinasi yang sama dengan aplikasi desktop (macOS ⌘, lainnya Ctrl+Shift). Browser memegang sebagian kombinasi (misalnya ⌘T, Ctrl+Shift+T), jadi beberapa pintasan tidak sampai ke Shikigami; semua aksi tetap bisa dijangkau lewat klik dan command palette.

## Build

Biner `shikigamid` menyertakan UI web di dalamnya. Skrip build menyalin `frontend/dist` ke `internal/webui/dist` sebelum membangun daemon (`make build`, `scripts/build.ps1`, `scripts/build-remote.*`). Daemon yang dibangun tanpa UI tetap berjalan; `--web` lalu menampilkan petunjuk "UI web belum dibangun". Alternatif tanpa membangun ulang: `shikigamid --web 127.0.0.1:8787 --web-dir <folder dist>`.

## Belum diverifikasi

- Diuji di Windows 11 dengan Microsoft Edge (otomatis, via Playwright) lewat loopback, termasuk login, pemilih folder, sesi terminal, pemutusan koneksi paksa dan sambung ulang, serta tampilan ukuran iPad.
- Belum diuji: `tailscale serve` sungguhan, Safari di iOS/iPadOS (xterm.js, keyboard virtual, koneksi yang ditangguhkan saat di latar), Firefox, macOS, dan daemon Linux.
- Belum ada tata letak khusus layar kecil; di HP tampilannya sempit karena memakai layout desktop apa adanya.
- Satu token untuk semua perangkat; belum ada token per perangkat.

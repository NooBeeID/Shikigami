# Shikigami

Shikigami (式神) adalah roh pelayan yang dipanggil penyihir; di sini, tiap sesi agent adalah roh yang kamu panggil dan perintah. Go module: `github.com/NooBeeID/shikigami`. Sebelumnya bernama "aiterm" (working title).

Aplikasi desktop (macOS dan Windows) untuk menjalankan banyak sesi AI agent (Claude Code, Codex, atau shell biasa) dalam terminal, dikelompokkan per **workspace** yang berisi beberapa project. Dibuat ringan: tanpa Electron, tanpa polling. Bisa juga bekerja di server/komputer lain lewat SSH.

![Demo: pindah ke server remote, buka folder server, jalankan sesi, putus dan tersambung ulang](docs/images/remote-demo.gif)

Unduh rilis di [Releases](https://github.com/NooBeeID/Shikigami/releases): `.dmg` untuk macOS dan paket zip + `install.cmd` untuk Windows. Atau build sendiri (lihat [Build](#build)).

Terdiri dari tiga biner:

- `shikigamid`: daemon Go. Mengelola workspace, sesi PTY, file, status sesi, dan mention antar sesi. Berjalan terpisah dari UI, jadi sesi tetap hidup walau window ditutup.
- `shikigami`: aplikasi Wails (WKWebView, bukan Chromium) dengan frontend Svelte + xterm.js. Menyalakan daemon otomatis bila belum berjalan.
- `shikigamictl`: CLI debug untuk daemon.

Status: fase 0–3 di spec, port Windows, dan Remote (SSH) sudah ter-merge (rilis terbaru: v0.2.0). Belum ada pengujian dengan agent sungguhan untuk deteksi status dari hooks dan mention antar agent; lihat [Keterbatasan](#keterbatasan-yang-diketahui).

## Panduan penggunaan

### 1. Pasang dan buka

- **Windows**: unduh `Shikigami-<versi>-windows-x64.zip` dari Releases, ekstrak, klik dua kali `install.cmd`, lalu buka **Shikigami** dari Start Menu. Per-pengguna, tanpa admin. Biner belum ditandatangani, jadi SmartScreen bisa memberi peringatan (More info → Run anyway).
- **macOS** (Apple Silicon): unduh `Shikigami-<versi>-macos-arm64.dmg` dari Releases, buka, seret **Shikigami** ke **Applications**, lalu buka dari Launchpad. Aplikasi belum di-notarize Apple, jadi Gatekeeper bisa menolak saat pertama dibuka; lihat [Verifikasi macOS](#verifikasi-macos-gatekeeper). Checksum ada di berkas `.sha256` di sebelahnya. Build sendiri: `make app` lalu `make install` (pasang ke `/Applications`), atau `make dist-mac VERSION=x.y.z` untuk membuat `.dmg` di `build/release/`.

#### Verifikasi macOS (Gatekeeper)

Build rilis ditandatangani ad-hoc dan belum di-notarize, jadi macOS menolak membukanya ("tidak dapat diverifikasi" / "Apple tidak dapat memeriksa..."). Penyebabnya atribut karantina yang ditempel browser saat mengunduh DMG. Pilih salah satu cara, dari yang paling aman:

1. **Open Anyway lewat Pengaturan.** Coba buka aplikasinya sekali, lalu **System Settings → Privacy & Security**, gulir ke bawah, klik **Open Anyway** di samping Shikigami, dan konfirmasi dengan kata sandi/Touch ID. Cukup sekali per versi. Jika tombolnya tidak muncul, Mac kamu dikelola MDM yang melarangnya; minta admin IT.
2. **Klik kanan → Open → Open** pada `Shikigami.app` di Applications (untuk macOS lama; di macOS 15 ke atas sering tidak lagi cukup, pakai cara 1).
3. **Skrip pemasangan** untuk pasang/upgrade sekaligus (cek checksum, tutup daemon lama, salin ke Applications, verifikasi codesign):

   ```sh
   scripts/install-dmg.sh --trust ~/Downloads/Shikigami-<versi>-macos-arm64.dmg
   ```

   `--trust` menghapus karantina (`xattr -dr com.apple.quarantine /Applications/Shikigami.app`). Tanpa flag itu skrip tetap memasang tapi membiarkan Gatekeeper memeriksa. Pakai `--trust` hanya untuk DMG dari sumber yang kamu percaya.
4. **Unduh tanpa karantina.** Berkas yang diambil lewat `curl` atau `gh release download` tidak diberi karantina, jadi tidak perlu langkah di atas.

Upgrade cukup memasang versi baru di atas yang lama (tutup aplikasi dulu); data di `~/Library/Application Support/shikigami` tetap ada. Perbaikan permanen adalah menandatangani dengan Developer ID dan notarize (`xcrun notarytool`) di pipeline rilis.

Saat pertama dibuka kamu melihat layar sambutan dengan **Open Workspace** dan **Create New Workspace**.

![Layar sambutan](docs/images/welcome.png)

### 2. Buat workspace dan project

Workspace adalah kelompok project; daftar sesi milik workspace. **Open Workspace** memilih folder yang sudah ada; **Create New Workspace** membuat yang baru. Project tambahan bisa ditambahkan dari panel file (**Open Folder…**). Pohon project muncul di panel kanan (tab **Files**), lengkap dengan tab **Review** dan **Activity**.

![Workspace terbuka dengan pohon file](docs/images/remote-workspace.png)

### 3. Jalankan sesi agent

Klik **+ New Session**, pilih project, lalu provider: **Claude Code**, **Codex**, atau **Shell**. Tiap sesi punya terminal sendiri, dan statusnya (berjalan, menunggu, selesai, idle) tampil di sidebar. Sesi tetap hidup walau window ditutup; buka lagi dan klik sesinya untuk menyambung dengan scrollback.

![Menu New Session](docs/images/new-session.png)

![Sesi shell berjalan](docs/images/remote-session.png)

Pintasan (macOS ⌘, Windows `Ctrl+Shift`): `T` sesi baru, `D` split, `K` command palette, `B` sidebar.

### 4. Bekerja di server lewat SSH (opsional)

Cocok bila disk laptop terbatas: file, Claude, dan agen berjalan di server/komputer rumah, laptop hanya menampilkan.

1. **Di server**: aktifkan `sshd` (Windows: OpenSSH Server), login `claude` sekali di sana, dan daftarkan public key laptop (`ssh-copy-id user@host`). Pastikan `ssh user@host` masuk tanpa password. Beda jaringan atau di balik NAT: pasang [Tailscale](https://tailscale.com) di kedua mesin.
2. **Di Shikigami**: ⚙ Settings → **Remote (SSH)** → isi nama dan `user@host` (port dan private key opsional) → **Pasang & simpan**. Shikigami mengunggah daemon ke server dan memverifikasinya.

   ![Form tambah server](docs/images/remote-add.png)

   ![Server terpasang](docs/images/remote-installed.png)

3. **Pindah host**: klik chip host di topbar (default **Local**) lalu pilih server.

   ![Pemilih host di topbar](docs/images/host-switcher.png)

4. **Buka folder server**: **Open Workspace** sekarang menampilkan folder milik server. Ketik path atau telusuri, lalu **Pilih folder ini**.

   ![Pemilih folder server](docs/images/remote-folder-picker.png)

5. **Kerja seperti biasa**: sesi, file, dan git semuanya berjalan di server.
6. **Koneksi putus**: banner muncul, Shikigami menyambung ulang otomatis, workspace dibuka lagi, dan sesi bisa di-attach dengan scrollback utuh. Agen di server tidak berhenti.

   ![Banner saat koneksi putus](docs/images/reconnect-banner.png)

   ![Sesi tersambung kembali](docs/images/reattached.png)

Untuk kembali ke mesin ini, pilih **Local** di chip host. Panduan lengkap, termasuk server Windows, Tailscale, dan batasan: [docs/remote.md](docs/remote.md).

### 5. CLI

`shikigamictl` bisa dipakai tanpa GUI, misalnya `shikigamictl session list` atau `shikigamictl remote add rumah user@host`. Lihat [Daemon dan CLI saja](#daemon-dan-cli-saja).

## Fitur

- **Workspace**: satu workspace berisi banyak project. Daftar sesi milik workspace, bukan project, jadi tidak berubah saat berpindah project.
- **Sesi terminal**: banyak terminal per workspace (xterm.js), tiap sesi punya project (working directory) dan provider sendiri: `claude`, `codex`, atau `shell`. Scrollback 256 KiB per sesi dikirim ulang saat UI tersambung kembali.
- **Baca dan tulis file**: tree project (dimuat per folder), tab viewer, dan editor teks polos dengan simpan Cmd+S. `.txt` dan `.md` tampil dengan markdown view; jenis lain sebagai teks. File biner ditolak. Ada peringatan bila file berubah di disk saat tab terbuka.
- **Tentang**: versi aplikasi (UI) dan versi daemon yang sedang berjalan, beserta PID, waktu mulai, dan folder data. Bila keduanya berbeda (biasanya daemon lama masih hidup setelah update), muncul peringatan beserta cara memperbaikinya. Tombol **Salin info** menyalin ringkasan versi untuk laporan bug. Versi ditanam saat build lewat `VERSION` (`make dist-mac VERSION=x.y.z`, atau CI dari tag); build lokal tanpa `VERSION` tertulis `dev`.

  ![Halaman Tentang](docs/images/settings-tentang.png)
  ![Peringatan versi beda](docs/images/settings-tentang-beda-versi.png)
- **Launch Preset**: perintah sendiri untuk menjalankan Claude/Codex/shell, mis. preset "Claude Kantor" = `claude-ac --dangerously-skip-permissions`. Atur di Settings > Launch Preset (nama, jenis dasar, perintah, env), atau lewat `shikigamictl preset list|add|rm`. Preset muncul di popup Sesi baru dan bisa dibuka langsung dengan ⌥⌘1–9 (Windows: Ctrl+Shift+Alt+1–9) sesuai urutannya. Jenis dasar menentukan integrasi (status, MCP, hooks), dan flag izin bawaan Claude/Codex tetap otomatis ditambahkan.

  **Preset untuk agent thread:** di Settings > Agent, tiap agent punya kolom **Preset peluncuran** (hanya preset berjenis dasar sama dengan provider agent yang bisa dipilih). Master dan peserta thread yang memakai agent itu diluncurkan lewat preset tersebut, jadi bisa memakai akun/binary lain (mis. Claude kantor via `CLAUDE_CONFIG_DIR`), termasuk saat dihidupkan ulang setelah daemon restart. Kosong = `claude` bawaan seperti sebelumnya.

  ![Form agent dengan preset](docs/images/agent-preset-form.png)
  ![Daftar agent menampilkan preset](docs/images/agent-preset-list.png)
- **Status sesi**: berjalan / menunggu / selesai / idle, berbasis event hooks provider (bukan polling), dengan notifikasi di UI.
- **Mention antar sesi**: dari user lewat UI (`@nama-sesi`, kirim dengan Cmd/Ctrl+Enter), dan dari agent lewat server MCP lokal (`list_sessions`, `send_message`, `read_output`). Pesan masuk antrean dan dikirim saat sesi target idle. Mode pengiriman dari agent: `auto`, `confirm_agent` (default), `user_only`.
- **Chat Layar** (aplikasi desktop Windows, host Local): share window training dari dalam Shikigami, lalu tanya Claude tentang yang tampil. Tiga panel: video, frame yang ditanyakan, dan chat. Frame dibekukan saat kamu mulai mengetik dan baru terkirim saat kamu menekan Kirim. Tombol **Balas** di sebuah pesan memakai frame dan kutipan pesan itu, tanpa memotret layar lagi. **Tandai** menyimpan frame dan catatan singkat tanpa bertanya. **Rangkum** menyusun ringkasan training dari tanya jawab dan momen yang ditandai (paling banyak 40 slide terbaru), disimpan sebagai `rangkuman-*.md`. AI di sini tidak punya alat apa pun. Tanya jawab dan gambarnya tersimpan di `screenchat/` pada folder data. Buka lewat command palette atau menu pane. Audio tidak ikut didengar.
- **Monitor resource**: CPU dan memori total proses Shikigami tampil di bilah atas; klik untuk rincian per proses: daemon, app (termasuk WebKit), dan tiap sesi. Diukur tiap 5 detik, hanya saat jendela terlihat.
- **Grimoire**: knowledge internal per project, dibangun dari isi project dan tampil sebagai buku dan chapter di item rail Grimoire (icon buku). Bila belum pernah dibangun, panel menampilkan tombol Generate Grimoire; bisa juga lewat `shikigamictl grimoire build`. Knowledge di-inject ke sesi dengan ukuran token terukur, di-refresh inkremental dengan penanda chapter yang usang (stale), dan bisa memakai LLM. Disimpan di data dir Shikigami, bukan di repo project.
- **Database (DB client)**: item rail **Database** berisi klien ringan untuk PostgreSQL, MySQL, MariaDB, TiDB, CockroachDB, SQL Server, Oracle, SQLite, MongoDB, dan Redis. Kelola koneksi (tambah/ubah/hapus/Test connection, TLS, URI mentah untuk Mongo/Redis), jelajahi isinya (SQL: database/schema, tabel/view, kolom + key; Mongo: database, koleksi, perkiraan jumlah dokumen; Redis: `SCAN` bertahap dengan pola, tipe, TTL, dan nilai string/hash/list/set/zset/stream secara ringkas), lalu jalankan query di tab sendiri: SQL dengan editor (highlight sintaks, autocomplete nama tabel/kolom/alias, snippet seperti `sel`, `ins`, `join`) + tabel hasil (NULL dibedakan dari string kosong, salin/ekspor CSV dan JSON). Ctrl/Cmd+Enter menjalankan teks yang dipilih, atau seluruh isi editor bila tidak ada seleksi; beberapa pernyataan dijalankan berurutan dan berhenti di galat pertama. Klik kanan tabel/view untuk Select 100/1000 baris, COUNT, daftar kolom, dan template INSERT/UPDATE/DELETE, Mongo dengan `find` (filter/projection/sort/skip) atau `aggregate` dan hasil JSON yang bisa dilipat, Redis dengan konsol satu perintah per baris. Klik tabel/koleksi/key membuka datanya; riwayat query disimpan per koneksi. **Aman secara bawaan**: tiap koneksi read-only (SQL dalam transaksi read-only + hanya SELECT/WITH/SHOW/EXPLAIN; SQL Server dan TiDB tidak punya transaksi read-only yang ditegakkan server, jadi di sana hanya pemeriksaan teks query yang berlaku, Redis menolak perintah tulis, Mongo menolak `$out`/`$merge` dan JavaScript server), hasil dibatasi 500 baris (bisa diubah), timeout 30 dtk, query yang dibatalkan ikut dibatalkan di server, dan ukuran respons dipotong dengan penanda "terpotong". Mematikan read-only harus dilakukan eksplisit di pengaturan koneksi.
- **Containers (Docker)**: item rail Containers menampilkan container berjalan dan berhenti (filter Semua/Berjalan/Berhenti, cari nama/image, segar otomatis tiap 4 dtk saat panel terlihat). Klik container untuk detail (inspect, port, env, mount, network, label, resource) dan log (tail 500 baris, follow live, timestamp, cari, salin). Aksi start/stop/restart (stop/restart minta konfirmasi); tanpa remove/prune/exec. Memakai Docker CLI (`docker` harus ada di PATH); bila CLI tidak ada, daemon mati, atau izin ditolak, panel menampilkan pesannya.

Belum ada: penataan project otomatis (fase 5 di spec), syntax highlighting.

## Prasyarat

- macOS (Apple Silicon, belum diuji ulang sejak port Windows) atau Windows 10 1809+/11 (lihat [Windows](#windows))
- Go (versi sesuai `go.mod`)
- Node.js dan npm
- Xcode Command Line Tools (cgo/WebKit untuk `build-app`)
- Opsional untuk menjalankan agent: `claude` dan/atau `codex` ada di `PATH`

Wails CLI tidak wajib; `build-app` memakai `go build -tags desktop,production` dengan `CGO_LDFLAGS="-framework UniformTypeIdentifiers"` (sudah diatur di Makefile; wajib bila membuild manual).

## Build

```
make build
# atau
scripts/build.sh
```

Hasil ada di `build/bin/` (`shikigamid`, `shikigamictl`, `shikigami`). Target lain:

- `make build-ui`: `npm install` dan build frontend (`frontend/dist`)
- `make build-daemon`: build `shikigamid` dan `shikigamictl`
- `make build-app`: salin `frontend/dist` ke `app/dist` lalu build app Wails
- `make run-daemon`: build dan jalankan daemon
- `make clean`: hapus artefak build
- `make check`: `go build ./...`

Uji: `go test ./...` (termasuk e2e Remote lewat `ssh` asli) dan `cd frontend && npm run check`.

## Windows

Prasyarat: Go, Node.js, dan WebView2 Runtime (sudah ada di Windows 10/11 terbaru). Sesi terminal memakai ConPTY, jadi butuh Windows 10 versi 1809 atau lebih baru.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1     # hasil: build\bin\shikigami.exe, shikigamid.exe, shikigamictl.exe
build\bin\shikigami.exe
```

- Shell default: `pwsh`, lalu `powershell`, lalu `%COMSPEC%`.
- Data: `%LOCALAPPDATA%\shikigami` (override dengan `SHIKIGAMI_DATA_DIR`). Daemon memakai unix socket (AF_UNIX, didukung Windows 10+).
- Pintasan: macOS memakai ⌘; Windows memakai `Ctrl+Shift` (varian: `Ctrl+Shift+Alt`) agar tidak bentrok dengan Ctrl+B/D/K/T milik terminal. Contoh: `Ctrl+Shift+T` sesi baru, `Ctrl+Shift+D` split, `Ctrl+Shift+K` palette, `Ctrl+Shift+B` sidebar.
- Menghentikan daemon: `Stop-Process -Name shikigamid`.
- Target `make`, `make-app.sh`, dan `install.sh` hanya untuk macOS.

## Remote (SSH)

Claude dan agen bisa berjalan di server/komputer lain; Shikigami di laptop menjadi tampilannya, jadi file proyek tidak memakan disk laptop. Otentikasi memakai SSH public key dan tidak ada port yang dibuka. Agen di server tetap berjalan saat koneksi putus.

Settings → **Remote (SSH)** → isi `user@host` → **Pasang & simpan**, lalu pilih host di topbar. Dari CLI: `shikigamictl remote add rumah user@host`. Panduan lengkap (persiapan server, Tailscale untuk beda jaringan, Windows, batasan): [docs/remote.md](docs/remote.md).

## Web UI (browser)

Shikigami juga bisa dibuka dari browser, termasuk di iPad atau HP, tanpa memasang aplikasi: komputer yang menjalankan `shikigamid` menyajikan UI yang sama, diakses lewat Tailscale. Akses setara shell, jadi wajib login dengan token.

```
shikigamid --web 127.0.0.1:8787
shikigamictl web token
tailscale serve --bg 8787        # lalu buka https://<nama-mesin>.<tailnet>.ts.net
```

![Shikigami di browser, ukuran iPad](docs/images/web-ipad.png)

Panduan lengkap, catatan keamanan, dan batasan: [docs/web.md](docs/web.md).

## Menjalankan

```
pkill -x shikigamid          # hentikan daemon lama (penting setelah build ulang)
open build/bin/shikigami     # atau: build/bin/shikigami
```

App mencari `shikigamid` di folder yang sama dengan `shikigami` (lalu di `PATH`) dan menyalakannya bila belum berjalan. Daemon tetap hidup setelah window ditutup; hentikan dengan `pkill -x shikigamid`. Setelah build ulang, hentikan dulu daemon lama, karena app akan tersambung ke daemon yang sedang berjalan.

Langkah pertama di window: buat workspace di sidebar, tambahkan project dengan mengetik path folder (dialog pilih folder native belum tersedia dari Wails v2), lalu buat sesi.

### Data

- Direktori data default: `~/Library/Application Support/shikigami` (mode 0700), berisi `workspaces.json`, `config.json`, socket `shikigamid.sock`, dan log `shikigamid.log`.
- Data dari nama lama (`~/Library/Application Support/aiterm`) tidak dipindahkan otomatis. Bila ada workspace di sana: hentikan daemon lama (`pkill -x aitermd`), lalu `mv ~/Library/Application\ Support/aiterm ~/Library/Application\ Support/shikigami`.
- Override dengan `SHIKIGAMI_DATA_DIR` (path socket maksimal sekitar 100 byte). Untuk mencoba tanpa menyentuh data nyata: `SHIKIGAMI_DATA_DIR=$(mktemp -d) build/bin/shikigami`, dijalankan langsung dari shell (bukan lewat `open`).
- **Kredensial DB client**: koneksi tersimpan di `dbconnections.json` (data dir) dan riwayat query di `dbhistory.json`, keduanya ditulis atomik dengan izin 0600 (hanya pemilik; di Windows izin ini bergantung ACL profil pengguna). **Password dan URI tersimpan sebagai teks biasa di berkas itu, tidak dienkripsi**: pustaka standar Go tidak punya penyimpanan rahasia lintas-OS, dan kunci enkripsi yang disimpan di samping berkas tidak menambah perlindungan nyata. Password tidak pernah dikirim balik ke UI (daftar koneksi hanya memuat `hasPassword`), tidak muncul di log atau pesan galat, dan saat edit, kolom password kosong berarti mempertahankan yang lama. Gunakan akun database dengan hak minimal, dan jangan menaruh data dir di folder yang disinkronkan ke cloud. Riwayat query bisa memuat data sensitif yang kamu ketik; hapus lewat tombol Riwayat > Hapus riwayat.

### Daemon dan CLI saja

```
build/bin/shikigamid                 # atau: make run-daemon
build/bin/shikigamictl ping          # mencetak pong
build/bin/shikigamictl info
build/bin/shikigamictl help
```

Perintah `shikigamictl`: `fs`, `info`, `mention`, `ping`, `preset`, `provider`, `remote`, `session`, `status`, `web`, `workspace`. Flag `--socket <path>` mengganti socket default. Contoh: `shikigamictl session new`, `shikigamictl session list`, `shikigamictl workspace list`.

## Arsitektur

```
 Wails UI (Svelte + xterm.js) ──JSON-RPC 2.0 lewat unix socket──┐
                                                                ▼
                                          Daemon Go (shikigamid)
                                          - workspace, sesi, PTY
                                          - file service
                                          - status sesi (hooks)
                                          - mention (server MCP lokal)
                                                  │
                                                  ▼
                              claude / codex / shell (proses di PTY)
```

- IPC: JSON-RPC 2.0, satu pesan JSON per baris, di `<DataDir>/shikigamid.sock`. Event server ke klien berupa notifikasi `event` dengan `topic`. Tidak ada polling.
- App Wails meneruskan semua event daemon ke UI lewat event Wails `daemon:event`.
- Modul daemon mendaftarkan diri lewat `init()` di `cmd/shikigamid/wire_<modul>.go`; subcommand CLI lewat `cmd/shikigamictl/cmd_<modul>.go`. Frontend memuat `frontend/src/modules/*/index.ts` otomatis dan mendaftarkan panel/tab lewat `lib/registry.ts`.

## Struktur

- `cmd/shikigamid`, `cmd/shikigamictl`: daemon dan CLI debug
- `internal/ipc`: server dan klien JSON-RPC
- `internal/paths`: direktori data dan path socket
- `internal/session`: manajer sesi, scrollback, antarmuka PTY (`session/pty`)
- `internal/provider`: adapter claude, codex, shell
- `internal/workspace`: workspace, project, dan konfigurasi
- `internal/fsx`: file service (tree, baca/tulis, watch)
- `internal/webui`: server UI web (HTTP, WebSocket, token)
- `internal/status`: status sesi dan Idle API
- `internal/mention`: server MCP lokal dan antrean mention
- `app/`: app Wails dan jembatan ke daemon
- `frontend/`: UI Svelte (`modules/` per kemampuan, `lib/` registry dan klien IPC)
- `scripts/`: `build.sh` dan `ticket-status.sh`
- `docs/`: spec, tiket, plan, dan laporan perf (lihat di bawah)

## Dokumen dan alur kerja

- Spec: `docs/superpowers/specs/2026-11-21-ai-terminal-design.md`
- Laporan spike RAM/CPU: `docs/perf/spike-report.md`
- Tiket: `docs/tickets/` (satu tiket per epic); plan implementasi: `docs/plans/<tiket>/`

Alur kerja memakai custom command di `.claude/commands/`:

| Command | Fungsi |
|---|---|
| `/create-ticket-from-spec` | Pecah spec menjadi tiket epic di `docs/tickets/` |
| `/plan-from-tiket <tiket>` | Buat `overview.md` dan satu plan per fitur di `docs/plans/<tiket>/` |
| `/implement-feature <tiket>` | Implementasi di git worktree, lalu squash merge ke `main` bila build lulus |
| `/ticket-status` | Tabel status semua tiket beserta dependensinya |

## Keterbatasan yang diketahui

- GUI untuk macOS dan Windows; Linux belum (daemon dan CLI sudah jalan di Linux, dipakai sebagai server Remote). Jalur macOS belum dijalankan sejak port Windows dan fitur Remote.
- Remote (SSH): belum diuji dengan OpenSSH Server Windows asli, `claude`/`codex` sungguhan di server, maupun jaringan berbeda; satu host aktif per jendela. Rincian di [docs/remote.md](docs/remote.md).
- Belum diuji dengan agent sungguhan: deteksi status dari hooks (skema hooks Claude Code diasumsikan dari dokumentasi) serta antrean dan deteksi idle untuk mention.
- Mention dari agent lewat MCP hanya tersambung untuk sesi `claude`; provider `codex` dan `shell` belum menerjemahkan konfigurasi MCP.
- Token MCP terikat ke sesi pada request pertama, bukan saat peluncuran.
- Daemon yang menggantung bisa menahan startup app (ping tanpa timeout di klien IPC).
- Target UI "di bawah 200 MB dengan 6 sesi" belum terukur; estimasi 189–212 MB (lihat laporan spike). Ukur ulang dengan banyak tab.
- Tampilan UI belum diverifikasi secara visual oleh pengembang otomatis; coba langsung di window.
- DB client: driver PostgreSQL, MySQL, MongoDB, dan Redis baru lolos build, vet, dan uji unit (guard, penyamaran kredensial, store, pemotongan hasil, konsol Redis terhadap server RESP palsu); uji integrasi terhadap server asli ada di `internal/dbclient/integration_test.go` (tag `integration`) dan belum pernah dijalankan karena tidak ada Docker saat pengembangan. Ekspor CSV/JSON lewat tombol Unduh bergantung webview (Salin selalu tersedia). Redis: pembatalan query berarti menutup koneksi klien (perintah panjang yang sudah berjalan di server tidak dihentikan); Mongo: pembatalan oleh pengguna memakai `killOp` best-effort (butuh hak `inprog`/`killop`) dan batas waktu lewat deadline context; TLS "lewati verifikasi" tidak memeriksa sertifikat server.
- Monitor resource memakai API privat macOS (`responsibility_get_pid_responsible_for_pid`, dicari lewat dlsym) untuk menghitung proses WebKit milik app; bila simbol itu hilang, WebKit tidak dihitung (baris App jadi lebih kecil). RSS menghitung halaman bersama, jadi total proses bisa lebih besar dari pemakaian riil. CPU proses yang mulai dan selesai di antara dua sampel tidak terhitung.

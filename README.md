# Shikigami

Shikigami (式神) adalah roh pelayan yang dipanggil penyihir; di sini, tiap sesi agent adalah roh yang kamu panggil dan perintah. Go module: `github.com/NooBeeID/shikigami`. Sebelumnya bernama "aiterm" (working title).

Aplikasi desktop macOS untuk menjalankan banyak sesi AI agent (Claude Code, Codex, atau shell biasa) dalam terminal, dikelompokkan per **workspace** yang berisi beberapa project. Dibuat ringan: tanpa Electron, tanpa polling.

Terdiri dari tiga biner:

- `shikigamid`: daemon Go. Mengelola workspace, sesi PTY, file, status sesi, dan mention antar sesi. Berjalan terpisah dari UI, jadi sesi tetap hidup walau window ditutup.
- `shikigami`: aplikasi Wails (WKWebView, bukan Chromium) dengan frontend Svelte + xterm.js. Menyalakan daemon otomatis bila belum berjalan.
- `shikigamictl`: CLI debug untuk daemon.

Status: sembilan tiket pertama (fase 0–3 di spec) sudah ter-merge dan build lulus. Belum ada pengujian dengan agent sungguhan untuk deteksi status dari hooks dan mention antar agent; lihat [Keterbatasan](#keterbatasan-yang-diketahui).

## Fitur

- **Workspace**: satu workspace berisi banyak project. Daftar sesi milik workspace, bukan project, jadi tidak berubah saat berpindah project.
- **Sesi terminal**: banyak terminal per workspace (xterm.js), tiap sesi punya project (working directory) dan provider sendiri: `claude`, `codex`, atau `shell`. Scrollback 256 KiB per sesi dikirim ulang saat UI tersambung kembali.
- **Baca dan tulis file**: tree project (dimuat per folder), tab viewer, dan editor teks polos dengan simpan Cmd+S. `.txt` dan `.md` tampil dengan markdown view; jenis lain sebagai teks. File biner ditolak. Ada peringatan bila file berubah di disk saat tab terbuka.
- **Status sesi**: berjalan / menunggu / selesai / idle, berbasis event hooks provider (bukan polling), dengan notifikasi di UI.
- **Mention antar sesi**: dari user lewat UI (`@nama-sesi`, kirim dengan Cmd/Ctrl+Enter), dan dari agent lewat server MCP lokal (`list_sessions`, `send_message`, `read_output`). Pesan masuk antrean dan dikirim saat sesi target idle. Mode pengiriman dari agent: `auto`, `confirm_agent` (default), `user_only`.
- **Monitor resource**: CPU dan memori total proses Shikigami tampil di bilah atas; klik untuk rincian per proses: daemon, app (termasuk WebKit), dan tiap sesi. Diukur tiap 5 detik, hanya saat jendela terlihat.
- **Grimoire**: knowledge internal per project, dibangun dari isi project dan tampil sebagai buku dan chapter di item rail Grimoire (icon buku). Bila belum pernah dibangun, panel menampilkan tombol Generate Grimoire; bisa juga lewat `shikigamictl grimoire build`. Knowledge di-inject ke sesi dengan ukuran token terukur, di-refresh inkremental dengan penanda chapter yang usang (stale), dan bisa memakai LLM. Disimpan di data dir Shikigami, bukan di repo project.

Belum ada: penataan project otomatis (fase 5 di spec), syntax highlighting.

## Prasyarat

- macOS (Apple Silicon diuji)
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

Tidak ada unit test; satu-satunya guard adalah build yang lulus.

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

### Daemon dan CLI saja

```
build/bin/shikigamid                 # atau: make run-daemon
build/bin/shikigamictl ping          # mencetak pong
build/bin/shikigamictl info
build/bin/shikigamictl help
```

Perintah `shikigamictl`: `fs`, `info`, `mention`, `ping`, `provider`, `remote`, `session`, `status`, `workspace`. Flag `--socket <path>` mengganti socket default. Contoh: `shikigamictl session new`, `shikigamictl session list`, `shikigamictl workspace list`.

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

- Hanya macOS; Windows dan Linux belum.
- Belum diuji dengan agent sungguhan: deteksi status dari hooks (skema hooks Claude Code diasumsikan dari dokumentasi) serta antrean dan deteksi idle untuk mention.
- Mention dari agent lewat MCP hanya tersambung untuk sesi `claude`; provider `codex` dan `shell` belum menerjemahkan konfigurasi MCP.
- Token MCP terikat ke sesi pada request pertama, bukan saat peluncuran.
- Daemon yang menggantung bisa menahan startup app (ping tanpa timeout di klien IPC).
- Target UI "di bawah 200 MB dengan 6 sesi" belum terukur; estimasi 189–212 MB (lihat laporan spike). Ukur ulang dengan banyak tab.
- Tampilan UI belum diverifikasi secara visual oleh pengembang otomatis; coba langsung di window.
- Monitor resource memakai API privat macOS (`responsibility_get_pid_responsible_for_pid`, dicari lewat dlsym) untuk menghitung proses WebKit milik app; bila simbol itu hilang, WebKit tidak dihitung (baris App jadi lebih kecil). RSS menghitung halaman bersama, jadi total proses bisa lebih besar dari pemakaian riil. CPU proses yang mulai dan selesai di antara dua sampel tidak terhitung.

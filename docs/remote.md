# Remote (SSH)

Jalankan Claude dan agen AI di server atau komputer lain, sementara Shikigami di laptop hanya menjadi tampilan dan orkestratornya. File proyek, `node_modules`, build, git, dan proses agen semuanya ada di server, jadi disk laptop tidak terpakai.

## Cara kerja

```
Laptop                                         Server
┌──────────────────┐   ssh (key, terenkripsi)  ┌─────────────────────────────┐
│ Shikigami GUI    │ ───────────────────────►  │ sshd                        │
│  └ Bridge        │   stdin/stdout            │  └ shikigamid proxy         │
│     └ ipc.Client │ ◄───────────────────────► │      └─ unix socket ─► shikigamid
└──────────────────┘                           │            ├ sesi claude/codex/shell (PTY)
                                               │            ├ workspace, file, git
                                               │            └ hook status Claude
                                               └─────────────────────────────┘
```

- GUI memanggil `ssh <host> shikigamid proxy`. `proxy` menyambungkan stdin/stdout ke socket daemon di server (dan menyalakan daemon bila belum hidup). Protokol IPC yang sama dengan koneksi lokal berjalan di atasnya.
- **Tidak ada port yang dibuka oleh Shikigami.** Satu-satunya pintu masuk adalah SSH dengan public key (`BatchMode`, tanpa password).
- Daemon di server berjalan terlepas dari koneksi SSH. Bila laptop ditutup atau jaringan putus, agen tetap berjalan. Saat tersambung lagi, Shikigami attach ke sesi yang sama dan memutar ulang scrollback.
- GUI bekerja pada **satu host sekaligus**: Local atau satu server. Berpindah host memuat ulang UI dari daemon tujuan (workspace dan sesi milik daemon masing-masing).

## Persiapan di server (sekali)

1. SSH server aktif.
   - Linux: `sshd`. macOS: System Settings → General → Sharing → Remote Login.
   - Windows: fitur *OpenSSH Server*
     ```powershell
     Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0
     Set-Service sshd -StartupType Automatic; Start-Service sshd
     ```
     Bila akun server administrator, kunci publik ditaruh di `C:\ProgramData\ssh\administrators_authorized_keys`.
2. Daftarkan public key laptop di server, lalu pastikan `ssh user@host` masuk **tanpa password**:
   ```bash
   ssh-keygen -t ed25519                 # bila belum punya key
   ssh-copy-id user@host                 # atau tambahkan isi ~/.ssh/id_ed25519.pub ke authorized_keys
   ```
   Key bersandi perlu `ssh-agent`, karena Shikigami tidak bisa menanyakan passphrase.
3. Login `claude` (dan provider lain) sekali langsung di server.
4. Server komputer rumah: matikan sleep. Server dibalik NAT/beda jaringan: pasang [Tailscale](https://tailscale.com) di kedua mesin dan pakai alamat Tailscale server. Tidak perlu port forward atau server publik sendiri.

## Memasang dari GUI

Settings → **Remote (SSH)** → isi nama, alamat (`user@host` atau alias dari `~/.ssh/config`), port dan path key bila perlu → **Pasang & simpan**. Shikigami:

1. mendeteksi OS/arsitektur server (`uname`, atau `cmd` untuk Windows),
2. menyalin `shikigamid` dan `shikigamictl` ke `~/.shikigami/bin` (Windows: `%USERPROFILE%\.shikigami\bin`) bila hash-nya berbeda,
3. memverifikasi koneksi ke daemon.

Lalu pilih host di chip pojok kanan atas topbar (atau tombol **Connect** di halaman Remote). **Open Folder** menampilkan pemilih folder milik server.

Dari CLI:

```bash
shikigamictl remote add rumah me@100.64.0.5 -i ~/.ssh/id_ed25519
shikigamictl remote list
shikigamictl remote test rumah
shikigamictl remote install rumah --force     # perbarui daemon di server
shikigamictl remote restart rumah             # hentikan daemon di server (sesi ikut berhenti)
shikigamictl remote rm rumah
```

`shikigamictl` di server dipasang karena hook status Claude memanggilnya.

## Biner untuk server

Installer mencari biner untuk OS/arsitektur server di: `--bin-dir`, lalu `<folder aplikasi>/remote/<os>-<arch>/` (macOS: `Contents/Resources/remote/`), lalu folder aplikasi bila OS/arsitektur server sama dengan mesin ini.

- Paket rilis Windows menyertakan `remote/{linux-amd64,linux-arm64,darwin-arm64,darwin-amd64}`.
- Membuat sendiri: `make build-remote` (macOS/Linux) atau `scripts\build-remote.ps1` (Windows) → `build/remote/<os>-<arch>/`. Target lain lewat `TARGETS="linux/amd64"`.

## Perilaku koneksi

- Koneksi putus (jaringan hilang, laptop tidur): banner "Terputus dari …" muncul dan Shikigami mencoba menyambung ulang (jeda 2 → 30 detik). Begitu tersambung, UI dimuat ulang dan workspace yang sedang dibuka dibuka kembali; klik sesi di sidebar untuk attach ulang terminal (scrollback diputar ulang).
- Galat SSH diterjemahkan: key belum terdaftar, host tidak ditemukan, server tidak terjangkau, kunci host berubah, daemon belum terpasang.
- Kunci host server baru diterima otomatis pada koneksi pertama (`StrictHostKeyChecking=accept-new`); bila berubah, koneksi ditolak.

## Batasan

- Satu host aktif per jendela; belum ada tab lokal dan remote berdampingan.
- Drag & drop file dari laptop ke terminal tidak tersedia saat bekerja di server (path lokal tidak ada di sana).
- Memperbarui daemon di server Linux/macOS tidak menghentikan daemon yang sedang berjalan; jalankan `shikigamictl remote restart <nama>` untuk memakai versi baru (sesi ikut berhenti). Di server Windows, daemon lama dihentikan otomatis karena exe-nya terkunci.
- Server Windows: shell default SSH boleh `cmd` maupun PowerShell; jalur ini diuji dengan server SSH tiruan di Windows, belum dengan OpenSSH Server asli.
- Server Linux: data daemon mengikuti `internal/paths` (saat ini `~/Library/Application Support/shikigami`, perilaku bawaan non-Windows).
- Sinkronisasi atau salinan file antara laptop dan server tidak ada; itu bukan tujuan fitur ini.
- Variabel `SHIKIGAMI_SSH` (biner ssh) dan `SHIKIGAMI_SSH_OPTS` (opsi tambahan) tersedia untuk diagnostik.

## Pengujian

`go test ./internal/remote/` menjalankan alur nyata: biner `ssh` sistem → server SSH mini (`internal/remote/sshtest`, login public key) → `shikigamid proxy` → daemon; mencakup install, hash-skip, panggilan IPC, reconnect, dan restart. Server SSH uji juga bisa dijalankan manual (`internal/remote/sshtest/cmd/sshtestd`).

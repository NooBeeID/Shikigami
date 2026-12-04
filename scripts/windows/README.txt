Shikigami untuk Windows
=======================

Pasang:
  1. Ekstrak zip ini.
  2. Klik dua kali install.cmd (atau jalankan install.ps1 di PowerShell).
  3. Buka "Shikigami" dari Start Menu.

Instalasi per-pengguna (tanpa admin) di %LOCALAPPDATA%\Programs\Shikigami.
shikigamictl ditambahkan ke PATH pengguna (buka terminal baru).

Portabel: jalankan shikigami.exe langsung dari folder ini. Ketiga exe harus
satu folder; aplikasi menyalakan daemon shikigamid.exe otomatis.

Remote (SSH): jalankan Claude/agen di server lain, Shikigami hanya sebagai tampilan.
Buka Settings > Remote (SSH). Folder remote\ berisi biner server (linux/mac) untuk dipasang.

Hapus: Settings > Apps > Shikigami, atau uninstall.cmd di folder instalasi.
Data pengguna di %LOCALAPPDATA%\shikigami tidak ikut dihapus.

Prasyarat: Windows 10 1809+ / Windows 11 (ConPTY) dan WebView2 Runtime
(sudah ada di Windows 11).

Catatan: biner belum ditandatangani, jadi Windows SmartScreen bisa menampilkan
peringatan. Pilih "More info" lalu "Run anyway".

Pintasan: Ctrl+Shift+T sesi baru, Ctrl+Shift+D split, Ctrl+Shift+K palette,
Ctrl+Shift+B sidebar, Ctrl+Shift+O buka folder, Ctrl+=/-/0 zoom.

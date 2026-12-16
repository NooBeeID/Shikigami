---
id: internal-browser-ticket-03-browser-allowlist
title: Browser allowlist host + halaman pengaturan
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 3
depends_on: [internal-browser-ticket-02-browser-tab]
---
# Browser allowlist host + halaman pengaturan

## Tujuan
Proxy browser internal (tiket 01) hanya meneruskan permintaan ke `localhost`, `127.0.0.1`, dan `[::1]`. Epic ini membuat daftar host tambahan yang bisa diatur pengguna (mis. `staging.internal`, `192.168.1.20`) tanpa membuat proxy menjadi open proxy. Daftar disimpan permanen di data dir daemon, dikelola lewat RPC `browser.allowlist.get/set`, dan diedit dari halaman "Browser" di Settings. Karena respons dari host non-lokal dilepas dari header keamanannya (`X-Frame-Options`, CSP `frame-ancestors`), halaman Settings wajib memberi peringatan yang jelas sebelum host ditambahkan (bagian "Keamanan" spec).

## Hasil yang bisa dijalankan
Di atas tiket 01 (proxy + tab dasar) dan 02 (navigasi, persistensi, penangguhan):
- Buka Settings: ada halaman baru "Browser". Isinya daftar host yang diizinkan. Tiga host bawaan (`localhost`, `127.0.0.1`, `[::1]`) tampil bertanda "bawaan" dan tidak punya tombol hapus.
- Ketik host (mis. `staging.example.test` atau `192.168.1.20:8080`) lalu "Tambah": muncul peringatan bahwa respons host itu dilepas dari header keamanannya dan harus dikonfirmasi (Izinkan / Batal) sebelum tersimpan. Setelah dikonfirmasi host muncul di daftar.
- Input tidak valid (berisi skema `http://`, path, wildcard luas seperti `*` atau `*.com`, spasi, kosong) ditolak dengan pesan galat di bawah input dan tidak disimpan.
- Hapus host pengguna dengan tombol hapus; hilang dari daftar.
- Setelah menambah host, buka tab browser ke `http://<host-itu>/` (lewat address bar tab dari tiket 02): proxy meneruskan ke host tersebut alih-alih menampilkan halaman galat "host belum diizinkan". Setelah host dihapus, halaman galat itu kembali muncul.
- Restart daemon/aplikasi: daftar tetap ada (file di data dir).
- `go build ./...` dan build frontend lulus; aplikasi jalan.

## Batasan
In scope:
- Implementasi `browserproxy.Allowlist` persisten (default + host pengguna) dan penyimpanannya di data dir daemon.
- Normalisasi dan validasi host.
- RPC `browser.allowlist.get` dan `browser.allowlist.set`.
- Pemasangan implementasi ke `Server` proxy lewat `wire_browser_allowlist.go` menggantikan `DefaultAllowlist` tanpa mengubah handler proxy.
- Halaman Settings "Browser" (daftar, tambah, hapus, peringatan keamanan) dan klien IPC-nya.
- Fungsi `openBrowserSettings(prefillHost?)` yang membuka halaman itu, serta listener pesan agar tombol "Izinkan host ini" pada halaman galat proxy bisa membukanya.

Out of scope:
- Allowlist per-workspace. Keputusan untuk pertanyaan terbuka spec: allowlist **global** dulu; per-workspace dicatat sebagai pekerjaan lanjutan.
- Mengubah handler proxy, halaman galat proxy, atau `wire_browser.go` selain yang disebut eksplisit di Wiring (itu milik tiket 01).
- Mengubah `frontend/src/modules/browser/` (milik tiket 01/02).
- Wildcard host, CIDR, atau aturan per-port yang canggih. Host boleh membawa port opsional (`host:port`) sebagai bagian entri literal saja.
- Mode web (`shikigamid --web`).
- Unit test / vitest.

## Kontrak
Disediakan epic ini.

Go (paket `internal/browserproxy`, file baru):
```go
// Allowlist persisten; memenuhi interface browserproxy.Allowlist milik tiket 01.
type AllowlistStore struct { /* mu sync.RWMutex; path string; user []string */ }

func OpenAllowlistStore(path string) (*AllowlistStore, error)  // baca file; tidak ada/rusak => daftar pengguna kosong (log peringatan bila rusak, pola appconfig)
func AllowlistPath(dataDir string) string                      // filepath.Join(dataDir, "browser-allowlist.json")
func (s *AllowlistStore) Allowed(host string) bool             // true bila host (dinormalisasi) ada di default atau daftar pengguna; aman dipanggil konkuren
func (s *AllowlistStore) Hosts() []string                      // default dulu, lalu pengguna terurut; tanpa duplikat
func (s *AllowlistStore) SetUserHosts(hosts []string) error    // validasi + normalisasi + tulis atomik (tulis file sementara lalu rename); gagal => state lama tidak berubah

func NormalizeHost(raw string) (string, error)                 // lihat aturan di bawah
func RegisterAllowlistIPC(srv *ipc.Server, store *AllowlistStore)
```
Format file `browser-allowlist.json`: `{"hosts":["staging.example.test","192.168.1.20:8080"]}` (hanya host pengguna; host bawaan tidak ditulis).

Aturan `NormalizeHost`:
- trim spasi, ubah ke huruf kecil.
- tolak string kosong, mengandung `://`, `/`, `?`, `#`, `@`, spasi, atau `*`.
- bentuk yang diterima: nama host (huruf/angka/`-`/`.`), IPv4, IPv6 dalam kurung (`[::1]`), masing-masing boleh diikuti `:<port>` (1-65535). Buang titik di akhir nama host.
- label tunggal tanpa titik (mis. `devbox`) diterima; tolak label kosong (`a..b`), label diawali/diakhiri `-`, dan panjang total > 253.
- host bawaan (`localhost`, `127.0.0.1`, `[::1]`, dengan atau tanpa port) tidak disimpan di daftar pengguna; `SetUserHosts` membuang mereka secara diam-diam.
- cocok secara literal setelah normalisasi (tanpa suffix/wildcard match). Format yang dipakai `Allowed(host)` harus sama dengan format `host` yang diteruskan handler proxy tiket 01 (nama host, plus `:port` bila ada di URL); builder membaca implementasi `DefaultAllowlist` dan pemanggilnya di tiket 01 untuk menyamakan format sebelum mengimplementasikan.

RPC (didaftarkan lewat `RegisterAllowlistIPC` pada `ipc.Server`, bentuk sama dengan modul lain, mis. `agents.RegisterIPC`):
- `browser.allowlist.get {}` -> `{hosts: string[]}`. `hosts` berisi semua host efektif (default + pengguna) dalam urutan `Hosts()`. UI membedakan bawaan dari pengguna dengan konstanta daftar bawaan yang sama (diduplikasi di `client.ts`: `['localhost','127.0.0.1','[::1]']`).
- `browser.allowlist.set {hosts: string[]}` -> `{}`. `hosts` boleh berisi default (diabaikan) dan host pengguna. Seluruh daftar pengguna diganti (semantik replace). Satu entri tidak valid => galat dengan pesan yang menyebut entri itu, tidak ada perubahan tersimpan.

Frontend (`frontend/src/modules/settings/browser/`):
```ts
// client.ts
export const DEFAULT_HOSTS: readonly string[];
export function getAllowlist(): Promise<{ hosts: string[] }>;     // call('browser.allowlist.get')
export function setAllowlist(hosts: string[]): Promise<void>;     // call('browser.allowlist.set', { hosts })
export function validateHostInput(raw: string): { ok: true; host: string } | { ok: false; error: string }; // cermin aturan NormalizeHost agar galat muncul sebelum RPC

// index.ts
export function openBrowserSettings(prefillHost?: string): void;  // openSettings('browser') + set prefill
```
Halaman terdaftar: `registerSettingsPage({ id: 'browser', title: 'Browser', order: 18, component: BrowserSettingsPage })`.

Dipakai epic ini (dari tiket lain):
- `browserproxy.Allowlist` (`Allowed(host string) bool`) dan `DefaultAllowlist` dari tiket 01.
- Titik ekstensi tiket 01 di daemon: layanan `browser.server` (`*browserproxy.Server`) yang disediakan `wire_browser.go` lewat `d.Provide`, dan cara menukar allowlist-nya (lihat Wiring).
- `registerSettingsPage` / `openSettings(pageId)` dari `modules/settings`, dan `call` dari `lib/ipc`.
- `openBrowserTab(url)` dari modul browser (tiket 01/02): hanya dipakai bila diperlukan tombol "Buka di tab browser" opsional; tidak wajib.

Pesan dari halaman galat proxy (dikirim oleh halaman milik tiket 01, bila ada): `{src:'shikigami-browser', type:'allow-host', host:string}`. Epic ini hanya menerimanya (lihat fitur `allowlist-settings-ui`); bila halaman galat tidak mengirimnya, listener tidak aktif dan tidak ada yang rusak.

## Fitur

### allowlist-daemon: Allowlist persisten dan RPC get/set
Deskripsi:
Menggabungkan host default (tidak bisa dihapus) dengan host pengguna yang disimpan di `<dataDir>/browser-allowlist.json`, mengikuti pola `internal/appconfig` (mutex, baca toleran terhadap file rusak, tulis atomik). `AllowlistStore` memenuhi `browserproxy.Allowlist`. `RegisterAllowlistIPC` mendaftarkan `browser.allowlist.get` dan `browser.allowlist.set` dengan normalisasi dan validasi per entri, dedup, urut stabil. Perubahan lewat `set` berlaku segera untuk permintaan proxy berikutnya (tanpa restart) karena `Allowed` membaca state dalam memori di bawah `RWMutex`. Pesan galat dalam bahasa Indonesia.

Acceptance criteria:
- [ ] `AllowlistStore` memenuhi interface `browserproxy.Allowlist` (dibuktikan oleh kompilasi, mis. `var _ Allowlist = (*AllowlistStore)(nil)`).
- [ ] Tiga host bawaan selalu `Allowed == true` dan selalu muncul di `get`, apa pun isi file atau argumen `set`.
- [ ] `NormalizeHost` menolak: kosong, `http://x`, `x/path`, `*`, `*.com`, `a b`, `a..b`, port 0 atau > 65535; menerima: `Staging.Example.test` (jadi huruf kecil), `192.168.1.20:8080`, `[::1]:3000`, `devbox`.
- [ ] `set` dengan satu entri tidak valid mengembalikan galat dan file/state tidak berubah.
- [ ] `set` lalu `get` mengembalikan daftar yang sama (default dulu, lalu pengguna terurut, tanpa duplikat); restart daemon mempertahankannya.
- [ ] File JSON rusak atau tidak ada tidak membuat daemon gagal start; daftar pengguna dianggap kosong.
- [ ] Tulis atomik (file sementara + rename) sehingga crash di tengah tulis tidak merusak file lama.
- [ ] Setelah `set`, permintaan proxy ke host baru lolos allowlist tanpa restart (setelah Wiring).
- [ ] `go build ./...` lulus.

ownedPaths:
- `internal/browserproxy/allowlist_store.go`
- `internal/browserproxy/allowlist_ipc.go`
- `cmd/shikigamid/wire_browser_allowlist.go`

Paralel: fitur ini bisa dikerjakan paralel dengan `allowlist-settings-ui` karena kontrak RPC di atas sudah tetap. Penyambungan ke proxy di `wire_browser_allowlist.go` termasuk langkah Wiring.

### allowlist-settings-ui: Halaman Settings Browser untuk mengelola allowlist
Deskripsi:
Halaman "Browser" di Settings, mengikuti pola `frontend/src/modules/settings/agents/` (`index.ts` mendaftarkan halaman, `client.ts` membungkus `call`). `BrowserSettingsPage.svelte` memuat daftar lewat `getAllowlist()` saat dibuka, menampilkan host bawaan (label "bawaan", tanpa hapus) dan host pengguna (dengan tombol hapus), serta satu input + tombol "Tambah". Saat "Tambah" untuk host non-lokal: `validateHostInput` dijalankan lebih dulu (galat tampil di bawah input); bila valid, tampil kotak konfirmasi inline/dialog dengan peringatan yang jelas, mis. "Respons dari host ini akan dilepas dari header keamanannya (X-Frame-Options, CSP frame-ancestors) agar bisa tampil di tab browser. Tambahkan hanya host yang kamu percaya." dengan tombol Izinkan / Batal. Hanya setelah Izinkan, daftar baru dikirim lewat `setAllowlist` (semua host pengguna + yang baru). Hapus langsung memanggil `setAllowlist` tanpa host itu (tanpa peringatan). Galat RPC ditampilkan di halaman dan daftar tidak berubah. Ada satu catatan statis di halaman: allowlist berlaku global untuk semua workspace.

Penerimaan permintaan dari halaman galat proxy: `index.ts` mengekspor `openBrowserSettings(prefillHost?)` yang memanggil `openSettings('browser')` dan menyimpan `prefillHost` pada store kecil (`pendingHost`) yang dibaca dan dikosongkan oleh halaman (mengisi input, fokus; TIDAK menambah otomatis, pengguna tetap melewati validasi dan peringatan). `index.ts` juga memasang satu listener `window.addEventListener('message', ...)` yang memproses pesan `{src:'shikigami-browser', type:'allow-host', host}` hanya bila `event.origin` cocok `^http://127\.0\.0\.1:\d+$` dan `host` lolos `validateHostInput`; lainnya diabaikan diam-diam. (Verifikasi `sessionId` penuh adalah tugas modul browser; di sini aksinya hanya membuka halaman dengan prefill sehingga risikonya rendah.)

Acceptance criteria:
- [ ] Halaman "Browser" muncul di Settings dengan urutan `order: 18` (di antara Agent 15 / Launch Preset 17 dan MCP 20).
- [ ] Host bawaan tampil bertanda "bawaan" dan tanpa tombol hapus; host pengguna punya tombol hapus.
- [ ] Menambah host valid menampilkan peringatan keamanan dan baru tersimpan setelah Izinkan; Batal tidak menyimpan apa pun.
- [ ] Input `http://x`, `x/y`, `*`, `*.com`, kosong, atau berspasi menampilkan galat dan tidak memanggil RPC.
- [ ] Hapus host memanggil `browser.allowlist.set` tanpa host itu dan daftar diperbarui; galat RPC tampil dan daftar tidak berubah.
- [ ] Menutup dan membuka ulang Settings menampilkan daftar terbaru dari daemon.
- [ ] `openBrowserSettings('staging.test')` membuka Settings di halaman Browser dengan input terisi `staging.test` (belum ditambahkan).
- [ ] Pesan `allow-host` dari origin selain `http://127.0.0.1:<port>` atau dengan host tidak valid diabaikan.
- [ ] Semua teks UI berbahasa Indonesia; identifier dalam bahasa Inggris.
- [ ] Build frontend lulus.

ownedPaths:
- `frontend/src/modules/settings/browser/BrowserSettingsPage.svelte`
- `frontend/src/modules/settings/browser/index.ts`
- `frontend/src/modules/settings/browser/client.ts`

Paralel: bisa dikerjakan paralel dengan `allowlist-daemon` (hanya bergantung pada kontrak RPC; selama daemon belum ada, `call` akan gagal dan halaman menampilkan galat dengan baik, jadi jangan menganggap RPC selalu sukses).

## Path yang dimiliki
Hanya path berikut yang boleh disentuh epic ini:
- `internal/browserproxy/allowlist_store.go`
- `internal/browserproxy/allowlist_ipc.go`
- `cmd/shikigamid/wire_browser_allowlist.go`
- `frontend/src/modules/settings/browser/` (`BrowserSettingsPage.svelte`, `index.ts`, `client.ts`, dan file pendukung kecil di folder ini bila perlu)

Tambahan minimal pada file bersama (disebut eksplisit di Wiring): `frontend/src/modules/settings/index.ts` (satu baris import) dan, hanya bila titik ekstensi belum ada, `cmd/shikigamid/wire_browser.go` / `internal/browserproxy/` (lihat Wiring langkah 2).

## Wiring
Langkah penutup tiket ini; setelahnya hasil terlihat dan jalan tanpa bergantung tiket 04-06.

1. **Daemon: modul allowlist.** Di `cmd/shikigamid/wire_browser_allowlist.go`, daftarkan modul dengan pola `wire_docker.go`/`wire_agents.go`:
   - `RegisterModule("browser-allowlist", func(srv *ipc.Server, d *Deps) { ... })`.
   - Buka store: `browserproxy.OpenAllowlistStore(browserproxy.AllowlistPath(d.DataDir))`; bila galat, log lewat `d.Logger` dan lanjut dengan store kosong (jangan gagalkan daemon).
   - `browserproxy.RegisterAllowlistIPC(srv, store)` dan `d.Provide("browser.allowlist", store)`.
   - `d.OnReady(func(){ ... })`: `d.Lookup("browser.server")`, type-assert ke `*browserproxy.Server`, lalu pasang store sebagai allowlist-nya (mis. `server.SetAllowlist(store)`). Bila layanan tidak ada atau assert gagal, log peringatan seperti `wire_activity.go` dan lanjut (RPC tetap terdaftar). Urutan init antar modul tidak dijamin, itu sebabnya pemasangan dilakukan di `OnReady`.
2. **Titik ekstensi tiket 01.** Builder memeriksa `wire_browser.go` dan `internal/browserproxy/server.go` (milik tiket 01):
   - Bila sudah ada `d.Provide("browser.server", srv)` dan cara mengganti allowlist (setter, atau `Allowlist` field di `Server`/opsi yang dibaca per permintaan), pakai itu tanpa mengubah file tiket 01.
   - Bila belum ada, tambahkan penambahan minimal dan sebut di laporan: satu baris `d.Provide("browser.server", server)` di `wire_browser.go` dan setter `SetAllowlist(Allowlist)` (dengan `sync.RWMutex` atau `atomic.Value`) pada `Server`. Jangan menyentuh handler, validasi Host/Origin, atau penulisan ulang respons. Handler tetap memanggil `Allowlist.Allowed(host)` seperti sekarang, hanya implementasinya yang ditukar.
3. **Frontend: daftarkan halaman.** Di `frontend/src/modules/settings/index.ts` tambahkan satu baris `import './browser';` di samping `import './agents';` (modul `settings/browser/index.ts` memanggil `registerSettingsPage` sendiri; jangan mengubah `pages.ts`). Pastikan juga `openBrowserSettings` dan listener pesan `allow-host` aktif dengan hanya mengimpor modul itu.
4. **Halaman galat proxy.** Tombol "Izinkan host ini" ada di halaman galat milik tiket 01 (tidak diubah di sini). Bila halaman itu sudah mengirim `{src:'shikigami-browser', type:'allow-host', host}`, epic ini cukup siap menerimanya (listener di langkah 3). Bila halaman galat memakai tautan/pesan lain, catat bentuknya di laporan sebagai tindak lanjut; jangan mengubah file tiket 01/02.
5. **Cek manual:** jalankan aplikasi, buka Settings > Browser, tambah host milik mesin lokal selain `localhost` (mis. IP LAN dev server), buka tab browser ke host itu dan pastikan termuat; hapus host dan pastikan halaman galat "host belum diizinkan" kembali.

## Guard
Cukup build berhasil, tanpa unit test:
- `go build ./...` dari root repo.
- Build frontend (`npm run build` di `frontend/`).

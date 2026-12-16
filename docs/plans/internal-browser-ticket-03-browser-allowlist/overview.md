# Overview: internal-browser-ticket-03-browser-allowlist

Tiket: `docs/tickets/internal-browser-ticket-03-browser-allowlist.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

Dokumen ini adalah desain BERSAMA. Plan per fitur hanya membaca overview ini dan tiket.

## 1. Ringkasan epic dan urutan eksekusi

Tiket 01 (sudah merge) menyediakan proxy Go (`internal/browserproxy`) dengan `DefaultAllowlist` (hanya loopback); tiket 02 menyempurnakan tab browser. Epic ini menambah daftar host tambahan yang bisa diatur pengguna: `AllowlistStore` persisten di `<dataDir>/browser-allowlist.json`, RPC `browser.allowlist.get/set`, dan halaman Settings "Browser" dengan peringatan keamanan sebelum host ditambahkan. Allowlist GLOBAL (bukan per-workspace; per-workspace = pekerjaan lanjutan).

Urutan eksekusi:

1. Foundation `allowlist-foundation` (kecil, Go): titik ekstensi di tiket 01 agar store bisa dipasang ke proxy tanpa mengubah handler (`Server.SetAllowlist` + `d.Provide("browser.server", ...)`). Plan: `00-foundation.md`. Harus selesai dengan `go build ./...` lulus sebelum fitur paralel.
2. Fitur paralel (ownedPaths tidak beririsan): `allowlist-daemon` (Go) dan `allowlist-settings-ui` (frontend).
3. Wiring (satu agen): satu baris import di `frontend/src/modules/settings/index.ts`, verifikasi sambungan daemon, build guard penuh.

### Keadaan kode yang ada (diverifikasi)

- `internal/browserproxy/allowlist.go`: `type Allowlist interface{ Allowed(host string) bool }`, `DefaultAllowlist` (struct kosong; `Allowed` membandingkan `hostnameOf(host)` dengan `localhost`, `127.0.0.1`, `::1`, mengabaikan port), dan helper `hostnameOf(host)` (lowercase, buang port dan kurung IPv6). Jangan diubah.
- `internal/browserproxy/server.go`: `Server{ al Allowlist; ... }`, `NewServer(al)`, method privat `allowlist() Allowlist { return s.al }` yang dipanggil `handler.go` (`h.s.allowlist().Allowed(host)`) pada SETIAP permintaan. Belum ada setter dan field `al` dibaca tanpa kunci.
- Format `host` yang diteruskan handler: hasil `parseHostSegment` (`session.go`) = segmen URL proxy tanpa penanda `https~`, yaitu `host` atau `host:port` apa adanya dari URL target (belum tentu huruf kecil; IPv6 berbentuk `[::1]:3000`). Skema tidak ikut.
- `cmd/shikigamid/wire_browser.go` (tiket 01): `RegisterModule("browser", ...)` memanggil `browserproxy.RegisterIPC(srv, browserproxy.NewServer(browserproxy.DefaultAllowlist{}))`. Belum ada `d.Provide("browser.server", ...)`.
- `cmd/shikigamid/modules.go`: `Deps{DataDir, SocketPath, Logger *slog.Logger, ...}`, `d.Provide(name, v)` (PANIC bila nama sudah ada), `d.Lookup(name)`, `d.OnReady(fn)`. Pola OnReady + log peringatan bila layanan tidak ada: `wire_activity.go`.
- Pola store persisten: `internal/appconfig/appconfig.go` (mutex, file tidak ada = default, JSON rusak = `log.Printf` lalu pakai default). Galat IPC: `ipc.Errorf(ipc.ErrInvalidParams, "...")` / `ipc.ErrInternal`; pola registrasi: `internal/browserproxy/ipc.go` (`srv.Register(name, func(ctx, params json.RawMessage) (any, error))`, galat parse params -> `ErrInvalidParams`, hasil kosong `struct{}{}`).
- Frontend: `modules/settings/index.ts` mendaftarkan halaman dan memiliki `import './agents';`; `modules/settings/agents/{index.ts,client.ts,AgentsPage.svelte}` adalah pola (index mendaftarkan lewat `registerSettingsPage` dari `../pages`; client memakai `call` dari `../../../lib/ipc`). `modules/settings/store.ts`: `openSettings(pageId?)` hanya mengganti halaman bila id terdaftar, `settingsOpen`, `activePage`. Halaman yang sudah ada: connectors 10, agents 15, presets 17, mcp 20, about 90.

## 2. Kontrak bersama

Bahasa: teks UI, pesan galat, dan komentar Indonesia; identifier Inggris.

### 2.1 Go (paket `internal/browserproxy`, package `browserproxy`)

File baru milik `allowlist-daemon`:

```go
// allowlist_store.go
type AllowlistStore struct { mu sync.RWMutex; path string; user []string }
var _ Allowlist = (*AllowlistStore)(nil)

func AllowlistPath(dataDir string) string                      // filepath.Join(dataDir, "browser-allowlist.json")
func OpenAllowlistStore(path string) (*AllowlistStore, error)  // tidak ada/rusak => daftar pengguna kosong (log peringatan bila rusak); galat hanya untuk kegagalan baca non-NotExist yang tak terpulihkan
func (s *AllowlistStore) Allowed(host string) bool
func (s *AllowlistStore) Hosts() []string                      // default dulu (urutan tetap), lalu pengguna terurut; tanpa duplikat
func (s *AllowlistStore) SetUserHosts(hosts []string) error    // validasi+normalisasi+dedup+urut, tulis atomik; gagal => state lama utuh
func NormalizeHost(raw string) (string, error)

// allowlist_ipc.go
func RegisterAllowlistIPC(srv *ipc.Server, store *AllowlistStore)
```

Konstanta/konvensi internal (boleh dibuat pada file store, nama bebas selama privat): daftar bawaan `["localhost", "127.0.0.1", "[::1]"]`.

Format file: `{"hosts":["staging.example.test","192.168.1.20:8080"]}` (hanya host pengguna, urut, tanpa bawaan).

Semantik pencocokan `Allowed(host)` (MENYAMAKAN dengan tiket 01):
- Host bawaan (loopback, port apa pun): `DefaultAllowlist{}.Allowed(host)` dipakai langsung agar perilaku tiket 01 tetap persis (hostname saja, port diabaikan). Jangan menduplikasi `hostnameOf`.
- Host pengguna: `NormalizeHost(host)`; bila galat -> `false`; selain itu cocok LITERAL terhadap entri pengguna yang sudah ternormalisasi (map/slice di bawah `RLock`). Entri tanpa port (`staging.test`) hanya cocok dengan `staging.test` tanpa port; entri `192.168.1.20:8080` hanya cocok `192.168.1.20:8080`. Tanpa suffix, wildcard, atau CIDR.

`NormalizeHost` (aturan tiket, ringkas): trim spasi + huruf kecil; tolak kosong, `://`, `/`, `?`, `#`, `@`, spasi/whitespace, `*`; terima nama host (huruf/angka/`-`/`.`), IPv4, IPv6 dalam kurung (`[::1]`), masing-masing boleh `:<port>` (1-65535, desimal murni); buang titik akhir nama host; label tunggal (`devbox`) diterima; tolak label kosong (`a..b`), label diawali/diakhiri `-`, total panjang nama host > 253. Mengembalikan bentuk kanonik `host` atau `host:port` (IPv6 tetap berkurung). Pesan galat Indonesia dan menyebut entri mentah.

`SetUserHosts`: normalisasi tiap entri (galat pertama dikembalikan dengan menyebut entri; tidak ada perubahan), buang entri yang hostname-nya bawaan (`DefaultAllowlist{}.Allowed` true; diam-diam), dedup, urut leksikografis, tulis atomik (`os.CreateTemp` di direktori yang sama -> tulis -> `Sync`/`Close` -> `os.Rename`; `os.MkdirAll` direktori induk lebih dulu), baru lalu ganti state memori di bawah `Lock`. Bila tulis gagal state memori tidak berubah.

Tambahan foundation pada file milik tiket 01 (bagian 4): `func (s *Server) SetAllowlist(al Allowlist)` di `server.go` (nil -> `DefaultAllowlist{}`), dan `d.Provide("browser.server", server)` di `wire_browser.go`.

### 2.2 RPC (didaftarkan `RegisterAllowlistIPC`)

- `browser.allowlist.get` params `{}` (params boleh kosong/`null`/`{}`) -> `{"hosts": string[]}`; `hosts` = `store.Hosts()` (tidak pernah `null`; slice kosong bila perlu).
- `browser.allowlist.set` params `{"hosts": string[]}` -> `{}` (`struct{}{}`). Semantik REPLACE seluruh daftar pengguna; default dalam input diabaikan. Parse gagal / `hosts` bukan array -> `ipc.ErrInvalidParams` ("params tidak valid: butuh {\"hosts\": string[]}"). Entri tidak valid -> `ipc.ErrInvalidParams` dengan pesan yang menyebut entri. Galat tulis file -> `ipc.ErrInternal`.

### 2.3 Frontend (`frontend/src/modules/settings/browser/`)

```ts
// client.ts
export const DEFAULT_HOSTS: readonly string[];                       // ['localhost','127.0.0.1','[::1]']
export function getAllowlist(): Promise<{ hosts: string[] }>;        // call('browser.allowlist.get')
export function setAllowlist(hosts: string[]): Promise<void>;        // call('browser.allowlist.set', { hosts })
export function validateHostInput(raw: string): { ok: true; host: string } | { ok: false; error: string };
// index.ts
export function openBrowserSettings(prefillHost?: string): void;     // set pendingHost lalu openSettings('browser')
```

- `validateHostInput` mencerminkan aturan `NormalizeHost` (bagian 2.1) dan mengembalikan `host` ternormalisasi (huruf kecil, titik akhir dibuang); `error` berbahasa Indonesia. Pastikan `http://x`, `x/y`, `*`, `*.com`, kosong, berspasi, `a..b`, port 0 atau > 65535 ditolak; `Staging.Example.test`, `192.168.1.20:8080`, `[::1]:3000`, `devbox` diterima.
- Store kecil `pendingHost` (writable string | null) berada di `index.ts` ATAU file pendukung kecil di folder `settings/browser/` (mis. `store.ts`); halaman membaca dan mengosongkannya, mengisi input, memfokuskannya, TIDAK menambah otomatis. `BrowserSettingsPage.svelte` tidak boleh mengimpor `index.ts` (hindari siklus): taruh `pendingHost` di `store.ts` yang diimpor kedua pihak.
- `index.ts` mendaftarkan: `registerSettingsPage({ id: 'browser', title: 'Browser', order: 18, component: BrowserSettingsPage })` (import dari `../pages`), dan memasang SATU listener `window.addEventListener('message', ...)` (guard `typeof window !== 'undefined'`, pasang sekali) untuk `{src:'shikigami-browser', type:'allow-host', host}`: diproses hanya bila `event.origin` cocok `^http://127\.0\.0\.1:\d+$`, `src`/`type` cocok, `host` string dan lolos `validateHostInput`; lainnya diabaikan diam-diam. Aksinya: `openBrowserSettings(<host ternormalisasi>)`.
- Semua panggilan RPC bisa gagal; halaman menampilkan galat dan tidak mengubah daftar lokal.

### 2.4 Konvensi

- Go: stdlib saja (tanpa dependensi baru); komentar Indonesia; galat Indonesia.
- Svelte 5 (runes, `$props`), TypeScript ketat; gaya mengikuti `settings/agents/AgentsPage.svelte` dan variabel CSS yang dipakai di sana (`--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent`, `--danger`).
- Tanpa dependensi baru, tanpa unit test.

## 3. Daftar fitur

### allowlist-daemon
- Scope: `AllowlistStore` persisten (default + pengguna, RWMutex, baca toleran file rusak, tulis atomik), `NormalizeHost`, `AllowlistPath`, RPC `browser.allowlist.get/set` (`RegisterAllowlistIPC`), dan modul daemon `browser-allowlist` di `wire_browser_allowlist.go` (buka store dengan fallback kosong bila galat, daftarkan IPC, `d.Provide("browser.allowlist", store)`, `d.OnReady` memasang store lewat `Lookup("browser.server")` + `SetAllowlist`, log peringatan bila tidak tersedia). Memenuhi semua acceptance criteria fitur ini pada tiket.
- ownedPaths: `internal/browserproxy/allowlist_store.go`, `internal/browserproxy/allowlist_ipc.go`, `cmd/shikigamid/wire_browser_allowlist.go`.

### allowlist-settings-ui
- Scope: halaman Settings "Browser" (`BrowserSettingsPage.svelte`): daftar bawaan (label "bawaan", tanpa hapus) dan pengguna (tombol hapus), input + "Tambah" dengan `validateHostInput` (galat di bawah input, tanpa RPC), konfirmasi peringatan keamanan inline/dialog (Izinkan/Batal) sebelum `setAllowlist`, hapus langsung tanpa peringatan, galat RPC ditampilkan dan daftar tidak berubah, muat ulang daftar saat halaman dibuka, catatan statis "berlaku global untuk semua workspace"; `client.ts`; `index.ts` (registrasi halaman order 18, `openBrowserSettings`, `pendingHost`, listener pesan `allow-host` terverifikasi); file pendukung kecil `store.ts` di folder yang sama.
- ownedPaths: `frontend/src/modules/settings/browser/BrowserSettingsPage.svelte`, `frontend/src/modules/settings/browser/index.ts`, `frontend/src/modules/settings/browser/client.ts` (plus file pendukung kecil di `frontend/src/modules/settings/browser/`, mis. `store.ts`).

(`allowlist-foundation` bukan fitur paralel; lihat bagian 4.)

## 4. Foundation

Ada (`hasFoundation=true`): `allowlist-foundation`. Plan: `docs/plans/internal-browser-ticket-03-browser-allowlist/00-foundation.md`. Isi (perubahan minimal pada file tiket 01, disebut eksplisit oleh tiket Wiring langkah 2 karena titik ekstensi belum ada):
- `internal/browserproxy/server.go`: `SetAllowlist(Allowlist)` + akses `al` aman konkuren (`sync.RWMutex`; `allowlist()` membaca di bawah `RLock`). Handler, validasi Host/Origin, dan penulisan ulang respons TIDAK disentuh.
- `cmd/shikigamid/wire_browser.go`: simpan server dalam variabel dan `d.Provide("browser.server", server)`.

Syarat selesai: `go build ./...` lulus; `browserproxy.Server` punya `SetAllowlist`; `Lookup("browser.server")` mengembalikan `*browserproxy.Server`. Frontend tidak butuh foundation (tidak ada berkas bersama baru).

## 5. Wiring checklist

Dikerjakan satu agen setelah kedua fitur selesai:

1. Daemon: pastikan `cmd/shikigamid/wire_browser_allowlist.go` ada, mendaftarkan `RegisterModule("browser-allowlist", ...)`, memanggil `OpenAllowlistStore(AllowlistPath(d.DataDir))` (galat -> log lewat `d.Logger` + lanjut dengan store kosong, daemon tidak gagal), `RegisterAllowlistIPC(srv, store)`, `d.Provide("browser.allowlist", store)`, dan di `d.OnReady` memasang `store` ke `*browserproxy.Server` hasil `d.Lookup("browser.server")` lewat `SetAllowlist`; log peringatan bila layanan/assert gagal. Nama modul "browser-allowlist" tidak bentrok dengan modul lain.
2. Pastikan `wire_browser.go` memanggil `d.Provide("browser.server", ...)` TEPAT SEKALI (dari foundation) dan `SetAllowlist` ada di `server.go`; tidak ada perubahan lain pada handler/ipc/rewrite/errorpage.
3. Frontend: di `frontend/src/modules/settings/index.ts` tambahkan satu baris `import './browser';` di samping `import './agents';`. Jangan mengubah `pages.ts` atau `store.ts` settings. Pastikan `settings/browser/index.ts` memanggil `registerSettingsPage` (id `browser`, order 18) dan memasang listener `allow-host` hanya dengan diimpor.
4. Halaman galat proxy (tiket 01, `internal/browserproxy/errorpage.go`): periksa apakah tombol "Izinkan host ini" mengirim `{src:'shikigami-browser', type:'allow-host', host}`. Bila ya, selesai; bila tidak/berbeda, catat bentuknya sebagai tindak lanjut di laporan. Jangan mengubah file tiket 01/02 untuk ini.
5. Konsistensi lintas fitur: nama RPC (`browser.allowlist.get/set`), bentuk `{hosts: string[]}`, dan daftar bawaan `['localhost','127.0.0.1','[::1]']` sama di Go dan `client.ts`; aturan `validateHostInput` selaras `NormalizeHost`.
6. Jalankan seluruh build guard (bagian 6). Verifikasi manual (`deferredManual` bila app tak bisa dijalankan): Settings > Browser tampil; tambah host non-loopback -> peringatan -> Izinkan -> muncul; buka tab browser ke host itu -> termuat; hapus host -> halaman galat "host belum diizinkan" kembali; restart daemon -> daftar tetap; input tidak valid ditolak tanpa RPC.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` dari root repo.
- `cd frontend && npm run build`; `npm run check` (svelte-check) informatif: tidak boleh menambah galat baru pada file milik epic ini.

## 7. Aturan paralel

- Tiap agen hanya menyentuh ownedPaths fiturnya (bagian 3). Jangan menyentuh path fitur lain maupun file wiring (`frontend/src/modules/settings/index.ts`, `pages.ts`, `store.ts` settings).
- `allowlist-daemon` hanya mengerjakan Go dan hanya memakai `SetAllowlist`/`Provide("browser.server")` dari foundation; tidak mengedit `server.go`, `wire_browser.go`, `handler.go`, `allowlist.go`, atau file tiket 01 lain. Bila perlu perubahan di sana, catat di hasil (diselesaikan Wiring).
- `allowlist-settings-ui` hanya mengerjakan frontend di `frontend/src/modules/settings/browser/`; dilarang menyentuh `frontend/src/modules/browser/`, `modules/settings/agents/`, `lib/ipc`, dan `internal/`/`cmd/`.
- Hanya memakai kontrak bagian 2 persis; jangan mengubah signature/nama RPC.
- Tanpa dependensi baru, tanpa unit test. Pastikan build bagian milik sendiri lulus (`go build ./...` untuk daemon, `cd frontend && npm run build` untuk UI).

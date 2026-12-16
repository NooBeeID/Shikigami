# Plan: Allowlist persisten dan RPC get/set

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-03-browser-allowlist.md` (`internal-browser-ticket-03-browser-allowlist`)
- Fitur: `allowlist-daemon` (Go saja)
- ownedPaths:
  - `internal/browserproxy/allowlist_store.go`
  - `internal/browserproxy/allowlist_ipc.go`
  - `cmd/shikigamid/wire_browser_allowlist.go`
- Depends on foundation: YA (`allowlist-foundation`, lihat `00-foundation.md`). Foundation menyediakan `(*browserproxy.Server).SetAllowlist(Allowlist)` dan `d.Provide("browser.server", server)` di `wire_browser.go`. Fitur ini mengasumsikan keduanya sudah ada saat dikerjakan.
- Rujukan: `overview.md` bagian 2.1 (kontrak Go), 2.2 (RPC), 2.4 (konvensi), 7 (aturan paralel).

## Tujuan

Menyediakan allowlist host yang persisten dan dapat diubah saat runtime: `AllowlistStore` (host bawaan loopback + host pengguna di `<dataDir>/browser-allowlist.json`), RPC `browser.allowlist.get` dan `browser.allowlist.set`, dan modul daemon `browser-allowlist` yang memasang store ke proxy browser sehingga perubahan berlaku pada permintaan berikutnya tanpa restart. Stdlib saja, komentar dan pesan galat berbahasa Indonesia, identifier berbahasa Inggris, tanpa unit test.

## Path yang dimiliki

HANYA tiga file ini yang boleh dibuat/disentuh:

- `internal/browserproxy/allowlist_store.go` (baru)
- `internal/browserproxy/allowlist_ipc.go` (baru)
- `cmd/shikigamid/wire_browser_allowlist.go` (baru)

Dilarang menyentuh: `internal/browserproxy/server.go`, `handler.go`, `allowlist.go`, `ipc.go`, file tiket 01/02 lain, `cmd/shikigamid/wire_browser.go`, `modules.go`, apa pun di `frontend/`, dan path fitur `allowlist-settings-ui`. Bila perlu perubahan di file terlarang, catat di laporan hasil (diselesaikan langkah Wiring); jangan edit.

## Kontrak

Disediakan (persis seperti `overview.md` 2.1 dan 2.2):

```go
// allowlist_store.go, package browserproxy
type AllowlistStore struct { mu sync.RWMutex; path string; user []string }
var _ Allowlist = (*AllowlistStore)(nil)

func AllowlistPath(dataDir string) string
func OpenAllowlistStore(path string) (*AllowlistStore, error)
func (s *AllowlistStore) Allowed(host string) bool
func (s *AllowlistStore) Hosts() []string
func (s *AllowlistStore) SetUserHosts(hosts []string) error
func NormalizeHost(raw string) (string, error)

// allowlist_ipc.go, package browserproxy
func RegisterAllowlistIPC(srv *ipc.Server, store *AllowlistStore)
```

RPC:
- `browser.allowlist.get` params kosong/`null`/`{}` -> `{"hosts": string[]}` (selalu array, tidak pernah `null`).
- `browser.allowlist.set` params `{"hosts": string[]}` -> `struct{}{}`; semantik REPLACE daftar pengguna.
- Galat: params gagal parse atau `hosts` bukan array/hilang -> `ipc.ErrInvalidParams` dengan pesan `params tidak valid: butuh {"hosts": string[]}`; entri tidak valid -> `ipc.ErrInvalidParams` dengan pesan yang menyebut entri mentah; galat tulis file -> `ipc.ErrInternal`.

Format file: `{"hosts":["staging.example.test","192.168.1.20:8080"]}` (hanya host pengguna, terurut, tanpa bawaan).

Dipakai (sudah ada, jangan diubah):
- `Allowlist`, `DefaultAllowlist{}`, `hostnameOf` dari `internal/browserproxy/allowlist.go` (hanya dipanggil; `hostnameOf` boleh dipakai karena satu paket, jangan menduplikasinya).
- `ipc.Server.Register`, `ipc.Errorf`, `ipc.ErrInvalidParams`, `ipc.ErrInternal` (pola di `internal/browserproxy/ipc.go`).
- `RegisterModule`, `Deps` (`DataDir`, `Logger *slog.Logger`, `Provide`, `Lookup`, `OnReady`) dari `cmd/shikigamid/modules.go`; pola OnReady di `cmd/shikigamid/wire_activity.go`.
- Dari foundation: `(*browserproxy.Server).SetAllowlist(Allowlist)` dan layanan `browser.server` bertipe `*browserproxy.Server`.

## Langkah

### 0. Persiapan
- Baca `internal/browserproxy/allowlist.go`, `internal/browserproxy/ipc.go`, `cmd/shikigamid/wire_activity.go`, `cmd/shikigamid/modules.go`, dan `internal/appconfig/appconfig.go` (pola baca toleran).
- Verifikasi foundation: `grep -rn "SetAllowlist\|browser.server" internal cmd` harus menunjukkan setter di `server.go` dan `Provide("browser.server"` di `wire_browser.go`. Bila belum ada, hentikan dan laporkan (jangan menambahkannya sendiri).
- Pastikan nama modul `browser-allowlist` dan layanan `browser.allowlist` belum dipakai: `grep -rn "browser-allowlist\|browser.allowlist" cmd internal`.

### 1. `internal/browserproxy/allowlist_store.go`

Package `browserproxy`. Impor: `encoding/json`, `errors`, `fmt`, `io/fs`, `log`, `net`, `os`, `path/filepath`, `sort`, `strconv`, `strings`, `sync`. (Log peringatan file rusak memakai `log.Printf` seperti `appconfig`; store tidak punya akses `slog`.)

Isi:

1. Konstanta/var privat:
   - `const allowlistFileName = "browser-allowlist.json"`
   - `var defaultHosts = []string{"localhost", "127.0.0.1", "[::1]"}` (urutan tetap).
   - `type allowlistFile struct { Hosts []string \`json:"hosts"\` }`.
2. `type AllowlistStore struct { mu sync.RWMutex; path string; user []string }` dan `var _ Allowlist = (*AllowlistStore)(nil)`.
3. `func AllowlistPath(dataDir string) string` -> `filepath.Join(dataDir, allowlistFileName)`.
4. `func NormalizeHost(raw string) (string, error)`. Aturan (urutan pengecekan):
   - `s := strings.ToLower(strings.TrimSpace(raw))`.
   - Galat bila `s == ""`: `fmt.Errorf("host kosong")`.
   - Galat bila `s` mengandung `://`, `/`, `?`, `#`, `@`, `*`, atau karakter whitespace apa pun (pakai `strings.ContainsAny(s, "/?#@*")`, `strings.Contains(s, "://")`, dan loop `unicode.IsSpace`; tambahkan impor `unicode`). Pesan menyebut entri mentah, mis. `fmt.Errorf("host %q tidak valid: tidak boleh memuat skema, path, wildcard, atau spasi", raw)`.
   - Pisah host dan port:
     - Bila `s` diawali `[`: cari `]`; bila tidak ada -> galat. Isi di dalam kurung harus `net.ParseIP(inner) != nil` dan mengandung `:` (IPv6), selain itu galat. Sisa setelah `]` harus kosong atau `:<port>`; selain itu galat. Hasil host = `"[" + inner + "]"`.
     - Selain itu: bila `strings.Count(s, ":") > 1` -> galat (IPv6 tanpa kurung ditolak, minta berkurung). Bila tepat satu `:` -> bagian sebelum = host, sesudah = port. Tanpa `:` -> hanya host.
   - Port (bila ada): wajib desimal murni (semua karakter `'0'..'9'`, tidak kosong), `strconv.Atoi` lalu rentang 1..65535; selain itu galat `port %q tidak valid (1-65535)` dengan menyebut entri mentah.
   - Nama host (bukan IPv6): `strings.TrimSuffix(host, ".")` (buang SATU titik akhir). Tolak kosong, panjang > 253. Bila seluruhnya terdiri dari digit dan titik dan memiliki 4 bagian, wajib `net.ParseIP(host) != nil` (IPv4 valid) atau galat. Selain itu validasi per label (split `.`): label tidak boleh kosong (`a..b`), tidak boleh diawali/diakhiri `-`, hanya `a-z`, `0-9`, `-`. Label tunggal (`devbox`) diterima. (Panjang label > 63 boleh ikut ditolak; tidak diwajibkan.)
   - Kembalikan `host` atau `host:port` kanonik (IPv6 tetap berkurung, mis. `[::1]:3000`).
   - Semua pesan galat Indonesia dan menyebut entri mentah (`%q` dari `raw`).
5. `func OpenAllowlistStore(path string) (*AllowlistStore, error)`:
   - `s := &AllowlistStore{path: path}`; `data, err := os.ReadFile(path)`.
   - `errors.Is(err, fs.ErrNotExist)` -> kembalikan `s` kosong, nil.
   - Galat baca lain: kembalikan `s` kosong (tidak nil) DAN `fmt.Errorf("gagal membaca allowlist browser %s: %w", path, err)`. Pemanggil (wiring) memakai store kosong itu bila galat.
   - `json.Unmarshal` gagal -> `log.Printf("browserproxy: allowlist rusak (%s): %v; memakai daftar kosong", path, err)`; kembalikan `s` kosong, nil.
   - Sukses: untuk tiap entri `NormalizeHost`; entri tidak valid dan entri bawaan (`DefaultAllowlist{}.Allowed(n)`) dibuang diam-diam (boleh `log.Printf` untuk yang tidak valid); dedup dan urutkan (`sort.Strings`); simpan ke `s.user` (selalu slice non-nil, `[]string{}` bila kosong).
6. `func (s *AllowlistStore) Allowed(host string) bool`:
   - `if (DefaultAllowlist{}).Allowed(host) { return true }` (bawaan: hostname saja, port diabaikan; persis tiket 01).
   - `n, err := NormalizeHost(host)`; `err != nil` -> `false`.
   - `RLock`; cari `n` secara literal di `s.user` (boleh `sort.SearchStrings` karena terurut, atau loop linear). Cocok -> true. Tanpa suffix/wildcard/CIDR.
7. `func (s *AllowlistStore) Hosts() []string`: `RLock`; hasil baru = salinan `defaultHosts` lalu `s.user` (tanpa duplikat; user sudah tidak memuat bawaan). Selalu slice baru non-nil.
8. `func (s *AllowlistStore) SetUserHosts(hosts []string) error`:
   - Normalisasi tiap entri; galat pertama dikembalikan apa adanya (pesan sudah menyebut entri) dan TIDAK ada perubahan state/file.
   - Buang entri yang `DefaultAllowlist{}.Allowed(n)` true (diam-diam), dedup (map), urutkan leksikografis -> `next` (non-nil).
   - Serialisasi `allowlistFile{Hosts: next}` dengan `json.MarshalIndent` (dua spasi) + newline akhir.
   - Tulis atomik lewat helper privat `writeFileAtomic(path string, data []byte) error`: `os.MkdirAll(filepath.Dir(path), 0o755)`, `os.CreateTemp(dir, "browser-allowlist-*.tmp")`, tulis, `Sync`, `Close`, `os.Rename(tmp, path)`; pada galat apa pun hapus file sementara (`os.Remove`) dan kembalikan galat berbungkus Indonesia (`fmt.Errorf("gagal menyimpan allowlist browser: %w", err)`). Di Windows `os.Rename` menimpa file yang ada; tidak perlu penanganan khusus.
   - Hanya bila tulis sukses: `s.mu.Lock(); s.user = next; s.mu.Unlock()`. Serialisasi tulis antar pemanggil SetUserHosts: ambil `Lock` penuh selama normalisasi-tulis-ganti (mutex yang sama) agar dua `set` konkuren tidak saling menimpa; `Allowed`/`Hosts` memakai `RLock` sehingga cukup cepat. (Boleh dipegang `Lock` sepanjang fungsi; tulis file sekali per `set` itu murah.)

### 2. `internal/browserproxy/allowlist_ipc.go`

Package `browserproxy`. Impor: `context`, `encoding/json`, `errors`, `github.com/NooBeeID/shikigami/internal/ipc`.

```go
type allowlistGetResult struct { Hosts []string `json:"hosts"` }
type allowlistSetParams struct { Hosts *[]string `json:"hosts"` }

func RegisterAllowlistIPC(srv *ipc.Server, store *AllowlistStore)
```

- `browser.allowlist.get`: abaikan params sepenuhnya (kosong/`null`/`{}` semua valid). Kembalikan `allowlistGetResult{Hosts: store.Hosts()}`.
- `browser.allowlist.set`: bila `len(params) == 0` atau `json.Unmarshal` gagal atau `p.Hosts == nil` (field hilang / `null`) -> `ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"hosts\": string[]}")`. (Pointer ke slice dipakai agar `hosts` hilang dapat dibedakan dari `[]`; `[]` valid = kosongkan daftar pengguna.) Lalu `store.SetUserHosts(*p.Hosts)`:
  - galat validasi -> `ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())`;
  - galat tulis file -> `ipc.Errorf(ipc.ErrInternal, "%s", err.Error())`.
  Untuk membedakan, definisikan di `allowlist_store.go` tipe galat privat (mis. `type invalidHostError struct{ msg string }` dengan `Error()`), dikembalikan oleh `NormalizeHost`; di IPC pakai `errors.As(err, &invalidHostError{})`. Galat bukan jenis itu = ErrInternal.
  Sukses -> `struct{}{}`.
- Jangan mendaftarkan method lain. Jangan mengubah/menambah tanda tangan di luar kontrak.

### 3. `cmd/shikigamid/wire_browser_allowlist.go`

Package `main`. Impor: `github.com/NooBeeID/shikigami/internal/browserproxy`, `github.com/NooBeeID/shikigami/internal/ipc`.

```go
func init() {
    RegisterModule("browser-allowlist", func(srv *ipc.Server, d *Deps) {
        store, err := browserproxy.OpenAllowlistStore(browserproxy.AllowlistPath(d.DataDir))
        if err != nil {
            if d.Logger != nil { d.Logger.Warn("browser-allowlist: gagal membuka allowlist, memakai daftar kosong", "err", err) }
        }
        // OpenAllowlistStore selalu mengembalikan store non-nil (kosong bila galat).
        browserproxy.RegisterAllowlistIPC(srv, store)
        d.Provide("browser.allowlist", store)
        d.OnReady(func() {
            v, ok := d.Lookup("browser.server")
            server, ok2 := v.(*browserproxy.Server)
            if !ok || !ok2 {
                if d.Logger != nil { d.Logger.Warn("browser-allowlist: browser.server tidak tersedia; allowlist tidak terpasang ke proxy") }
                return
            }
            server.SetAllowlist(store)
        })
    })
}
```

Catatan: `OpenAllowlistStore` (langkah 1) wajib mengembalikan store non-nil yang valid walau galat, jadi tidak perlu cabang `store == nil`. Daemon tidak boleh gagal start karena allowlist. `d.Provide` hanya dipanggil sekali (panic bila duplikat). Jangan memanggil `d.Provide("browser.server", ...)` di sini (milik foundation).

### 4. Verifikasi
- `gofmt -l internal/browserproxy cmd/shikigamid` tidak menampilkan file milik fitur ini.
- `go vet ./internal/browserproxy ./cmd/shikigamid`.
- `go build ./...` dari root repo harus lulus.
- Tinjau sendiri secara baca: `NormalizeHost` menolak kosong, `http://x`, `x/path`, `*`, `*.com`, `a b`, `a..b`, port `0` dan `65536`; menerima `Staging.Example.test` (-> `staging.example.test`), `192.168.1.20:8080`, `[::1]:3000`, `devbox`, `host.` (-> `host`).

## Perubahan

Dibuat (baru):
- `internal/browserproxy/allowlist_store.go`
- `internal/browserproxy/allowlist_ipc.go`
- `cmd/shikigamid/wire_browser_allowlist.go`

Tidak ada file yang diubah.

## Wiring

Yang diekspos untuk disambungkan langkah Wiring (JANGAN disambungkan sendiri di luar tiga file di atas):
- Modul daemon `browser-allowlist` terdaftar otomatis lewat `init()` + `RegisterModule` (tidak butuh edit `modules.go`).
- Layanan `browser.allowlist` (`*browserproxy.AllowlistStore`) via `d.Provide`.
- RPC `browser.allowlist.get` dan `browser.allowlist.set` via `RegisterAllowlistIPC`.
- Pemasangan ke proxy dilakukan di `d.OnReady` lewat `Lookup("browser.server")` + `SetAllowlist(store)`; ini bergantung pada foundation (`Provide("browser.server")` TEPAT SEKALI di `wire_browser.go` dan `SetAllowlist` di `server.go`). Langkah Wiring memverifikasi sambungan ini dan nama `browser-allowlist` tidak bentrok.
- Bila fitur ini menemukan kebutuhan perubahan di file tiket 01/02, catat di laporan, jangan edit.

## Selesai bila

- Ketiga file ada, hanya ketiganya yang berubah (`git status` menunjukkan hanya path ownedPaths ini dari fitur ini).
- `var _ Allowlist = (*AllowlistStore)(nil)` ada dan kompilasi lulus.
- Tiga host bawaan selalu `Allowed == true` dan selalu ada di `Hosts()` (urutan `localhost`, `127.0.0.1`, `[::1]`, lalu pengguna terurut tanpa duplikat), apa pun isi file atau argumen `SetUserHosts`.
- `NormalizeHost` memenuhi aturan di Langkah 1; `SetUserHosts` dengan satu entri tidak valid mengembalikan galat Indonesia yang menyebut entri dan tidak mengubah state maupun file; tulis atomik (temp file + rename).
- File tidak ada atau JSON rusak tidak menggagalkan `OpenAllowlistStore`/start daemon (daftar pengguna kosong); galat baca non-NotExist tetap menghasilkan store kosong yang dapat dipakai wiring.
- RPC `browser.allowlist.get/set` sesuai kontrak (get tidak pernah `null`; set REPLACE; kode galat sesuai).
- Modul `browser-allowlist` mengikuti pola di Langkah 3 (fallback kosong, IPC, Provide, OnReady dengan log peringatan).
- Guard: `go build ./...` dari root repo lulus (tanpa unit test).

# Plan: Foundation: tipe, Server lifecycle, Session store, interface Allowlist

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-01-browser-proxy.md` (id `internal-browser-ticket-01-browser-proxy`)
- Fitur: `proxy-foundation`
- ownedPaths:
  - `internal/browserproxy/types.go`
  - `internal/browserproxy/session.go`
  - `internal/browserproxy/allowlist.go`
  - `internal/browserproxy/server.go`
  - `internal/browserproxy/handler.go` (hanya STUB awal)
- Depends on foundation: tidak (fitur ini ADALAH foundation; lihat `00-foundation.md`)

## Tujuan

Membuat dasar paket Go `internal/browserproxy` (package `browserproxy`, module `github.com/NooBeeID/shikigami`): konstanta dan galat sentinel, session store aman-konkurensi, pembentuk/parser URL proxy dengan penanda `https~`, interface `Allowlist` + `DefaultAllowlist`, dan `Server` dengan listener loopback malas. Fitur paralel (`proxy-handler`, `browser-rpc-wiring`) memakai simbol ini persis seperti overview bagian 2.1, jadi signature tidak boleh menyimpang. Tanpa dependensi baru (stdlib saja), tanpa unit test.

## Path yang dimiliki

HANYA file berikut yang boleh dibuat/diubah, semuanya di `internal/browserproxy/`:

- `types.go`, `session.go`, `allowlist.go`, `server.go`, `handler.go` (stub)

Jangan menyentuh: `rewrite.go`, `ws.go`, `helper.js`, `errorpage.go`, `ipc.go`, `cmd/shikigamid/*` (termasuk `wire_browser.go`, `modules.go`, `main.go`), `go.mod`, `frontend/*`, `overview.md`. Jangan membuat berkas lain di paket (mis. `doc.go`) agar tidak bentrok dengan fitur paralel.

## Kontrak

Disediakan (signature TEPAT, rujuk overview 2.1):

- `types.go`: `const MaxHTMLBytes = 10 << 20`, `PathPrefix = "/p/"`, `HTTPSMarker = "https~"`; `var ErrInvalidURL`, `ErrHostNotAllowed` (pesan: `"browserproxy: URL tidak valid"`, `"browserproxy: host belum diizinkan"`); `type Session struct{ ID string; Target *url.URL }`.
- `session.go`: `type sessionStore`; `newSessionStore() *sessionStore`; `(*sessionStore).add(s Session)`, `.get(id string) (Session, bool)`, `.remove(id string) (remaining int)`, `.len() int`; `newSessionID() (string, error)`; `hostSegment(u *url.URL) string`; `parseHostSegment(seg string) (scheme, host string, ok bool)`; `proxyURL(addr string, s Session) string`; `parseProxyPath(path string) (sessionID, hostSegment, rest string, ok bool)`.
- `allowlist.go`: `type Allowlist interface{ Allowed(host string) bool }`; `type DefaultAllowlist struct{}`; `func (DefaultAllowlist) Allowed(host string) bool`; helper privat `hostnameOf(host string) string`.
- `server.go`: `type Server`; `NewServer(al Allowlist) *Server`; `(*Server).Open(rawURL string) (Session, string, error)`; `(*Server).Close(sessionID string)`; `(*Server).Addr() string`; aksesor non-ekspor `(*Server).allowlist() Allowlist` dan `(*Server).lookupSession(id string) (Session, bool)`.
- `handler.go`: `func NewHandler(s *Server) http.Handler` (stub; ditimpa penuh oleh `proxy-handler`).

Dipakai: hanya stdlib (`crypto/rand`, `encoding/base64`, `errors`, `fmt`, `net`, `net/http`, `net/url`, `strings`, `sync`, `time`). Tidak ada simbol dari fitur lain selain `NewHandler` milik berkas `handler.go` yang kelak ditimpa.

## Langkah

1. `types.go`
   - Konstanta `MaxHTMLBytes`, `PathPrefix`, `HTTPSMarker` sesuai kontrak.
   - `ErrInvalidURL = errors.New("browserproxy: URL tidak valid")`, `ErrHostNotAllowed = errors.New("browserproxy: host belum diizinkan")`.
   - `Session{ID string; Target *url.URL}` dengan komentar: `ID` 32 byte acak base64url tanpa padding berfungsi sebagai token; `Target` = scheme + host[:port] + path (+ query).

2. `session.go`
   - `sessionStore{ mu sync.Mutex; m map[string]Session }`. `add` menimpa/menyimpan; `get` mengembalikan `(Session, bool)`; `remove(id)` menghapus bila ada lalu mengembalikan `len(m)` (sisa sesi, juga bila id tak dikenal); `len()`.
   - `newSessionID()`: `make([]byte, 32)`, `rand.Read` (galat dibungkus `fmt.Errorf("browserproxy: gagal membuat sessionId: %w", err)`), `base64.RawURLEncoding.EncodeToString` (43 karakter).
   - `hostSegment(u)`: `u.Host` bila `strings.EqualFold(u.Scheme, "https")` false; selain itu `HTTPSMarker + u.Host`. IPv6 tetap berkurung karena `u.Host` sudah demikian.
   - `parseHostSegment(seg)`: bila `strings.HasPrefix(seg, HTTPSMarker)` -> scheme `https`, host = sisa; selain itu scheme `http`, host = seg. `ok=false` bila host kosong.
   - `proxyURL(addr, s)`: `"http://" + addr + PathPrefix + s.ID + "/" + hostSegment(s.Target) + p` dengan `p = s.Target.EscapedPath()` (jadi `"/"` bila kosong) + `"?" + RawQuery` bila ada. Fragment dibuang. Contoh: `Open("http://localhost:5173/x?y=1")` -> `http://127.0.0.1:<port>/p/<id>/localhost:5173/x?y=1`.
   - `parseProxyPath(path)`: wajib `strings.HasPrefix(path, PathPrefix)`; `parts := strings.SplitN(strings.TrimPrefix(path, PathPrefix), "/", 3)`; butuh minimal id dan hostSegment non-kosong, kalau tidak `ok=false`. `rest = "/" + parts[2]` bila ada bagian ketiga, selain itu `"/"`. Catatan: parse hanya path, query ditangani pemanggil.

3. `allowlist.go`
   - Interface dan `DefaultAllowlist` sesuai kontrak, dengan komentar bahwa tiket 03 akan mengganti implementasi tanpa mengubah handler.
   - `hostnameOf(host)`: `strings.ToLower(strings.TrimSpace(host))`; bila `net.SplitHostPort` berhasil pakai host hasilnya (menangani `localhost:3000`, `[::1]:80`); selain itu (tanpa port, mis. `[::1]` atau `::1`) pakai nilai asli; terakhir `strings.TrimPrefix/TrimSuffix` untuk `[` dan `]`.
   - `Allowed`: `switch hostnameOf(host) { case "localhost", "127.0.0.1", "::1": true }`. Pencocokan persis; harus menolak `localhost.evil.com`, `127.0.0.1.nip.io`, `example.com`, dan string kosong.

4. `server.go`
   - `Server{ al Allowlist; sessions *sessionStore; mu sync.Mutex; ln net.Listener; hs *http.Server; addr string }`.
   - `NewServer(al)`: `al == nil` -> `DefaultAllowlist{}`; `sessions = newSessionStore()`.
   - `Open(rawURL)`:
     - `strings.TrimSpace`; kosong -> `fmt.Errorf("%w: URL kosong", ErrInvalidURL)`.
     - `url.Parse`; galat -> `fmt.Errorf("%w: %v", ErrInvalidURL, err)`.
     - Skema: `strings.ToLower(u.Scheme)` harus `http`/`https`, kalau tidak bungkus `ErrInvalidURL` (pesan menyebut hanya http/https didukung); set `u.Scheme` ke lowercase. `u.Hostname() == ""` -> ErrInvalidURL. `u.User != nil` -> ErrInvalidURL. Buang fragment: `u.Fragment = ""`, `u.RawFragment = ""`.
     - `id, err := newSessionID()`; `sess := Session{ID: id, Target: u}`.
     - Ambil `s.mu.Lock()`; `defer Unlock()`; bila `s.hs == nil` panggil `s.start()`; galat -> kembalikan tanpa menyimpan sesi. Lalu `s.sessions.add(sess)`; kembalikan `sess, proxyURL(s.addr, sess), nil`.
   - `start()` (dipanggil dengan `s.mu` terkunci; komentar menyatakannya): `net.Listen("tcp", "127.0.0.1:0")` (JANGAN `0.0.0.0`/`localhost`), galat dibungkus `%w`; `s.ln = ln`; `s.addr = ln.Addr().String()`; `hs := &http.Server{Handler: NewHandler(s), ReadHeaderTimeout: 15 * time.Second}`; `s.hs = hs`; `go func(){ _ = hs.Serve(ln) }()`. `NewHandler(s)` TIDAK boleh mengunci `s.mu` saat konstruksi (handler kelak membaca `s.Addr()` per-permintaan, bukan saat dibuat).
   - `Close(id)`: `s.mu.Lock()`; `remaining := s.sessions.remove(id)`; bila `remaining == 0 && s.hs != nil`: `_ = s.hs.Close()`, set `s.ln = nil`, `s.hs = nil`, `s.addr = ""`. ID tak dikenal tidak panik; bila masih ada sesi lain tidak menghentikan apa pun. Urutan kunci konsisten (`s.mu` lalu mutex store) agar tidak deadlock dan tidak ada balapan Close-terakhir vs Open-baru.
   - `Addr()`: kunci `s.mu`, kembalikan `s.addr`. PENTING: `Open`/`Close` memegang `s.mu`, jadi jangan memanggil `Addr()` dari dalam keduanya (non-reentrant); pakai `s.addr` langsung di sana.
   - `allowlist()`: kembalikan `s.al` (tidak berubah setelah konstruksi, tanpa kunci). `lookupSession(id)`: `s.sessions.get(id)` (tanpa `s.mu`, supaya handler yang berjalan tidak deadlock dengan `Close` yang sedang memegang `s.mu` sambil `hs.Close()`).

5. `handler.go` (STUB)
   - `package browserproxy`; impor `net/http`; `func NewHandler(s *Server) http.Handler { return http.NotFoundHandler() }` dengan komentar Indonesia bahwa berkas ini ditimpa seluruhnya oleh fitur `proxy-handler`. Parameter `s` tidak dipakai (Go mengizinkan parameter tak terpakai).

6. Guard: dari root repo jalankan `gofmt -l internal/browserproxy` (harus kosong; perbaiki dengan `gofmt -w` pada berkas sendiri), `go build ./internal/browserproxy/`, lalu `go build ./...`. Opsional: `go vet ./internal/browserproxy/`. Bila build gagal karena berkas fitur paralel (bukan milikmu), jangan edit berkas itu; pastikan build paket lulus dengan berkas milikmu.

## Perubahan

Dibuat (baru semua; `internal/browserproxy/` belum ada):
- `internal/browserproxy/types.go`
- `internal/browserproxy/session.go`
- `internal/browserproxy/allowlist.go`
- `internal/browserproxy/server.go`
- `internal/browserproxy/handler.go` (stub)

Tidak ada file lain yang diubah. `go.mod` tidak berubah.

## Wiring

Fitur ini hanya mengekspos untuk disambungkan nanti (JANGAN disambungkan di sini):
- `NewServer`, `Server.Open`, `Server.Close`, `Server.Addr`, `DefaultAllowlist{}` untuk `browser-rpc-wiring` (`ipc.go`, `cmd/shikigamid/wire_browser.go`).
- `Server.allowlist()`, `Server.lookupSession(id)`, `Server.Addr()`, `parseProxyPath`, `parseHostSegment`, `hostSegment`, `proxyURL`, konstanta `PathPrefix`/`HTTPSMarker`/`MaxHTMLBytes`, dan galat sentinel untuk `proxy-handler`.
- `server.go` sudah memanggil `NewHandler(s)`; wiring cukup memastikan `handler.go` final milik `proxy-handler` (bukan stub) dan `go build ./...` lulus.
- Bila `proxy-handler` membutuhkan perubahan `server.go` (mis. penutup koneksi WebSocket saat shutdown), catat sebagai kebutuhan Wiring; jangan diimplementasikan di sini.

## Selesai bila

- `go build ./...` lulus dan `gofmt -l internal/browserproxy` kosong (guard fitur ini: build path ini sukses; tanpa unit test).
- Semua signature milik foundation di overview 2.1 ada dan tepat.
- Secara kode (dibaca/dipikirkan, bukan unit test): `DefaultAllowlist` benar untuk `localhost`, `LOCALHOST:3000`, `127.0.0.1`, `[::1]`, `::1` dan menolak `example.com`, `localhost.evil.com`, `127.0.0.1.nip.io`.
- `Open` pada `ftp://...`, `javascript:...`, kosong, tanpa host, atau berisi userinfo mengembalikan galat yang memenuhi `errors.Is(err, ErrInvalidURL)`; `Open("http://localhost:5173/x?y=1")` menghasilkan ID 43 karakter dan `proxyUrl` memuat `/p/<id>/localhost:5173/x?y=1`.
- Listener hanya di `127.0.0.1:0`; `Addr()` kosong tanpa sesi; sesi terakhir `Close` menghentikan server dan `Open` berikutnya start ulang; `Close` ID tak dikenal tidak panik.

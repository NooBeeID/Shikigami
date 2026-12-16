# 00-foundation: proxy-foundation

Referensi: `overview.md` bagian 2.1 (signature tepat) dan tiket bagian "proxy-foundation". Hanya build, tanpa unit test.

Path yang dibuat (semua di `internal/browserproxy/`, package `browserproxy`): `types.go`, `session.go`, `allowlist.go`, `server.go`, `handler.go` (stub).

## Langkah

1. `types.go`
   - Konstanta `MaxHTMLBytes = 10 << 20`, `PathPrefix = "/p/"`, `HTTPSMarker = "https~"`.
   - Galat sentinel `ErrInvalidURL`, `ErrHostNotAllowed`.
   - Tipe `Session{ID string; Target *url.URL}`.

2. `session.go`
   - `sessionStore` (`sync.Mutex` + `map[string]Session`) dengan `add`, `get`, `remove` (mengembalikan sisa sesi), `len`.
   - `newSessionID()`: 32 byte `crypto/rand`, `base64.RawURLEncoding` (43 karakter).
   - `hostSegment(u)`: `u.Host` untuk http; `HTTPSMarker + u.Host` untuk https. Host IPv6 tetap berkurung (`[::1]:5173`).
   - `parseHostSegment(seg)`: kebalikan; awalan `https~` -> scheme `https`; selain itu `http`; kembalikan `ok=false` bila host kosong.
   - `proxyURL(addr, s)`: `"http://" + addr + "/p/" + s.ID + "/" + hostSegment(s.Target) + path` dengan path = `Target.EscapedPath()` (minimal `/`) ditambah `?RawQuery` bila ada; fragment dibuang. Contoh: `Open("http://localhost:5173/x?y=1")` -> `.../p/<id>/localhost:5173/x?y=1`.
   - `parseProxyPath(path)`: wajib awalan `/p/`; pisahkan `<id>/<hostSegment>/<rest>` dengan `strings.SplitN(..., "/", 3)`; `rest` dikembalikan dengan `/` awal (`"/"` bila kosong); `ok=false` bila id/hostSegment kosong.

3. `allowlist.go`
   - Interface `Allowlist`, `DefaultAllowlist`.
   - Helper privat `hostnameOf(host string) string`: lowercase, buang port (`net.SplitHostPort` bila ada port; tangani `[::1]`, `[::1]:80`, `::1` tanpa kurung), buang kurung.
   - `Allowed`: true bila hostname salah satu dari `localhost`, `127.0.0.1`, `::1`. Pencocokan harus persis (menolak `localhost.evil.com`, `127.0.0.1.nip.io`, `example.com`).

4. `server.go`
   - `Server` dengan field `al Allowlist`, `sessions *sessionStore`, `mu sync.Mutex`, `ln net.Listener`, `hs *http.Server`, `addr string`.
   - `NewServer(al)`: bila `al == nil` pakai `DefaultAllowlist{}`.
   - `Open(rawURL)`: `strings.TrimSpace`, `url.Parse`; tolak (bungkus `ErrInvalidURL` dengan `%w`) bila kosong, skema bukan http/https (case-insensitive; normalisasi ke lowercase), `Host`/`Hostname()` kosong, atau ada userinfo. Buat `Session` (ID baru, `Target` = hasil parse tanpa fragment), `start()` bila belum jalan, simpan sesi, kembalikan `Session`, `proxyURL(s.addr, sess)`. Bila `start` gagal, kembalikan galat dan jangan simpan sesi.
   - `start()` (di bawah `s.mu`): `net.Listen("tcp", "127.0.0.1:0")` (JANGAN `0.0.0.0`/`localhost`); `s.addr = ln.Addr().String()`; `s.hs = &http.Server{Handler: NewHandler(s), ReadHeaderTimeout: 15 * time.Second}`; `go hs.Serve(ln)`.
   - `Close(id)`: hapus sesi; bila sesi ID itu tidak ada, tidak panik dan tidak menghentikan apa pun; bila sisa sesi 0 dan server jalan, `hs.Close()`, kosongkan `ln/hs/addr`.
   - `Addr()`: `s.addr` di bawah `s.mu`.
   - Hati-hati deadlock: `Open` dan `Close` memegang `s.mu` selama operasi start/stop; store punya mutex sendiri. Kunci `s.mu` dipegang konsisten (Open: kunci -> start -> add; Close: kunci -> remove -> stop) agar tidak ada balapan antara Close sesi terakhir dan Open baru.
   - Aksesor `allowlist()` dan `lookupSession(id)`.

5. `handler.go` (STUB; akan ditimpa penuh oleh proxy-handler)
   - `func NewHandler(s *Server) http.Handler { return http.NotFoundHandler() }`. Beri komentar bahwa berkas ini ditimpa fitur proxy-handler.

6. Build guard: jalankan `go build ./...` dan `gofmt -l internal/browserproxy` (harus kosong). Perbaiki sampai lulus.

## Kriteria selesai
- `go build ./...` lulus.
- Semua signature di overview bagian 2.1 (milik foundation) ada dan tepat.
- `DefaultAllowlist` benar untuk `localhost`, `LOCALHOST:3000`, `127.0.0.1`, `[::1]`, `::1`; menolak `example.com`, `localhost.evil.com`, `127.0.0.1.nip.io`.
- `ftp://...`, `javascript:...`, kosong, tanpa host -> `errors.Is(err, ErrInvalidURL)`.
- Listener hanya di `127.0.0.1`; `Addr()` kosong tanpa sesi; `Close` ID tak dikenal tidak panik.

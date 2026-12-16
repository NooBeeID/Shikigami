# Plan: Wiring daemon: modul browser dan RPC browser.open/close

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-01-browser-proxy.md`
- Fitur: `browser-rpc-wiring`
- ownedPaths: `cmd/shikigamid/wire_browser.go`, `internal/browserproxy/ipc.go`
- Depends on foundation: ya (`proxy-foundation` harus sudah ada: `NewServer`, `DefaultAllowlist`, `Server.Open/Close`, `ErrInvalidURL`). Tidak bergantung pada `proxy-handler` (hanya `NewHandler` stub/final yang dipanggil `server.go`).

## Tujuan

Mendaftarkan modul daemon `browser` dan dua method RPC `browser.open` dan `browser.close` di atas `browserproxy.Server`, mengikuti pola `cmd/shikigamid/wire_docker.go`, dengan galat validasi dipetakan ke `ipc.ErrInvalidParams` berpesan Indonesia yang jelas.

## Path yang dimiliki

HANYA path ini yang boleh dibuat/diubah:

- `internal/browserproxy/ipc.go` (baru)
- `cmd/shikigamid/wire_browser.go` (baru)

Jangan menyentuh `modules.go`, `main.go`, `server.go`, `handler.go`, atau berkas lain di `internal/browserproxy/` maupun frontend. Jangan menambah hook ke `modules.go`. Jangan menambah dependensi di `go.mod`. Tanpa unit test.

## Kontrak

Dipakai (sudah ada; lihat overview bagian 2.1 dan 2.2):

- `internal/ipc`: `type Handler func(ctx context.Context, params json.RawMessage) (any, error)`; `(*ipc.Server).Register(method string, h Handler)` (panic bila method ganda); `ipc.Errorf(code, fmt, ...)`, `ipc.NewError(code, msg)`; kode `ipc.ErrInvalidParams`, `ipc.ErrInternal`.
- `cmd/shikigamid/modules.go`: `RegisterModule(name string, func(srv *ipc.Server, d *Deps))`, dipanggil dari `init()`.
- `browserproxy` (milik foundation): `NewServer(al Allowlist) *Server`, `DefaultAllowlist{}`, `(*Server).Open(rawURL string) (Session, string, error)`, `(*Server).Close(sessionID string)`, `ErrInvalidURL`. Module Go: `github.com/NooBeeID/shikigami`.

Disediakan:

```go
// internal/browserproxy/ipc.go
func RegisterIPC(srv *ipc.Server, s *Server)
```

Pesan RPC:

- `browser.open` params `{"url": string}` -> hasil `{"sessionId": string, "proxyUrl": string}`.
- `browser.close` params `{"sessionId": string}` -> hasil `{}`; idempoten (sesi tidak dikenal tidak galat).

## Langkah

1. Baca `internal/docker/ipc.go` dan `internal/ipc/server.go`/`errors.go` untuk memastikan signature `Register`, `Handler`, `Errorf` persis seperti di Kontrak (jangan ubah file itu). Bila signature berbeda dari overview, ikuti kode nyata.

2. Buat `internal/browserproxy/ipc.go`, `package browserproxy`. Impor: `context`, `encoding/json`, `errors`, `strings`, `github.com/NooBeeID/shikigami/internal/ipc`.

3. Tipe privat params/hasil:
   ```go
   type openParams struct{ URL string `json:"url"` }
   type openResult struct {
       SessionID string `json:"sessionId"`
       ProxyURL  string `json:"proxyUrl"`
   }
   type closeParams struct{ SessionID string `json:"sessionId"` }
   ```

4. Implementasi `func RegisterIPC(srv *ipc.Server, s *Server)` dengan dua `srv.Register`:
   - `"browser.open"`: 
     - decode `params` ke `openParams` dengan `json.Unmarshal`; bila `len(params)==0` atau decode gagal -> `ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"url\": string}")`.
     - `strings.TrimSpace(p.URL) == ""` -> `ipc.ErrInvalidParams` ("url wajib diisi").
     - panggil `sess, proxyURL, err := s.Open(p.URL)`. Bila `errors.Is(err, ErrInvalidURL)` -> `ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())` (pesan galat sudah Indonesia dari foundation). Galat lain -> `ipc.Errorf(ipc.ErrInternal, "gagal membuka sesi browser: %v", err)`.
     - sukses: kembalikan `openResult{SessionID: sess.ID, ProxyURL: proxyURL}`.
   - `"browser.close"`:
     - decode `closeParams`; decode gagal atau `len(params)==0` -> `ipc.ErrInvalidParams` ("params tidak valid: butuh {\"sessionId\": string}"). `SessionID` kosong -> `ipc.ErrInvalidParams` ("sessionId wajib diisi").
     - `s.Close(p.SessionID)` (idempoten; foundation menjamin ID tak dikenal tidak panik), kembalikan `struct{}{}` (terserialisasi `{}`).
   - Komentar singkat berbahasa Indonesia di atas fungsi; tanpa `panic` pada input luar. Tidak mendaftarkan method lain (`browser.allowlist.*`, `browser.profile.set` bukan bagian tiket ini).

5. Buat `cmd/shikigamid/wire_browser.go`, `package main`, meniru `wire_docker.go`:
   ```go
   package main

   import (
       "github.com/NooBeeID/shikigami/internal/browserproxy"
       "github.com/NooBeeID/shikigami/internal/ipc"
   )

   func init() {
       RegisterModule("browser", func(srv *ipc.Server, d *Deps) {
           browserproxy.RegisterIPC(srv, browserproxy.NewServer(browserproxy.DefaultAllowlist{}))
       })
   }
   ```
   Tanpa hook shutdown (tidak ada di `Deps`; jangan menambahnya).

6. Guard: `gofmt -l internal/browserproxy/ipc.go cmd/shikigamid/wire_browser.go` (harus kosong), lalu `go build ./internal/browserproxy/` dan `go build ./cmd/shikigamid/`. Bila gagal karena berkas fitur lain (mis. `handler.go` milik proxy-handler yang belum selesai/sedang berubah) di luar path ini, jangan edit berkas itu; catat di hasil. Bila gagal karena foundation belum ada, laporkan.

## Perubahan

- Baru: `internal/browserproxy/ipc.go`
- Baru: `cmd/shikigamid/wire_browser.go`
- Tidak ada berkas lain yang diubah.

## Wiring

Fitur ini sudah aktif sendiri lewat `init()` + `RegisterModule("browser", ...)`; tidak ada edit di `main.go`/`modules.go`. Yang diekspos untuk langkah wiring:

- Method IPC `browser.open` dan `browser.close` (dikonsumsi `frontend/src/modules/browser/client.ts` lewat `call`).
- `browserproxy.RegisterIPC(srv, s)`; tiket berikutnya (allowlist 03) dapat mengganti `DefaultAllowlist{}` di `wire_browser.go`.
- Langkah wiring hanya perlu memverifikasi tidak ada nama method ganda (`Register` panic) dan `go build ./...` lulus. Jangan menyambungkan apa pun dari fitur ini sendiri.

## Selesai bila

- `internal/browserproxy/ipc.go` dan `cmd/shikigamid/wire_browser.go` ada, ter-gofmt, dan hanya dua berkas itu yang berubah.
- `go build ./internal/browserproxy/` dan `go build ./cmd/shikigamid/` sukses (guard; tanpa unit test). `go build ./...` lulus sepenuhnya setelah fitur lain selesai.
- `browser.open` dengan url valid mengembalikan `{sessionId, proxyUrl}`; url kosong, `ftp://x`, atau tanpa host -> galat `ErrInvalidParams`, bukan sesi.
- `browser.close` dua kali dengan ID sama sukses; tanpa perubahan pada method modul lain.

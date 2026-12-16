# 00-foundation: allowlist-foundation

Tiket: `docs/tickets/internal-browser-ticket-03-browser-allowlist.md`
Overview: `docs/plans/internal-browser-ticket-03-browser-allowlist/overview.md` (kontrak di bagian 2, foundation di bagian 4).

Tujuan: menyediakan titik ekstensi di proxy tiket 01 (setter allowlist + layanan `browser.server`) supaya fitur `allowlist-daemon` dapat dikompilasi dan memasang `AllowlistStore` tanpa mengubah handler. Perubahan hanya aditif dan minimal; perilaku proxy tidak boleh berubah. Tanpa unit test.

## Langkah

### 1. `internal/browserproxy/server.go`
Baca file dulu. Lakukan hanya:
- Tambah field `alMu sync.RWMutex` pada struct `Server` (di samping `al`); `sync` sudah diimpor.
- Ubah `allowlist()` menjadi:
  ```go
  func (s *Server) allowlist() Allowlist {
      s.alMu.RLock()
      defer s.alMu.RUnlock()
      return s.al
  }
  ```
- Tambah:
  ```go
  // SetAllowlist mengganti allowlist; berlaku untuk permintaan berikutnya. nil = DefaultAllowlist.
  func (s *Server) SetAllowlist(al Allowlist) {
      if al == nil {
          al = DefaultAllowlist{}
      }
      s.alMu.Lock()
      s.al = al
      s.alMu.Unlock()
  }
  ```
Jangan menyentuh `handler.go`, `allowlist.go`, validasi Host/Origin, atau penulisan ulang respons.

### 2. `cmd/shikigamid/wire_browser.go`
Ubah isi modul `browser` menjadi:
```go
server := browserproxy.NewServer(browserproxy.DefaultAllowlist{})
d.Provide("browser.server", server)
browserproxy.RegisterIPC(srv, server)
```
(Periksa dulu dengan `grep -rn "browser.server" cmd/` bahwa nama belum disediakan; `Provide` panic bila duplikat.) Tidak ada perubahan lain.

### 3. Verifikasi
- `go build ./...` lulus.
- `grep -rn "SetAllowlist\|browser.server" internal cmd` menunjukkan setter dan `Provide` tepat sekali.
- Commit tidak diperlukan oleh plan ini; ikuti alur implement-feature.

## Syarat selesai
`browserproxy.Server.SetAllowlist(Allowlist)` ada dan aman konkuren; `d.Lookup("browser.server")` menghasilkan `*browserproxy.Server`; `go build ./...` lulus; perilaku proxy default tidak berubah.

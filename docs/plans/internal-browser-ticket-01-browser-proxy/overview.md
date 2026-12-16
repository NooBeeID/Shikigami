# Overview: internal-browser-ticket-01-browser-proxy

Tiket: `docs/tickets/internal-browser-ticket-01-browser-proxy.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

Dokumen ini adalah desain BERSAMA. Plan per fitur hanya membaca overview ini dan tiket.

## 1. Ringkasan epic dan urutan eksekusi

Membangun fondasi "browser internal": paket Go `internal/browserproxy` (reverse proxy loopback, port acak, token `sessionId` per tab, validasi Host/Origin, allowlist host, buang header pemblokir iframe, suntik script bantu), RPC `browser.open`/`browser.close`, dan jenis tab `browser` minimal (address bar + iframe ke `proxyUrl`) yang dibuka dari command palette ("Open URL in Browser").

Urutan eksekusi:

1. Foundation: `proxy-foundation` (tipe, session store, Allowlist, Server lifecycle, stub `NewHandler`). Plan langkahnya ada di `00-foundation.md`. Harus selesai dan `go build ./...` lulus sebelum fitur paralel.
2. Fitur paralel (tiga fitur, ownedPaths tidak beririsan): `proxy-handler`, `browser-rpc-wiring`, `browser-tab-minimal-ui`.
3. Wiring (satu agen, setelah semua fitur selesai): edit minimal `frontend/src/modules/layout/model.ts`, verifikasi sambungan, build guard penuh.

Keadaan kode yang ada (diverifikasi):
- `cmd/shikigamid/modules.go`: `RegisterModule(name, func(srv *ipc.Server, d *Deps))`, dipanggil dari `init()`. Contoh: `cmd/shikigamid/wire_docker.go`.
- `internal/ipc/server.go`: `type Handler func(ctx context.Context, params json.RawMessage) (any, error)`; `(*Server).Register(method string, h Handler)` (panic bila method ganda). Galat: `ipc.NewError(code, msg)`, `ipc.Errorf(code, fmt, ...)`, kode `ipc.ErrInvalidParams`, `ipc.ErrInvalid`, `ipc.ErrInternal`, `ipc.ErrNotFound`. Pola decode param + `toIPC` ada di `internal/docker/ipc.go`.
- Module Go: `github.com/NooBeeID/shikigami`. `golang.org/x/net` hanya `// indirect` di `go.mod`, jadi JANGAN impor `golang.org/x/net/html`; rewrite HTML memakai tokenisasi/regex stdlib. Tidak ada dependensi baru (tidak ada gorilla/websocket).
- `internal/browserproxy/` belum ada. `frontend/src/modules/browser/` belum ada.
- Frontend: `PaneKind` di `layout/model.ts` adalah union literal; `makeLeaf` menyalin field `NewLeaf` ke `Tab` SATU PER SATU (harus ditambah `url`); `sameContent` adalah aturan dedupe. Build frontend: `npm run build` (vite build) dan `npm run check` (svelte-check) di `frontend/`.

## 2. Kontrak bersama

### 2.1 Paket Go `internal/browserproxy` (package `browserproxy`)

Berkas dan pemilik:

| Berkas | Pemilik |
|---|---|
| `types.go`, `session.go`, `allowlist.go`, `server.go`, `handler.go` (hanya STUB `NewHandler`) | proxy-foundation |
| `handler.go` (menimpa stub), `rewrite.go`, `ws.go`, `helper.js`, `errorpage.go` | proxy-handler |
| `ipc.go`, `cmd/shikigamid/wire_browser.go` | browser-rpc-wiring |

Tipe dan fungsi (nama TEPAT, dipakai lintas fitur):

```go
// types.go
const (
    MaxHTMLBytes = 10 << 20
    PathPrefix   = "/p/"
    HTTPSMarker  = "https~" // penanda skema pada hostSegment
)
var (
    ErrInvalidURL     = errors.New("browserproxy: URL tidak valid")
    ErrHostNotAllowed = errors.New("browserproxy: host belum diizinkan")
)

// session.go
type Session struct {
    ID     string   // 32 byte crypto/rand, base64url tanpa padding
    Target *url.URL // scheme + host[:port] + path (+ query)
}
type sessionStore struct{ /* sync.Mutex + map[string]Session */ }
func newSessionStore() *sessionStore
func (st *sessionStore) add(s Session)
func (st *sessionStore) get(id string) (Session, bool)
func (st *sessionStore) remove(id string) (remaining int)
func (st *sessionStore) len() int
func newSessionID() (string, error)
// hostSegment: "localhost:5173" (http) atau "https~example.com" (https).
func hostSegment(u *url.URL) string
// parseHostSegment: kebalikan hostSegment -> (scheme "http"/"https", host "host[:port]", ok).
func parseHostSegment(seg string) (scheme, host string, ok bool)
// proxyURL membentuk http://127.0.0.1:<port>/p/<id>/<hostSegment>/<path>?<query> (tanpa fragment).
func proxyURL(addr string, s Session) string
// parseProxyPath("/p/<id>/<hostSegment>/<rest...>") -> rest TIDAK diawali "/" dihilangkan; kembalikan rest dengan "/" awal ("/" bila kosong).
func parseProxyPath(path string) (sessionID, hostSegment, rest string, ok bool)

// allowlist.go
type Allowlist interface{ Allowed(host string) bool } // hostname[:port] atau hostname, banding hostname saja, case-insensitive
type DefaultAllowlist struct{}
func (DefaultAllowlist) Allowed(host string) bool

// server.go
type Server struct { /* field privat: al Allowlist, sessions *sessionStore, mu, ln net.Listener, hs *http.Server, addr string */ }
func NewServer(al Allowlist) *Server
func (s *Server) Open(rawURL string) (Session, string, error)
func (s *Server) Close(sessionID string)
func (s *Server) Addr() string // "127.0.0.1:<port>" atau ""

// Aksesor internal (non-ekspor) yang DIJAMIN ada untuk proxy-handler:
func (s *Server) allowlist() Allowlist
func (s *Server) lookupSession(id string) (Session, bool)

// handler.go
// NewHandler dipanggil dari Server.start() di server.go: hs.Handler = NewHandler(s).
// Foundation menulis STUB yang mengembalikan http.NotFoundHandler(); proxy-handler MENIMPA seluruh handler.go.
func NewHandler(s *Server) http.Handler

// ipc.go
func RegisterIPC(srv *ipc.Server, s *Server)
```

Catatan desain:
- `Server.Addr()` dibaca oleh handler per-permintaan untuk memvalidasi `Host`/`Origin` (`127.0.0.1:<port>`). Handler membaca lewat `s.Addr()` (aman konkurensi, memakai `s.mu`).
- Start malas di `Open` pertama; `Close` sesi terakhir memanggil shutdown (`http.Server.Close`) lalu mengosongkan `addr`. `Open` berikutnya start ulang di port baru. Ketika berhenti, koneksi WebSocket yang di-hijack ditutup oleh handler (handler menyimpan konteks/penutup bila perlu; minimal `Server.Close` dari `http.Server` tidak menutup koneksi hijack, jadi `ws.go` boleh menutupnya lewat pipa selesai saat klien putus).
- Pembentukan dan parsing URL proxy hanya lewat `proxyURL`, `hostSegment`, `parseHostSegment`, `parseProxyPath`; tidak boleh ada string-concat serupa di tempat lain kecuali memakai fungsi ini.
- `Open` memvalidasi: skema `http`/`https` (case-insensitive), host non-kosong, tanpa userinfo; selain itu `ErrInvalidURL`. Allowlist TIDAK dicek di `Open` (penolakan host dilakukan handler dengan halaman galat, sesuai tiket).
- Galat dibungkus `fmt.Errorf("%w: ...", ErrInvalidURL)` agar `errors.Is` bekerja.

### 2.2 IPC daemon

- `browser.open {url: string}` -> `{sessionId: string, proxyUrl: string}`. Galat validasi: `ipc.Errorf(ipc.ErrInvalidParams, ...)` dengan pesan jelas (Indonesia).
- `browser.close {sessionId: string}` -> `{}`. Idempoten.
- Didaftarkan dengan `srv.Register("browser.open", ...)` dan `srv.Register("browser.close", ...)` di dalam `RegisterIPC`.
- BUKAN bagian tiket ini: `browser.allowlist.*`, `browser.profile.set`.

### 2.3 Format URL proxy

`http://127.0.0.1:<port>/p/<sessionId>/<hostSegment>/<path>`; `hostSegment` = `host[:port]` (http) atau `https~host[:port]` (https). Cookie di-scope ke `Path=/p/<sessionId>/`.

### 2.4 Pesan postMessage (script bantu -> frontend)

`{src:'shikigami-browser', sessionId, type:'nav', url, title}`. `url` = URL asli target (tanpa prefiks proxy). Frontend wajib memeriksa `event.origin === new URL(proxyUrl).origin`, `data.src === 'shikigami-browser'`, `data.sessionId === sessionId`. Tipe `console`/`error` bukan bagian tiket ini.

### 2.5 Frontend

- Folder: `frontend/src/modules/browser/` berisi `index.ts`, `BrowserTab.svelte`, `client.ts` (hanya itu).
- `client.ts` mengekspor: `openBrowser(url: string): Promise<{sessionId: string; proxyUrl: string}>` dan `closeBrowser(sessionId: string): Promise<void>`, memakai `call` dari `frontend/src/lib/ipc.ts`.
- `index.ts`: `registerPaneKind({kind:'browser', component: BrowserTab, titleFor})` dan `registerPaletteAction({id:'browser.open-url', title:'Open URL in Browser', keywords:[...], run})`. `run` memanggil `window.prompt` (default `http://localhost:`) lalu `layout.openPane({kind:'browser', url, title})` (pola seperti `docker/DockerPanel.svelte`; baca file itu untuk import `layout`).
- `BrowserTab.svelte`: props `{pane, paneId, visible}` (sesuai `PaneKindSpec`; baca `frontend/src/modules/layout/registry.ts`). Slot sebagai prop snippet Svelte 5 opsional: `toolbarExtra?: Snippet` dan `viewportWrapper?: Snippet<[Snippet]>` (menerima snippet iframe sebagai argumen; default render iframe polos). Dokumentasikan dengan komentar singkat bernama `toolbar-extra` dan `viewport-wrapper`.
- Field `Tab.url?: string` (sessionId sudah ada). Perubahan `model.ts` dilakukan di Wiring.
- Normalisasi input: tanpa skema ditambah `http://`.
- Iframe sandbox: `allow-scripts allow-same-origin allow-forms allow-popups allow-modals`.

### 2.6 Konvensi penamaan

- Bahasa: komentar dan pesan galat pengguna dalam Indonesia; identifier kode dalam Inggris.
- Go: gofmt, galat dibungkus dengan `%w`, tanpa panic pada input luar.
- Pesan Go ke log memakai `slog` bila perlu (opsional).

## 3. Daftar fitur

### proxy-foundation
- Scope: dasar paket `internal/browserproxy`: tipe, konstanta, galat sentinel, session store, pembentuk/parser URL proxy (aturan `https~`), `Allowlist` + `DefaultAllowlist`, `Server` (NewServer/Open/Close/Addr, listener `127.0.0.1:0` malas), stub `NewHandler`.
- ownedPaths: `internal/browserproxy/types.go`, `internal/browserproxy/server.go`, `internal/browserproxy/session.go`, `internal/browserproxy/allowlist.go`, serta `internal/browserproxy/handler.go` (stub awal saja).
- Dikerjakan sebagai Foundation (lihat `00-foundation.md`).

### proxy-handler
- Scope: `http.Handler` di `/p/<sessionId>/<hostSegment>/<path>`: validasi berurutan (sessionId -> 403, Host, Origin, allowlist -> halaman galat 403), permintaan keluar via `httputil.ReverseProxy`/manual tanpa follow redirect, rewrite respons (XFO, CSP `frame-ancestors`, `Location`, `Set-Cookie`, Content-Length/Encoding), sunting HTML (`<base>`, script bantu inline dari `helper.js` via `//go:embed` dengan `sessionId` disuntik, atribut `src/href/action` absolut-root), batas `MaxHTMLBytes`, streaming non-HTML dengan flush, WebSocket upgrade via hijack + pipa dua arah, `helper.js` (lapor `nav`, tulis ulang URL absolut-root pada fetch/XHR/WebSocket/EventSource/window.open/klik/submit), `errorpage.go` (halaman galat dengan escaping penuh: host ditolak, 502, sesi tidak valid).
- ownedPaths: `internal/browserproxy/handler.go`, `internal/browserproxy/rewrite.go`, `internal/browserproxy/ws.go`, `internal/browserproxy/helper.js`, `internal/browserproxy/errorpage.go`.
- Hanya memakai simbol foundation (bagian 2.1). Bila butuh perubahan `server.go`, jangan edit; catat sebagai kebutuhan Wiring.

### browser-rpc-wiring
- Scope: `internal/browserproxy/ipc.go` (`RegisterIPC` mendaftarkan `browser.open`/`browser.close`, decode param, validasi, galat IPC jelas) dan `cmd/shikigamid/wire_browser.go` (`init()` + `RegisterModule("browser", ...)` memanggil `browserproxy.RegisterIPC(srv, browserproxy.NewServer(browserproxy.DefaultAllowlist{}))`). Opsional: hentikan server saat shutdown bila `Deps` punya hook (jangan menambah hook baru ke `modules.go`).
- ownedPaths: `cmd/shikigamid/wire_browser.go`, `internal/browserproxy/ipc.go`.

### browser-tab-minimal-ui
- Scope: modul frontend `frontend/src/modules/browser/` (`client.ts`, `index.ts`, `BrowserTab.svelte`): address bar (input + tombol Go, Enter), `openBrowser` saat mount/Go, state lokal `sessionId`/`proxyUrl`, iframe ber-sandbox, tampilan galat, ganti URL menutup sesi lama, `closeBrowser` di `onDestroy`, handler `message` terverifikasi (hanya memperbarui `title`), slot `toolbar-extra` dan `viewport-wrapper`, aksi palette.
- ownedPaths: `frontend/src/modules/browser/index.ts`, `frontend/src/modules/browser/BrowserTab.svelte`, `frontend/src/modules/browser/client.ts`.
- Tidak boleh mengedit `layout/model.ts` (milik Wiring). Karena `PaneKind`/`Tab.url` belum ada saat fitur ini dikerjakan, fitur ini boleh memakai cast sementara agar `svelte-check` tidak memblokir pekerjaan; Wiring menghapus kebutuhan cast tidak wajib, tetapi `npm run build` harus lulus di akhir.

## 4. Foundation

Ada (`hasFoundation=true`): `proxy-foundation`. Plan: `docs/plans/internal-browser-ticket-01-browser-proxy/00-foundation.md`. Syarat selesai: `go build ./...` lulus dan seluruh simbol bagian 2.1 milik foundation tersedia dengan signature tepat.

## 5. Wiring checklist

Dikerjakan setelah semua fitur paralel selesai, oleh agen wiring:

1. `internal/browserproxy/server.go` memanggil `NewHandler(s)` (sudah demikian sejak foundation); pastikan `handler.go` final milik proxy-handler (bukan stub) dan `go build ./...` lulus. Bila ada mismatch nama simbol antar fitur, perbaiki di sisi pemanggil dengan perubahan minimal.
2. Daemon: `cmd/shikigamid/wire_browser.go` aktif lewat `init()`; tidak ada edit di `main.go`. Pastikan tidak ada nama method ganda (`Register` panic) dan daftar method modul lain tidak berubah.
3. Frontend `frontend/src/modules/layout/model.ts` (penambahan minimal, sebut eksplisit di commit):
   - tambahkan literal `'browser'` ke union `PaneKind`;
   - tambahkan `url?: string` ke `Tab` dan ke `NewLeaf`;
   - di `makeLeaf` tambahkan `if (nl.url !== undefined) leaf.url = nl.url;` (makeLeaf menyalin field satu per satu, tanpa ini `url` hilang);
   - di `sameContent`, sebelum cabang generik `sessionId`/`filePath`, tambahkan: `if (nl.kind === 'browser') return t.kind === 'browser' && nl.url !== undefined && t.url === nl.url;`
   - periksa apakah ada fungsi hydrate/persist layout yang menyaring field `Tab` secara whitelist (mis. di `modules/persist` atau `layout/`); bila ada, tambahkan `url` agar tidak hilang; jangan ubah perilaku jenis tab lain.
4. Tidak ada edit pada `main.ts` (modul dimuat otomatis lewat `import.meta.glob('./modules/*/index.ts', { eager: true })`), `TerminalTab.svelte`, atau `settings/pages.ts`.
5. Hapus cast sementara di `BrowserTab.svelte`/`index.ts` bila ada, setelah tipe `model.ts` tersedia (edit minimal di file itu diperbolehkan untuk Wiring).
6. Jalankan seluruh build guard (bagian 6). Langkah verifikasi manual (jalankan app, Vite, palette -> Open URL in Browser, HMR, `https://example.com` ditolak, tutup tab -> port berhenti) dicatat sebagai `deferredManual` bila app tidak dapat dijalankan.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` (dari root repo).
- `go vet ./internal/browserproxy/ ./cmd/shikigamid/` (opsional, informatif).
- Frontend: `npm run build` di `frontend/`; lalu `npm run check` bila build tidak mencakupnya (kegagalan check yang sudah ada sebelum perubahan tidak dihitung).

## 7. Aturan paralel

- Tiap agen hanya menyentuh ownedPaths fiturnya (bagian 3). Jangan menyentuh path fitur lain maupun file wiring (`layout/model.ts`, `main.ts`, `modules.go`, `main.go`).
- Hanya memakai simbol bersama persis seperti bagian 2; jangan mengubah signature. Bila perlu perubahan pada berkas milik fitur lain, tulis di catatan hasil (diselesaikan Wiring), jangan edit.
- Jangan menambah dependensi baru di `go.mod` atau `frontend/package.json`.
- Tanpa unit test. Pastikan build berpaket/berfolder milik sendiri lulus (`go build ./internal/browserproxy/` untuk fitur Go; `npm run build` untuk frontend).

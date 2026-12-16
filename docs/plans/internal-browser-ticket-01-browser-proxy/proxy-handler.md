# Plan: Handler reverse proxy: validasi, rewrite header/cookie/HTML, WebSocket

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-01-browser-proxy.md` (fitur `proxy-handler`)
- Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`
- Fitur: `proxy-handler`
- ownedPaths: `internal/browserproxy/handler.go`, `internal/browserproxy/rewrite.go`, `internal/browserproxy/ws.go`, `internal/browserproxy/helper.js`, `internal/browserproxy/errorpage.go`
- Bergantung pada foundation: YA. Foundation (`types.go`, `session.go`, `allowlist.go`, `server.go`, stub `handler.go`) sudah ada di `internal/browserproxy/` saat plan ini dikerjakan. Semua simbol foundation dipakai persis seperti di `overview.md` bagian 2.1.

## Tujuan

Mengganti stub `NewHandler` dengan `http.Handler` sungguhan untuk `/p/<sessionId>/<hostSegment>/<path...>`: validasi berurutan (sessionId, Host, Origin, allowlist), reverse proxy tanpa follow redirect, penulisan ulang header/cookie/HTML, streaming non-HTML, WebSocket upgrade (hijack + pipa dua arah), script bantu `helper.js`, dan halaman galat ber-escape penuh. Semua hanya dengan stdlib Go (tanpa dependensi baru, tanpa `golang.org/x/net/html`, tanpa gorilla/websocket).

## Path yang dimiliki

HANYA path ini yang boleh dibuat/diubah:
- `internal/browserproxy/handler.go` (menimpa SELURUH isi stub foundation)
- `internal/browserproxy/rewrite.go`
- `internal/browserproxy/ws.go`
- `internal/browserproxy/helper.js`
- `internal/browserproxy/errorpage.go`

Jangan sentuh: `server.go`, `types.go`, `session.go`, `allowlist.go`, `ipc.go`, `cmd/shikigamid/*`, `frontend/*`, `overview.md`, `go.mod`. Bila ternyata butuh perubahan di berkas itu, JANGAN edit; tulis di catatan hasil akhir sebagai kebutuhan Wiring.

## Kontrak

Disediakan (dipakai foundation lewat `server.go`):
- `func NewHandler(s *Server) http.Handler` (signature tidak boleh berubah; dipanggil `hs.Handler = NewHandler(s)`).

Dipakai dari foundation (jangan ubah, jangan definisikan ulang):
- `Session{ID string; Target *url.URL}`, konstanta `MaxHTMLBytes`, `PathPrefix`, `HTTPSMarker`.
- `(*Server).Addr() string`, `(*Server).allowlist() Allowlist`, `(*Server).lookupSession(id) (Session, bool)`.
- `parseProxyPath(path) (sessionID, hostSeg, rest string, ok bool)`, `parseHostSegment(seg) (scheme, host string, ok bool)`, `hostSegment(u *url.URL) string`, `proxyURL(addr string, s Session) string`.
- `Allowlist.Allowed(host string) bool`.

Aturan penting: pembentukan URL/prefiks proxy hanya lewat `proxyURL`/`hostSegment` (lihat helper `proxyPathBase` di langkah 2); tidak boleh menulis `"/p/"+id+"/"+seg` manual di Go (di `helper.js` JavaScript boleh, karena itu sisi klien dan tidak bisa memanggil Go).

Kontrak pesan ke frontend (dari `helper.js`): `{src:'shikigami-browser', sessionId, type:'nav', url, title}`; `url` = URL asli target (tanpa prefiks proxy). Tidak ada tipe pesan lain.

## Langkah

### 1. `errorpage.go`

- `type errorKind int` dengan konstanta `errHostNotAllowed`, `errBadGateway`, `errInvalidSession`, `errBadRequest`.
- `func writeErrorPage(w http.ResponseWriter, kind errorKind, detail string)`:
  - Status: 403 (`errHostNotAllowed`, `errInvalidSession`), 502 (`errBadGateway`), 400 (`errBadRequest`).
  - Render dengan `html/template` (BUKAN `text/template`; escaping otomatis penuh) dari template konstanta berisi: judul, penjelasan (Indonesia), dan `detail` (mis. host/pesan galat) di elemen `<code>`. Nilai dari target/permintaan hanya boleh masuk lewat `{{.Detail}}`.
  - Teks `errHostNotAllowed`: "Host belum diizinkan. Browser internal hanya membuka localhost, 127.0.0.1, dan [::1]. Host lain harus ditambahkan ke allowlist browser internal terlebih dahulu." Tanpa tautan ke fitur lain.
  - `errInvalidSession`: JANGAN menampilkan nilai apa pun dari permintaan (detail kosong).
  - Header: `Content-Type: text/html; charset=utf-8`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'`.
  - `detail` dipotong maksimal 300 karakter sebelum render.

### 2. `rewrite.go`

Berisi `//go:embed helper.js` ke `var helperJS string` (import `_ "embed"`), dan semua fungsi tulis-ulang murni (tanpa I/O jaringan).

- `type rewriteCtx struct { addr, sessionID, scheme, host string }` (scheme/host = target permintaan ini, dari `parseHostSegment`).
- `func proxyPathBase(addr, sessionID, scheme, host string) string`: kembalikan `/p/<id>/<hostSegment>/` (berakhiran `/`) dengan memanggil `proxyURL(addr, Session{ID: sessionID, Target: &url.URL{Scheme: scheme, Host: host, Path: "/"}})` lalu `strings.TrimPrefix(result, "http://"+addr)`.
- `func (c rewriteCtx) base() string` = `proxyPathBase(c.addr, c.sessionID, c.scheme, c.host)`.
- `func (c rewriteCtx) targetOrigin() string` = `c.scheme + "://" + c.host`.
- `func (c rewriteCtx) rewriteRef(ref string) string`: tulis ulang satu referensi URL, kembalikan apa adanya bila tidak perlu:
  - kosong atau diawali `#` -> tetap.
  - diawali `//` (protocol-relative) -> perlakukan sebagai `c.scheme + ":" + ref` lalu lanjut ke kasus absolut.
  - diawali `/` (absolut-root) -> bila sudah berawalan `/p/<sessionID>/` tetap; selain itu `c.base() + ref[1:]`.
  - absolut `http://`/`https://` (case-insensitive; `url.Parse`): -> `proxyPathBase(c.addr, c.sessionID, u.Scheme, u.Host) + path(+?query)(+#fragment)` tanpa awalan `/` ganda. Host lain tetap ditulis ke ruang proxy; penolakan terjadi di permintaan berikutnya lewat allowlist (jangan cek allowlist di sini).
  - skema lain (`data:`, `javascript:`, `mailto:`, `blob:`, relatif biasa) -> tetap.
- `func (c rewriteCtx) rewriteLocation(loc string) string` = `rewriteRef(loc)` (relatif tetap relatif).
- `func rewriteCSP(values []string) []string`: untuk tiap nilai, pisah per `;`, buang direktif yang token pertamanya (case-insensitive, trim) `frame-ancestors` atau `upgrade-insecure-requests`, gabung kembali dengan `"; "`; nilai yang jadi kosong dibuang. Direktif lain (mis. `img-src *`) dipertahankan persis.
- `func rewriteSetCookie(v string, c rewriteCtx) string`: pisah per `;`; pasangan pertama (nama=nilai) dipertahankan; atribut yang dibuang: `Domain`, `Secure`, `Partitioned`, `SameSite=None` (atribut `SameSite=Lax/Strict` dipertahankan), dan `Path` asli; tambahkan `Path=/p/<id>/` (pakai `"/p/" + c.sessionID + "/"`; ini satu-satunya string-concat yang diizinkan karena tanpa hostSegment; atau turunkan dari `c.base()` dengan memotong segmen host, pilih yang konsisten dan beri komentar). Atribut lain (`Expires`, `Max-Age`, `HttpOnly`) dipertahankan. Cookie dengan nama berawalan `__Host-`/`__Secure-` dibiarkan (hanya atribut di atas yang diproses).
- `func (c rewriteCtx) rewriteRequestReferer(ref string) string`: bila `ref` berawalan `http://<addr>/p/<id>/<seg>/` (hitung dari `proxyURL`), ganti prefiks itu dengan `c.targetOrigin() + "/"`; bila `ref` menunjuk origin proxy tapi tidak cocok, kembalikan `c.targetOrigin() + "/"`; selain itu tetap.
- `func editHTML(src []byte, c rewriteCtx, docPath string) []byte`, `docPath` = path+query dokumen saat ini di ruang proxy (mis. `c.base()` + `rest[1:]` + `?query`, tanpa fragment). Urutan WAJIB:
  1. Tulis ulang atribut `src|href|action` bernilai absolut-root dengan regex stdlib (precompile di `var`): `(?i)(\s(?:src|href|action)\s*=\s*)(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`, per cocokan pertahankan kutip dan panggil `rewriteRef` hanya bila nilai diawali `/` dan bukan `//`... (nilai `//host` juga lewat `rewriteRef`; nilai absolut `http(s)://` TIDAK diubah di atribut, hanya absolut-root dan protocol-relative). Lakukan ini SEBELUM menyuntik script supaya konten bantu tidak ikut tersunting.
  2. Bangun blok suntikan: (a) `<base href="X">` dengan `X = html.EscapeString(docPath)` (sengaja URL dokumen penuh, bukan root host, supaya URL relatif dan `#hash` tetap benar; catat alasannya di komentar); (b) `<script type="importmap">` berisi JSON hasil `json.Marshal` dari `{"imports": {"/": "<c.base()>", "/p/<id>/": "/p/<id>/"}}` (pemetaan prefiks `/` ke ruang proxy membuat `import "/src/main.ts"` dan impor absolut-root Vite lain ikut ber-prefiks; entri `/p/<id>/` yang lebih panjang mencegah awalan ganda). Pastikan hasil JSON tidak memuat `</script`; (c) `<script>` + `strings.ReplaceAll(helperJS, "__SHIKIGAMI_SESSION_ID__", <json-string id>)` + `</script>`. Nilai sessionId disuntik sebagai literal string JSON (`json.Marshal`).
  3. Titik sisip: cocokan pertama `(?i)<head(?:\s[^>]*)?>` -> sisipkan SETELAH tag itu (tidak boleh cocok dengan `<header>`); bila tidak ada, `(?i)<html(?:\s[^>]*)?>` -> sesudahnya; bila tidak ada, di awal dokumen tetapi SETELAH `<!doctype ...>` bila ada (agar tidak memicu quirks mode; regex `(?is)^\s*(?:<!doctype[^>]*>)?`).
- `func isHTMLContentType(ct string) bool` memakai `mime.ParseMediaType` (`text/html` atau `application/xhtml+xml`).
- `func stripHopByHop(h http.Header)`: hapus `Connection`, `Keep-Alive`, `Proxy-Authenticate`, `Proxy-Authorization`, `Proxy-Connection`, `Te`, `Trailer`, `Transfer-Encoding`, `Upgrade` serta header yang disebut di nilai `Connection`.

### 3. `helper.js`

IIFE tunggal, tanpa global baru, tanpa mengakses `window.parent` kecuali `postMessage` terstruktur. Konstanta `var SID = "__SHIKIGAMI_SESSION_ID__";` (di berkas asli ditulis `"__SHIKIGAMI_SESSION_ID__"` dengan kutip; Go mengganti HANYA teks `__SHIKIGAMI_SESSION_ID__` dengan id mentah, aman karena base64url). Lakukan:
- Turunkan konteks dari `location.pathname` dengan regex `^/p/([^/]+)/([^/]+)(/.*)?$`; bila `m[1] !== SID` -> `return` (tidak melakukan apa-apa). `seg = m[2]`; `PREFIX = '/p/' + SID + '/' + seg`; target: skema `https` bila `seg` berawalan `https~` (host = sisanya), selain itu `http`.
- `rw(u)`: bila string diawali `/` (bukan `//`) dan belum berawalan `'/p/' + SID + '/'` -> `PREFIX + u`; bila `URL`/string absolut yang origin-nya `location.origin` dan path absolut-root belum ber-prefiks -> tambahkan prefiks; bila absolut ke origin target (`scheme://host`) -> `location.origin + PREFIX + path + search + hash`; selain itu kembalikan apa adanya. Jangan pernah menulis ulang URL yang sudah ber-prefiks.
- `rwWS(u)`: parse dengan `new URL(u, location.href)`; bila protocol `ws:`/`wss:`: host `location.host` (path belum ber-prefiks) atau host target -> `'ws://' + location.host + PREFIX + path + search`; selain itu tetap. Bungkus `window.WebSocket` dengan subclass/fungsi yang memanggil konstruktor asli `(rwWS(url), protocols)` (pertahankan `prototype` dan konstanta `CONNECTING/OPEN/CLOSING/CLOSED`).
- Bungkus: `window.fetch` (input string/URL/Request; untuk `Request` bangun `new Request(rw(input.url), input)`), `XMLHttpRequest.prototype.open` (argumen ke-2), `window.EventSource` (argumen ke-1), `window.open` (argumen ke-1), `history.pushState/replaceState` (argumen ke-3 lewat `rw`, lalu lapor nav), `Navigator.sendBeacon` (url).
- Listener fase capture: `click` pada `a[href]` terdekat dan `submit` pada `form` -> bila atribut `href`/`action` absolut-root belum ber-prefiks, set atributnya ke `rw(nilai)` sebelum navigasi default.
- Lapor nav: `report()` membangun `url = targetScheme + '://' + targetHost + (location.pathname.slice(PREFIX.length) || '/') + location.search + location.hash` dan `title = document.title`; kirim `parent.postMessage({src:'shikigami-browser', sessionId: SID, type:'nav', url: url, title: title}, '*')` hanya bila `window.parent !== window`; lewati bila `url`+`title` sama dengan pesan terakhir. Dipanggil: saat script berjalan, `DOMContentLoaded`, `load`, setelah `pushState`/`replaceState`, `popstate`, `hashchange`, dan perubahan judul (`MutationObserver` pada `<title>` setelah `DOMContentLoaded`, plus pada `document.head` `childList` untuk `<title>` yang muncul belakangan).
- Semua pembungkus dibuat aman: `try/catch` di sekitar pemrosesan URL, jatuh kembali ke perilaku asli bila gagal. Tidak ada pesan `console`/`error` (itu tiket 06).
- Batasan yang diterima (catat di komentar kepala file): `location.assign/replace`, `script.src` dinamis, CSS `url(/x)`, dan `srcset` tidak ditulis ulang; router SPA yang membaca `location.pathname` akan melihat path ber-prefiks.

### 4. `ws.go`

- `func isWebSocketUpgrade(r *http.Request) bool`: header `Connection` mengandung token `upgrade` dan `Upgrade` sama dengan `websocket` (case-insensitive, token dipisah koma).
- `func (h *handler) serveWebSocket(w http.ResponseWriter, r *http.Request, c rewriteCtx, rest string)` (validasi sessionId/Host/Origin/allowlist SUDAH dilakukan pemanggil di `handler.go`):
  1. Hitung alamat dial: `host` dari target; bila tanpa port (`net.SplitHostPort` galat) pakai `net.JoinHostPort(strings.Trim(host, "[]"), "80" atau "443")` sesuai skema.
  2. Dial DULU (sebelum hijack) supaya galat bisa dibalas halaman 502: skema `http` -> `net.DialTimeout("tcp", addr, 10*time.Second)`; `https` -> `tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, &tls.Config{ServerName: hostname})` (verifikasi sertifikat tetap aktif). Galat -> `writeErrorPage(w, errBadGateway, err.Error())`.
  3. `hj, ok := w.(http.Hijacker)`; bila tidak ok tutup upstream dan balas 500 teks. `conn, rw, err := hj.Hijack()`; lalu `conn.SetDeadline(time.Time{})` (hapus deadline server).
  4. Tulis request upgrade ke upstream secara MANUAL: `GET <rest>?<query> HTTP/1.1\r\n` (rest = path ter-escape, `"/"` bila kosong), `Host: <host target>\r\n`, lalu semua header permintaan kecuali `Host` (termasuk `Connection`, `Upgrade`, `Sec-WebSocket-*`, `Cookie`) lewat `http.Header.WriteSubset(buf, map[string]bool{"Host": true})`, dengan `Origin` ditulis ulang ke `c.targetOrigin()` dan `Referer` lewat `rewriteRequestReferer`; akhiri `\r\n`. Jangan menambah `Accept-Encoding`.
  5. Pipa dua arah mentah: goroutine A `io.Copy(upstream, rw.Reader)` (memakai bufio klien agar byte yang sudah ter-buffer ikut), goroutine B `io.Copy(conn, upstream)`. Respons `101` (atau respons non-101 dari upstream) mengalir mentah ke klien; tidak ada parsing frame.
  6. Selesai bila salah satu arah selesai: tutup `conn` dan `upstream` (idempoten via `sync.Once`), tunggu kedua goroutine. Tambahkan goroutine penjaga dengan `time.NewTicker(2 * time.Second)` yang menutup kedua koneksi bila `h.s.lookupSession(c.sessionID)` sudah tidak ada (sesi ditutup) dan berhenti saat pipa selesai (channel `done`).

### 5. `handler.go` (timpa seluruh stub)

- `type handler struct { s *Server; tr *http.Transport }`.
- `func NewHandler(s *Server) http.Handler`: buat `tr` dengan `Proxy: nil` (abaikan variabel proxy lingkungan), `DisableCompression: true`, `DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext`, `ForceAttemptHTTP2: false`, `MaxIdleConnsPerHost: 8`, `IdleConnTimeout: 60 * time.Second`, TANPA `ResponseHeaderTimeout` (SSE/HMR/dev server lambat). Kembalikan `&handler{...}`.
- `func (h *handler) ServeHTTP(w, r)` dengan urutan validasi TETAP:
  1. `if !strings.HasPrefix(r.URL.Path, PathPrefix)` -> `http.NotFound` (tidak pernah meneruskan keluar).
  2. `id, seg, rest, ok := parseProxyPath(r.URL.EscapedPath())`; `!ok` -> `writeErrorPage(w, errInvalidSession, "")` (403).
  3. `sess, ok := h.s.lookupSession(id)`; `!ok` -> 403 `errInvalidSession`. (`sess` hanya dipakai untuk memastikan sesi ada; target aktual dari `seg`.)
  4. `addr := h.s.Addr()`; `addr == "" || r.Host != addr` -> 403 (`errBadRequest` dengan detail "Host tidak valid"; jangan memantulkan nilai `Host` mentah tanpa lewat template, dan lewat template sudah aman). 
  5. Bila header `Origin` ada: `url.Parse` -> host harus sama dengan `addr`; `Origin: null`, gagal parse, atau tidak cocok -> 403. Tanpa `Origin` -> lanjut.
  6. `scheme, host, ok := parseHostSegment(seg)`; `!ok` -> 400 `errBadRequest`. `!h.s.allowlist().Allowed(host)` -> `writeErrorPage(w, errHostNotAllowed, host)` (403), tanpa koneksi keluar apa pun.
  7. `c := rewriteCtx{addr, id, scheme, host}`. Bila `isWebSocketUpgrade(r)` -> `h.serveWebSocket(...)` lalu return.
  8. Selain itu `h.serveHTTP(w, r, c, rest)`.
- `func (h *handler) serveHTTP(w, r, c, rest)`:
  - Bangun URL target: `url.Parse(c.targetOrigin() + rest)` (rest ter-escape, berawalan `/`) lalu `RawQuery = r.URL.RawQuery`; galat -> 400.
  - `out, _ := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)`; `out.ContentLength = r.ContentLength`; `out.Host = c.host`; salin header (`out.Header = r.Header.Clone()`), `stripHopByHop`, set `Accept-Encoding: identity`, `Origin` (bila ada) = `c.targetOrigin()`, `Referer` (bila ada) lewat `rewriteRequestReferer`. Jangan menambah `X-Forwarded-*`.
  - `resp, err := h.tr.RoundTrip(out)` (RoundTrip TIDAK mengikuti redirect, sehingga 3xx diteruskan ke klien setelah ditulis ulang). Galat -> `writeErrorPage(w, errBadGateway, err.Error())`. `defer resp.Body.Close()`.
  - Header respons: salin ke `w.Header()` setelah `stripHopByHop(resp.Header)`; lalu: `Del("X-Frame-Options")`; `Del("Strict-Transport-Security")`; ganti `Content-Security-Policy` dan `Content-Security-Policy-Report-Only` dengan hasil `rewriteCSP` (hapus header bila kosong); `Location` -> `c.rewriteLocation`; `Set-Cookie` (semua nilai) -> `rewriteSetCookie`.
  - Dekompresi: bila `Content-Encoding: gzip` DAN tipe HTML -> bungkus body dengan `gzip.NewReader`, `Del("Content-Encoding")`, `Del("Content-Length")`. Encoding lain (br/zstd/deflate) -> diteruskan apa adanya tanpa sunting.
  - HTML (`isHTMLContentType`, metode bukan HEAD, status bukan 204/304, `Content-Encoding` kosong setelah langkah di atas): bila `resp.ContentLength > MaxHTMLBytes` -> alirkan apa adanya. Selain itu baca `io.ReadAll(io.LimitReader(body, MaxHTMLBytes+1))`; bila panjang > `MaxHTMLBytes` -> tulis header (hapus `Content-Length` bila body sudah didekompresi), lalu tulis buffer yang sudah dibaca + alirkan sisa body (`io.MultiReader`) TANPA sunting. Bila muat: `docPath` = `c.base() + strings.TrimPrefix(rest, "/")` ditambah `?RawQuery` bila ada; `edited := editHTML(buf, c, docPath)`; set `Content-Length` = `len(edited)`; `WriteHeader(resp.StatusCode)`; tulis `edited`.
  - Non-HTML/lainnya: `w.WriteHeader(resp.StatusCode)` lalu salin dengan buffer 32 KB, dan `Flush()` (`http.Flusher`) setelah SETIAP penulisan (agar SSE/chunked streaming jalan); hentikan bila `r.Context()` selesai atau penulisan gagal. Jangan buffer seluruh body.
- Satu fungsi pembantu `copyStream(w http.ResponseWriter, src io.Reader) error` (di `handler.go`) untuk streaming di atas.

### 6. Pemeriksaan akhir

- Jalankan `gofmt -l internal/browserproxy` (harus kosong), `go build ./internal/browserproxy/`, lalu `go build ./...` dan `go vet ./internal/browserproxy/`. Perbaiki sampai lulus. Pastikan tidak ada impor `golang.org/x/...` atau gorilla, dan `go.mod`/`go.sum` tidak berubah.
- Periksa manual (baca kode) kriteria tiket: 403 tanpa sesi; `/x` di luar `/p/` -> 404; Host/Origin salah -> 403; host non-allowlist -> halaman galat tanpa dial; XFO dan `frame-ancestors` hilang sementara `img-src *` tetap; `Location: /login` -> `/p/<id>/localhost:5173/login`; `Set-Cookie: a=b; Path=/; Domain=localhost` -> `a=b; Path=/p/<id>/`; HTML dengan `<HEAD>`, tanpa `<head>`, dan `<header>` ditangani; HTML > 10 MB tidak disunting; nilai di halaman galat melalui `html/template`.

## Perubahan

Dibuat/diubah (semuanya di `internal/browserproxy/`):
- `handler.go` (ditimpa penuh; hilangkan stub `http.NotFoundHandler()`)
- `rewrite.go` (baru)
- `ws.go` (baru)
- `helper.js` (baru, di-embed)
- `errorpage.go` (baru)

Tidak ada perubahan lain, termasuk `go.mod`, `go.sum`, dan `server.go`.

## Wiring

Yang diekspos untuk disambungkan langkah wiring (tidak disambungkan di fitur ini):
- `NewHandler(s *Server) http.Handler` sudah dipanggil `server.go` milik foundation (`hs.Handler = NewHandler(s)`); wiring cukup memverifikasi bahwa `handler.go` final dan `go build ./...` lulus. Tidak ada edit `server.go` yang dibutuhkan fitur ini; bila ada ketidakcocokan nama simbol, catat untuk Wiring.
- Kontrak pesan `nav` dari `helper.js` dikonsumsi frontend `browser-tab-minimal-ui` (hanya memperbarui `title`).
- Catatan untuk verifikasi manual (`deferredManual` bila app tidak bisa dijalankan): HMR Vite lewat WebSocket, impor modul absolut-root lewat importmap, perilaku cookie pihak ketiga di WebView2 (iframe lintas-site), CSP target yang melarang script inline akan memblokir script bantu dan importmap (keterbatasan yang diterima di tiket ini).

## Selesai bila

- Guard: `go build ./internal/browserproxy/` sukses dan `go build ./...` sukses; `gofmt -l internal/browserproxy` kosong. Tanpa unit test.
- Hanya lima ownedPaths yang berubah (`git status` menunjukkan hanya berkas itu dari fitur ini).
- `NewHandler(s *Server) http.Handler` ada dengan signature tepat, validasi berurutan sessionId -> Host -> Origin -> allowlist.
- Header/cookie/redirect/HTML/WebSocket/halaman galat mengikuti seluruh langkah di atas; `helper.js` ter-embed dan sessionId tersuntik; tidak ada dependensi baru.

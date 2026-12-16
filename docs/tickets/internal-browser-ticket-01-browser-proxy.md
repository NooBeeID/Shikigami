---
id: internal-browser-ticket-01-browser-proxy
title: Browser proxy: reverse proxy loopback + tab browser dasar
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 1
depends_on: []
---
# Browser proxy: reverse proxy loopback + tab browser dasar

## Tujuan
Developer yang bekerja dengan agent harus berpindah ke browser luar untuk melihat hasil dev server (Vite, Next, Go). Epic ini membangun fondasi "browser internal": paket Go `internal/browserproxy` berupa reverse proxy loopback (port acak, token `sessionId` per tab, validasi Host/Origin, allowlist host) yang membuang header pemblokir iframe dan menyuntik script bantu, ditambah RPC `browser.open`/`browser.close` dan jenis tab `browser` minimal (address bar + iframe ke `proxyUrl`) yang bisa dibuka dari command palette.
Origin iframe (`127.0.0.1:<port>`) berbeda dari origin aplikasi Wails sehingga halaman yang diproksi terisolasi dari `window.go`/`window.runtime`. Epic ini adalah tiket pertama dan tidak bergantung pada tiket lain; tiket berikutnya (navigasi/persistensi, allowlist, deteksi, responsif, emulasi) membangun di atas titik ekstensinya.

## Hasil yang bisa dijalankan
Setelah tiket ini selesai (tiket pertama, tanpa tiket sebelumnya), `go build ./...` dan build frontend lulus, aplikasi berjalan, dan:
- Command palette punya aksi "Open URL in Browser". Memilihnya meminta URL (atau memakai input palette), lalu membuka tab `browser` di pane aktif.
- Tab browser menampilkan address bar dan iframe. Dengan dev server lokal berjalan (mis. Vite di `http://localhost:5173`), halaman tampil di dalam pane, termasuk asset (`/assets/x.js`), dan HMR WebSocket Vite tetap bekerja.
- Halaman yang mengirim `X-Frame-Options: DENY` atau CSP `frame-ancestors 'none'` tetap tampil di iframe.
- Mengetik host di luar allowlist (mis. `https://example.com`) menampilkan halaman galat penjelasan "host belum diizinkan", bukan meneruskan permintaan.
- URL non-http/https atau tidak valid ditolak dengan pesan galat di tab.
- Mengakses `http://127.0.0.1:<port>/p/...` tanpa `sessionId` valid (mis. dari `curl`) menghasilkan 403.
- Menutup tab browser memanggil `browser.close`; saat sesi terakhir ditutup, server proxy berhenti (port dilepas).
- Tab lain (terminal, file, dst.) tidak berubah perilaku.

## Batasan
In scope:
- Paket Go `internal/browserproxy`: tipe, Server (start/stop malas), session store, interface `Allowlist` + `DefaultAllowlist`, handler reverse proxy, rewrite header/cookie/HTML, WebSocket upgrade, script bantu (embed), halaman galat, helper IPC.
- `cmd/shikigamid/wire_browser.go` dengan `RegisterModule("browser", ...)` dan method `browser.open`, `browser.close`.
- Modul frontend `frontend/src/modules/browser/` (index, BrowserTab.svelte, client.ts) dengan slot `toolbar-extra` dan `viewport-wrapper`, aksi palette.
- Penambahan minimal pada file bersama (lihat Wiring).

Out of scope (tiket lain):
- Back/forward/reload/stop, riwayat navigasi, penerapan pesan `nav` dari script bantu ke address bar, persistensi `url` di layout, penangguhan iframe tab non-aktif, `openBrowserTab(url)` dengan dedupe publik (tiket 02). Di tiket ini tab hanya address bar + iframe; pesan `nav` boleh diabaikan oleh frontend.
- Penyimpanan allowlist, `browser.allowlist.get/set`, halaman pengaturan (tiket 03). Tiket ini hanya `DefaultAllowlist` hard-coded.
- Deteksi URL dev server dari terminal (tiket 04), toolbar responsif (tiket 05), `browser.profile.set`, UA/touch/DPR/console (tiket 06). Script bantu di tiket ini hanya melaporkan `nav` dan menulis ulang URL absolut-root; pesan `console`/`error` ditambahkan tiket 06.
- Mode web (`shikigamid --web`), DevTools, kontrol agent, cookie persisten lintas restart.
- Unit test, dependensi baru (gunakan stdlib Go: `net/http`, `net/http/httputil`, `golang.org/x/net/html` hanya bila sudah ada di `go.mod`; bila tidak, rewrite atribut memakai tokenisasi/regex sederhana).

## Kontrak
Disediakan:

1. IPC daemon (registry method lewat `RegisterModule`, pola `cmd/shikigamid/wire_docker.go`):
   - `browser.open {url: string}` -> `{sessionId: string, proxyUrl: string}`. `url` wajib skema `http`/`https` dan host non-kosong; selain itu galat IPC. Membuat sesi, memulai server bila belum jalan. `proxyUrl = http://127.0.0.1:<port>/p/<sessionId>/<host>/<path>`; `<host>` memuat port bila ada (mis. `localhost:5173`); bila skema `https`, sisipkan penanda skema pada segmen host (lihat Session.Target di bawah). `<path>` termasuk query dan fragment tidak dikirim ke server.
   - `browser.close {sessionId: string}` -> `{}`. Idempoten (sesi tidak ada tidak galat). Bila sesi terakhir ditutup, server berhenti.
   - Method `browser.allowlist.*` dan `browser.profile.set` BUKAN bagian tiket ini.

2. Go, paket `internal/browserproxy`:
   ```go
   type Session struct {
       ID     string   // 32 byte crypto/rand, base64url tanpa padding (>= 128 bit); bertindak sebagai token
       Target *url.URL // URL awal yang diminta (scheme + host[:port] + path)
   }
   type Allowlist interface { Allowed(host string) bool } // host = hostname[:port] atau hostname; bandingkan hostname saja (tanpa port), case-insensitive
   type DefaultAllowlist struct{}                         // mengizinkan localhost, 127.0.0.1, [::1] (juga ::1)
   func (DefaultAllowlist) Allowed(host string) bool
   type Server struct{ /* ... */ }
   func NewServer(al Allowlist) *Server
   func (s *Server) Open(rawURL string) (Session, string /*proxyUrl*/, error) // start malas
   func (s *Server) Close(sessionID string)                                    // stop saat sesi terakhir
   func (s *Server) Addr() string                                              // "127.0.0.1:<port>" atau "" bila berhenti
   func RegisterIPC(srv *ipc.Server, s *Server)                                // ipc.go: browser.open, browser.close
   ```
   Tiket 03 mengganti implementasi `Allowlist` tanpa mengubah handler; handler hanya memanggil `Allowed`. Server menerima `Allowlist` lewat `NewServer` (bukan global).

3. Bentuk URL proxy dan routing: `/p/<sessionId>/<hostSegment>/<path...>`. `hostSegment` = `host[:port]` untuk http, dan `host[:port]` dengan awalan `https~` bila target https (mis. `https~example.com`), diputuskan satu aturan konsisten di `session.go` dan dipakai pembentuk maupun parser. Handler menolak 403 bila `sessionId` tidak terdaftar.

4. Pesan `postMessage` dari script bantu ke frontend (JSON terstruktur; frontend wajib verifikasi `event.origin == origin proxy` dan `sessionId`):
   `{src:'shikigami-browser', sessionId, type:'nav', url, title}`. Tipe `console` dan `error` didefinisikan tiket 06; tiket ini hanya `nav`.

5. Frontend:
   - `registerPaneKind({kind:'browser', component: BrowserTab, titleFor})` di `frontend/src/modules/browser/index.ts`.
   - Field Tab: `url?: string` dan `sessionId?: string` (field `sessionId` sudah ada di `Tab`); tiket 02 menambah `browserConfig`.
   - Slot ekstensi di `BrowserTab.svelte`: `toolbar-extra` (di toolbar, setelah address bar) dan `viewport-wrapper` (membungkus iframe). Svelte 5: sediakan lewat snippet/prop opsional dengan default berupa render iframe polos; konsumen berikutnya (responsive/emulation) mengisinya.
   - `client.ts`: `openBrowser(url): Promise<{sessionId:string; proxyUrl:string}>` = `call('browser.open',{url})` dan `closeBrowser(sessionId)` = `call('browser.close',{sessionId})`, memakai `call` dari `frontend/src/lib/ipc.ts`.
   - Aksi palette `'Open URL in Browser'` lewat `registerPaletteAction` (`frontend/src/modules/palette/registry.ts`).

Dipakai (sudah ada): `RegisterModule`/`Deps` di `cmd/shikigamid/modules.go`, `ipc.Server` di `internal/ipc`, `registerPaneKind` di `modules/layout/registry.ts`, `registerPaletteAction`, `call` di `lib/ipc.ts`, `layout.openPane` di `lib/stores/layout`.

## Fitur

Urutan: `proxy-foundation` dikerjakan lebih dulu (tipe dan interface dipakai fitur lain). Setelah foundation selesai, `proxy-handler`, `browser-rpc-wiring`, dan `browser-tab-minimal-ui` bisa dikerjakan paralel karena file miliknya tidak beririsan, kecuali disebut sebaliknya di bawah. `browser-rpc-wiring` memanggil `Server.Open/Close` dan `Handler` secara kompilasi, jadi nama simbol harus mengikuti Kontrak.

### proxy-foundation: Foundation: tipe, Server lifecycle, Session store, interface Allowlist
Deskripsi: buat dasar paket `internal/browserproxy`.
- `types.go`: `Session{ID, Target}`, konstanta (batas HTML 10 MB `MaxHTMLBytes = 10 << 20`, prefix path `"/p/"`), galat sentinel (`ErrInvalidURL`, `ErrHostNotAllowed`).
- `session.go`: store sesi aman-konkurensi (`sync.Mutex` + map). `newSessionID()` dari `crypto/rand`. Fungsi `proxyURL(addr, sess)` membentuk `http://127.0.0.1:<port>/p/<sessionId>/<hostSegment>/<path>` dan `parseProxyPath(path)` -> `(sessionID, hostSegment, rest)` sebagai pasangan konsisten (aturan penanda `https~` di Kontrak butir 3).
- `allowlist.go`: interface `Allowlist` dan `DefaultAllowlist` (localhost, 127.0.0.1, `[::1]`/`::1`). Pencocokan memakai hostname tanpa port, case-insensitive, menangani literal IPv6 berkurung.
- `server.go`: `NewServer(al)`, `Open`, `Close`, `Addr`. Listener `net.Listen("tcp", "127.0.0.1:0")` (JANGAN `0.0.0.0` atau `localhost`), dimulai malas pada `Open` pertama, `http.Server` di goroutine, dihentikan (`Shutdown`/`Close`) saat sesi terakhir ditutup dan boleh start ulang pada `Open` berikutnya (port baru). `Open` memvalidasi URL (http/https, host non-kosong) dan mengembalikan `proxyUrl`. Server memasang `http.Handler` dari fitur `proxy-handler` lewat field/metode yang menerima handler; sampai handler tersedia, pakai handler stub yang mengembalikan 404 agar build lulus di tahap foundation.
Acceptance criteria:
- [ ] `go build ./...` lulus.
- [ ] `Open("http://localhost:5173/x?y=1")` mengembalikan `Session` dengan ID acak (>= 22 karakter base64url) dan `proxyUrl` berawalan `http://127.0.0.1:` serta memuat `/p/<id>/localhost:5173/x`.
- [ ] Listener hanya di `127.0.0.1`; `Addr()` kosong saat tidak ada sesi.
- [ ] Sesi pertama menyalakan server, `Close` pada sesi terakhir mematikannya; `Close` ID tak dikenal tidak panik.
- [ ] `DefaultAllowlist.Allowed` benar untuk `localhost`, `LOCALHOST:3000`, `127.0.0.1`, `[::1]`, `::1`, dan menolak `example.com`, `localhost.evil.com`, `127.0.0.1.nip.io`.
- [ ] URL `ftp://...`, `javascript:...`, kosong, atau tanpa host ditolak dengan `ErrInvalidURL`.
ownedPaths: `internal/browserproxy/types.go`, `internal/browserproxy/server.go`, `internal/browserproxy/session.go`, `internal/browserproxy/allowlist.go`.
Paralel: harus selesai lebih dulu dari fitur lain di epic ini (tipe/interface dipakai bersama). Hanya build, tanpa unit test.

### proxy-handler: Handler reverse proxy: validasi, rewrite header/cookie/HTML, WebSocket
Deskripsi: `http.Handler` di bawah `/p/<sessionId>/<hostSegment>/<path>`.
- Validasi masuk (urutan): (1) path berawalan `/p/`, parse `sessionId`; tidak terdaftar -> 403. (2) header `Host` harus persis `127.0.0.1:<port>` server; bila tidak -> 403 (anti DNS rebinding). (3) bila ada header `Origin`, host-nya harus `127.0.0.1:<port>`; bila tidak -> 403 (permintaan tanpa `Origin`, mis. navigasi iframe biasa, diizinkan). (4) `hostSegment` di-parse jadi skema+host; bila `Allowlist.Allowed(host)` false -> halaman galat HTML (status 403) yang menjelaskan host belum diizinkan dan cara menambah ke allowlist (teks, tanpa tautan ke fitur tiket 03).
- Permintaan keluar: `httputil.ReverseProxy` (atau manual) ke target; teruskan metode, body, header (buang `Origin`/`Referer` yang menunjuk proxy atau tulis ulang ke origin target agar dev server yang memeriksa Origin tetap menerima), set `Host` ke target. Jangan ikuti redirect otomatis (`CheckRedirect` kembalikan `ErrUseLastResponse` atau transport tanpa follow); tulis ulang saja. Dilarang meneruskan ke host di luar allowlist, termasuk via redirect: `Location` ke host non-allowlist tetap ditulis ulang ke proxy dan akan ditolak pada permintaan berikutnya.
- Respons: hapus `X-Frame-Options`; hapus atau ganti direktif `frame-ancestors` pada `Content-Security-Policy` (dan `-Report-Only`) sambil mempertahankan direktif lain; tulis ulang `Location` (absolut dan absolut-root) ke `/p/<sessionId>/<hostSegment>/...`; tulis ulang `Set-Cookie`: hapus `Domain`, ganti `Path` ke `/p/<sessionId>/`, hapus `Secure` bila perlu (origin proxy adalah http), hilangkan `SameSite=None` tanpa Secure yang bermasalah; turunkan `Content-Length` bila body disunting; hapus `Content-Encoding` setelah dekompresi (minta `Accept-Encoding: identity` ke target untuk HTML agar sederhana).
- HTML (`Content-Type: text/html`): baca dengan batas `MaxHTMLBytes`; bila lebih besar, dialirkan apa adanya tanpa sunting. Sisipkan di awal `<head>` (case-insensitive; bila tidak ada `<head>`, setelah `<html>`, atau di awal dokumen) tag `<base href="/p/<sessionId>/<hostSegment>/">` lalu `<script>` bantu inline (isi `helper.js` lewat `//go:embed`, dengan `sessionId` disuntik sebagai konstanta). Tulis ulang atribut `src`, `href`, `action` yang bernilai absolut-root (diawali `/` bukan `//`) menjadi `/p/<sessionId>/<hostSegment>/...`. Non-HTML dialirkan (`io.Copy` dengan flush) tanpa buffer penuh.
- WebSocket: bila `Connection: Upgrade` + `Upgrade: websocket`, lakukan validasi yang sama (sessionId, Host, Origin, allowlist), hijack koneksi, dial TCP/TLS ke target, teruskan request upgrade dan pipe dua arah (dua goroutine `io.Copy`), tutup keduanya saat salah satu selesai. Tanpa dependensi baru (tidak wajib gorilla/websocket). Dibutuhkan agar HMR Vite jalan; path WS klien `/` + token dsb. diselesaikan lewat penulisan ulang URL oleh script bantu.
- `helper.js` (embed): (a) laporkan navigasi: kirim `parent.postMessage({src:'shikigami-browser', sessionId, type:'nav', url, title}, '*')` saat load, `history.pushState/replaceState`, `popstate`, `hashchange`, dan perubahan `document.title`; `url` dilaporkan sebagai URL asli target (hapus prefiks `/p/<sessionId>/<hostSegment>`), bukan URL proxy. (b) tulis ulang URL absolut-root pada `fetch`, `XMLHttpRequest.open`, `new WebSocket`, `EventSource`, `window.open`, serta klik/submit yang menuju path absolut-root, dengan menambahkan prefiks `/p/<sessionId>/<hostSegment>`. Jangan menulis ulang URL yang sudah berprefiks. Script tidak boleh membocorkan apa pun ke `window.parent` selain pesan terstruktur itu.
- `errorpage.go`: fungsi yang merender halaman galat HTML sederhana (host ditolak, target tak terjangkau/502, sesi tidak valid) dengan escaping HTML penuh pada nilai yang ditampilkan.
Acceptance criteria:
- [ ] `go build ./...` lulus.
- [ ] Permintaan tanpa sessionId valid ke `/p/...` -> 403; path di luar `/p/` -> 404/403, tidak pernah meneruskan ke luar.
- [ ] `Host` atau `Origin` selain `127.0.0.1:<port>` -> 403.
- [ ] Target di luar allowlist -> halaman galat penjelasan, tidak ada koneksi keluar ke host itu.
- [ ] Respons target dengan `X-Frame-Options: DENY` dan `CSP: frame-ancestors 'none'; img-src *` tampil di iframe (XFO hilang, `frame-ancestors` hilang, `img-src *` tetap).
- [ ] Redirect 302 `Location: /login` dari `localhost:5173` menjadi `/p/<id>/localhost:5173/login`; `Set-Cookie: a=b; Path=/; Domain=localhost` menjadi `Path=/p/<id>/` tanpa Domain.
- [ ] HTML dengan/tanpa `<head>`, huruf besar `<HEAD>`, dan atribut `src="/assets/x.js"` tersunting benar (script bantu dan `<base>` di awal head, atribut ditulis ulang); HTML > 10 MB dialirkan tanpa sunting.
- [ ] Aset non-HTML (JS, gambar besar) dialirkan tanpa buffer penuh.
- [ ] WebSocket upgrade ke dev server (Vite HMR) tersambung dan pesan mengalir dua arah.
- [ ] Nilai dari target yang ditampilkan di halaman galat di-escape (tidak ada XSS refleksi).
ownedPaths: `internal/browserproxy/handler.go`, `internal/browserproxy/rewrite.go`, `internal/browserproxy/ws.go`, `internal/browserproxy/helper.js`, `internal/browserproxy/errorpage.go`.
Paralel: bergantung pada tipe/fungsi dari `proxy-foundation` (parser path, Allowlist, Session store); setelah itu paralel dengan `browser-rpc-wiring` dan `browser-tab-minimal-ui`. Hubungkan handler ke `Server` lewat konstruktor `NewHandler(...)` yang dipanggil dari `server.go`; bila perlu perubahan kecil di `server.go`, koordinasikan sebagai bagian Wiring, bukan edit paralel.

### browser-rpc-wiring: Wiring daemon: modul browser dan RPC browser.open/close
Deskripsi: `cmd/shikigamid/wire_browser.go` mengikuti pola `wire_docker.go`:
```go
func init() {
    RegisterModule("browser", func(srv *ipc.Server, d *Deps) {
        browserproxy.RegisterIPC(srv, browserproxy.NewServer(browserproxy.DefaultAllowlist{}))
    })
}
```
`internal/browserproxy/ipc.go`: `RegisterIPC(srv, s)` mendaftarkan `browser.open` (parse `{url}`, validasi, `s.Open`, kembalikan `{sessionId, proxyUrl}`; galat validasi jadi galat IPC berpesan jelas) dan `browser.close` (`{sessionId}` -> `{}`). Ikuti cara `internal/docker` mendaftarkan method (`srv.Handle`/sejenisnya; baca `internal/docker/ipc.go` dan `internal/ipc` untuk signature tepat). Pastikan server dihentikan bersih saat daemon berhenti bila ada hook shutdown di `Deps` (opsional).
Acceptance criteria:
- [ ] `go build ./...` lulus.
- [ ] Daemon menyala; method `browser.open` dengan `{url:"http://localhost:5173"}` mengembalikan `sessionId` dan `proxyUrl` valid.
- [ ] `browser.open` dengan `ftp://x`, string kosong, atau tanpa host mengembalikan galat, bukan sesi.
- [ ] `browser.close` dua kali dengan ID sama sukses (idempoten); setelah sesi terakhir ditutup port proxy tidak lagi mendengarkan.
- [ ] Modul lain di daemon tidak terpengaruh (daftar method lain tidak berubah).
ownedPaths: `cmd/shikigamid/wire_browser.go`, `internal/browserproxy/ipc.go`.
Paralel: bisa paralel dengan `proxy-handler` dan `browser-tab-minimal-ui` setelah `proxy-foundation`, asalkan signature di Kontrak dipatuhi.

### browser-tab-minimal-ui: Tab browser minimal di UI + aksi palette
Deskripsi: modul `frontend/src/modules/browser/` (otomatis dimuat lewat `import.meta.glob('./modules/*/index.ts')` di `main.ts`).
- `client.ts`: `openBrowser`, `closeBrowser` (Kontrak butir 5) dengan tipe hasil.
- `index.ts`: `registerPaneKind({kind:'browser', component: BrowserTab, titleFor: (t) => hostDariUrl(t.url) || t.title || 'Browser'})` dan `registerPaletteAction({id:'browser.open-url', title:'Open URL in Browser', keywords:['browser','url','web','localhost','preview'], run})`. `run` meminta URL (pakai `window.prompt` bila tidak ada UI input palette berikutnya; default `http://localhost:`), lalu `layout.openPane({kind:'browser', url, title})`. Pola panggil `layout.openPane` sama dengan `docker/DockerPanel.svelte`.
- `BrowserTab.svelte` (props `{pane, paneId, visible}` sesuai `PaneKindSpec`): address bar (input + tombol Go; Enter memuat), pada mount/Go memanggil `openBrowser(url)` lalu menyimpan `sessionId` dan `proxyUrl` di state lokal dan merender `<iframe src={proxyUrl}>` (sandbox: `allow-scripts allow-same-origin allow-forms allow-popups allow-modals`; origin proxy berbeda sehingga `allow-same-origin` aman); tampilkan galat (teks jelas) bila `openBrowser` gagal atau URL tak valid; ganti URL pada address bar menutup sesi lama (`closeBrowser`) sebelum membuka sesi baru; panggil `closeBrowser(sessionId)` pada `onDestroy` (tab ditutup). Normalisasi input tanpa skema ("localhost:5173" -> `http://localhost:5173`). Iframe memakai kelas yang tidak mengganggu zoom/fokus/drag&drop pane lain (jangan menangkap keyboard di luar pane; ikuti pola pane lain untuk `visible`).
- Slot: `toolbar-extra` (setelah address bar) dan `viewport-wrapper` (membungkus iframe; default render iframe penuh ukuran kontainer). Terapkan sebagai prop snippet opsional (Svelte 5) sehingga tiket 02/05/06 bisa mengisinya tanpa mengubah struktur dasar.
- Handler `message` window untuk `nav`: terdaftar dengan verifikasi `event.origin == new URL(proxyUrl).origin` dan `data.src === 'shikigami-browser'` dan `data.sessionId === sessionId`; pesan lain diabaikan. Tiket ini hanya memperbarui `title` bila ada; penerapan ke address bar/riwayat milik tiket 02.
Acceptance criteria:
- [ ] Build frontend lulus (`npm run build` di `frontend/`).
- [ ] Aksi "Open URL in Browser" muncul di palette dan membuka tab `browser`.
- [ ] Tab memuat dev server lokal di iframe; galat IPC (host tak valid/proxy gagal) ditampilkan di tab.
- [ ] Menutup tab memanggil `browser.close`.
- [ ] Pesan `postMessage` dari origin atau `sessionId` yang tidak cocok diabaikan.
- [ ] Slot `toolbar-extra` dan `viewport-wrapper` ada dan terdokumentasi lewat komentar singkat di komponen.
ownedPaths: `frontend/src/modules/browser/index.ts`, `frontend/src/modules/browser/BrowserTab.svelte`, `frontend/src/modules/browser/client.ts`.
Paralel: bisa paralel dengan `proxy-handler` dan `browser-rpc-wiring` (hanya bergantung pada nama method IPC di Kontrak). Edit file bersama `layout/model.ts` dilakukan di Wiring, bukan di fitur ini.

## Path yang dimiliki
Hanya path berikut yang boleh disentuh (di luar penambahan minimal di Wiring):
- `internal/browserproxy/` (types.go, server.go, session.go, allowlist.go, handler.go, rewrite.go, ws.go, helper.js, errorpage.go, ipc.go)
- `cmd/shikigamid/wire_browser.go`
- `frontend/src/modules/browser/` (index.ts, BrowserTab.svelte, client.ts)

## Wiring
Langkah penutup tiket ini, memastikan semuanya tersambung dan terlihat di aplikasi tanpa bergantung pada tiket lain:
1. Daemon: `wire_browser.go` otomatis aktif lewat `init()` + `RegisterModule("browser", ...)` (pola `wire_docker.go`); tidak ada edit di `main.go`. Pastikan `server.go` memasang handler dari `proxy-handler` (ganti handler stub foundation dengan `NewHandler(...)`).
2. Frontend: `frontend/src/modules/browser/index.ts` otomatis dimuat oleh `import.meta.glob('./modules/*/index.ts', { eager: true })` di `frontend/src/main.ts`; tidak ada edit di `main.ts`.
3. Edit file bersama (penambahan minimal, sebut eksplisit di PR/commit):
   - `frontend/src/modules/layout/model.ts`: tambahkan literal `'browser'` ke union `PaneKind`; tambahkan field opsional `url?: string` pada `Tab` (dan pada `NewLeaf`/tipe leaf baru bila terpisah; `sessionId` sudah ada); tambahkan satu baris dedupe di `sameContent`: `if (nl.kind === 'browser') return t.kind === 'browser' && nl.url !== undefined && t.url === nl.url;` sebelum cabang generik `sessionId`/`filePath`, agar membuka URL yang sama mengaktifkan tab yang ada. Tidak ada perubahan lain pada file itu, dan tidak mengubah perilaku jenis tab lain.
   - Tidak ada edit pada `TerminalTab.svelte` atau `settings/pages.ts` di tiket ini.
4. Verifikasi manual alur penuh: jalankan app, jalankan dev server (mis. `npm run dev` Vite), buka palette -> "Open URL in Browser" -> `http://localhost:5173`; halaman tampil, HMR bekerja (ubah file, halaman update); coba `https://example.com` -> halaman galat host tidak diizinkan; tutup tab -> `browser.close` terpanggil dan port proxy berhenti.

## Guard
Cukup build berhasil, tanpa unit test:
- `go build ./...` (dari root repo) lulus.
- Build frontend lulus (`npm run build` di `frontend/`, termasuk `svelte-check` bila sudah menjadi bagian skrip build).
- Aplikasi dapat dijalankan dan alur manual di Wiring langkah 4 berjalan.

# Plan: Profil emulasi di proxy dan script bantu

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-06-browser-emulation.md` (`internal-browser-ticket-06-browser-emulation`)
- Fitur: `emulation-proxy-helper` (sisi Go)
- ownedPaths: `internal/browserproxy/emulation.go`, `internal/browserproxy/helper_emulation.js`
- Depends on foundation: ya (`emulation-foundation`, plan `00-foundation.md`). Foundation sudah membuat versi awal kedua berkas, field `Server.emu`, `rewriteCtx.emuScript`, dan titik panggilan di `handler.go`/`ws.go`/`server.go`/`wire_browser.go`. Bila kedua berkas belum ada di working tree saat mulai, buat sebagai berkas baru dengan simbol persis kontrak di bawah; jangan menyentuh file bersama untuk mengakalinya.

## Tujuan

Mengisi `emulation.go` dan `helper_emulation.js` secara penuh: profil emulasi per sesi (UA, touch, DPR) dengan validasi, penimpaan header `User-Agent` pada request keluar (termasuk WebSocket), penyuntikan script bantu emulasi dengan konfigurasi JSON yang aman, RPC `browser.profile.set`, serta di sisi halaman: override `navigator.userAgent/appVersion/platform`, `maxTouchPoints`, `ontouchstart`, `devicePixelRatio`, terjemahan mouse ke touch event, dan penerusan console/galat lewat `postMessage` terstruktur. Seluruh isi stub Foundation ditimpa; semua simbol kontrak overview bagian 2.2 dipertahankan dengan signature identik.

## Path yang dimiliki

HANYA path ini yang boleh disentuh:

- `internal/browserproxy/emulation.go`
- `internal/browserproxy/helper_emulation.js`

Dilarang menyentuh: `server.go`, `handler.go`, `rewrite.go`, `ws.go`, `session.go`, `ipc.go`, `allowlist*.go`, `helper.js`, `errorpage.go`, `cmd/shikigamid/*` (termasuk `wire_browser.go`), seluruh `frontend/`, dan path fitur `emulation-console-ui`. Bila butuh perubahan di luar ownedPaths, tulis di catatan hasil, jangan diedit.

## Kontrak

Rujukan utama: `overview.md` bagian 2.1 (IPC) dan 2.2 (Go + pesan postMessage). Ringkasan konkret yang HARUS disediakan di `emulation.go` (package `browserproxy`):

```go
type Profile struct { UserAgent string; Touch bool; DPR float64 }
func (p Profile) IsZero() bool

var ErrSessionNotFound = errors.New("browserproxy: sesi tidak dikenal")
var ErrInvalidProfile  = errors.New("browserproxy: profil emulasi tidak valid")

type profileStore struct { mu sync.RWMutex; m map[string]Profile } // nilai nol siap pakai
func (ps *profileStore) set(sessionID string, p Profile)  // zero = hapus
func (ps *profileStore) get(sessionID string) (Profile, bool)
func (ps *profileStore) delete(sessionID string)

func validateProfile(p Profile) error
func (s *Server) SetProfile(sessionId string, p Profile) error
func (s *Server) profileFor(sessionId string) (Profile, bool)
func (s *Server) applyProfileHeaders(r *http.Request, sessionId string)
func (s *Server) applyProfileToHeader(h http.Header, sessionId string)
func (s *Server) emulationInject(sessionId string) string
func RegisterEmulationIPC(srv *ipc.Server, s *Server)
```

Dipakai (sudah ada, jangan diubah): `Server.emu` (field `profileStore`, ditambah Foundation), `Server.lookupSession(id)`, `ipc.Server.Register`, `ipc.Errorf(ipc.ErrInvalidParams|ErrNotFound|ErrInternal, ...)`. Pemanggil yang disambung Foundation: `handler.go` memanggil `applyProfileHeaders` dan `emulationInject`; `ws.go` memanggil `applyProfileToHeader`; `server.go` `Close` memanggil `s.emu.delete`; `wire_browser.go` memanggil `RegisterEmulationIPC`.

IPC `browser.profile.set {sessionId, userAgent?, touch?, dpr?} -> {}` sesuai overview 2.1 (sessionId kosong -> `ErrInvalidParams`; tak dikenal -> `ErrNotFound` "sesi tidak dikenal"; semua field zero = hapus emulasi; dpr di (0,5] bukan NaN/Inf; UA maks 512 rune tanpa karakter kontrol).

Pesan postMessage helper -> frontend (persis, dikirim `parent.postMessage(msg, '*')`):

```
{src:'shikigami-browser', sessionId, type:'console', level:'log'|'warn'|'error', args:string[]}
{src:'shikigami-browser', sessionId, type:'error', message:string, stack:string}
```

Placeholder konfigurasi di `helper_emulation.js`: tepat satu literal `__SHIKIGAMI_EMU_CONFIG__` sebagai ekspresi objek (`var CFG = __SHIKIGAMI_EMU_CONFIG__;`). Jangan menaruh string placeholder itu di komentar atau tempat lain di berkas (substitusi `strings.Replace` harus mengenai tepat satu kemunculan).

## Langkah

### 1. `emulation.go`: kerangka, tipe, store

1. Impor: `_ "embed"`, `context`, `encoding/json`, `errors`, `fmt`, `math`, `net/http`, `strings`, `sync`, `unicode/utf8`, `github.com/NooBeeID/shikigami/internal/ipc`.
2. Pertahankan `//go:embed helper_emulation.js` -> `var helperEmulationJS string` (jangan dobel bila sudah ada dari Foundation; timpa seluruh berkas dengan satu sumber kebenaran).
3. `Profile`, `IsZero()` (`UserAgent == "" && !Touch && DPR == 0`), dua `Err...` persis kontrak.
4. `profileStore`: `set` (kunci lock penuh; bila `p.IsZero()` -> `delete(ps.m, id)`; bila tidak, buat map malas lalu simpan), `get` (RLock; map nil aman), `delete` (lock; map nil aman).

### 2. `emulation.go`: validasi

`validateProfile(p Profile) error`, semua galat dibungkus `fmt.Errorf("%w: <alasan Indonesia>", ErrInvalidProfile)`:
- `p.DPR != 0`: tolak bila `math.IsNaN`/`math.IsInf(.,0)`, atau `p.DPR <= 0` (negatif), atau `p.DPR > 5` ("dpr harus lebih dari 0 dan maksimal 5").
- `p.UserAgent != ""`: tolak bila `utf8.RuneCountInString > 512`; tolak bila ada rune `< 0x20` atau `== 0x7f` (mencakup CR/LF dan tab). Tolak juga UTF-8 tidak valid (`!utf8.ValidString`).
- Profil zero lolos.

### 3. `emulation.go`: SetProfile, profileFor, header

- `SetProfile`: `validateProfile` dulu (kembalikan apa adanya); lalu `if _, ok := s.lookupSession(sessionId); !ok { return fmt.Errorf("%w", ErrSessionNotFound) }` (cek signature kembalian `lookupSession` di `server.go` dan sesuaikan pola pemanggilan; jangan ubah `server.go`); `s.emu.set(sessionId, p)`; `return nil`.
- `profileFor`: `return s.emu.get(sessionId)`.
- `applyProfileHeaders(r, sessionId)`: guard `r == nil` -> return; panggil `s.applyProfileToHeader(r.Header, sessionId)`. Bila `r.Header == nil`, jangan panic (guard di fungsi berikut).
- `applyProfileToHeader(h, sessionId)`: guard `h == nil`; `p, ok := s.profileFor(sessionId)`; bila `ok && p.UserAgent != ""` -> `h.Set("User-Agent", p.UserAgent)`. Tanpa profil: header klien asli tidak disentuh. Karena `ws.go` menulis header manual dari `hdr`, cukup mengubah `hdr`.

### 4. `emulation.go`: emulationInject

`func (s *Server) emulationInject(sessionId string) string`:
1. Bangun config: `map`/struct dengan `sessionId` selalu ada; `userAgent` bila non-kosong; `touch` bila true; `dpr` bila != 0 (pakai struct dengan tag `json:"...,omitempty"`; `Touch bool omitempty`, `DPR float64 omitempty`).
2. `json.Marshal` (encoder default sudah meng-escape `<`, `>`, `&`). Bila galat, fallback ke `{"sessionId":<marshal sessionId>}`; bila itu juga gagal pakai `{}`. Jangan panic.
3. Escape tambahan pada hasil string berurutan: `</` -> `<\/`, `<!--` -> `<\!--`, `-->` -> `--\>`, U+2028 -> ` `, U+2029 -> ` ` (di JSON string, ` ` adalah escape sah; pastikan memakai literal escape tekstual ` `, bukan karakter aslinya). Escape `<\!--` dan `--\>` sah di dalam string JS/JSON literal karena `\!` dan `\>` dievaluasi sebagai karakter itu sendiri di JS; hasilnya objek JS yang sama.
4. Ganti placeholder: `strings.Replace(helperEmulationJS, "__SHIKIGAMI_EMU_CONFIG__", cfgJSON, 1)`. Gunakan `strings.Replace` (bukan `fmt`/template) dan callback-free sehingga `$` dalam nilai tidak ditafsirkan.
5. Karena isi `helperEmulationJS` sendiri tidak boleh mengandung `</script` (periksa saat menulis JS), kembalikan `"<script>" + js + "</script>"`. SELALU mengembalikan string non-kosong, termasuk saat profil kosong (agar console forwarding aktif).

### 5. `emulation.go`: RegisterEmulationIPC

```go
type profileSetParams struct {
    SessionID string   `json:"sessionId"`
    UserAgent string   `json:"userAgent"`
    Touch     bool     `json:"touch"`
    DPR       float64  `json:"dpr"`
}
```
`srv.Register("browser.profile.set", func(ctx context.Context, params json.RawMessage) (any, error) {...})`:
- `len(params)==0` atau `json.Unmarshal` gagal -> `ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"sessionId\": string, \"userAgent\"?: string, \"touch\"?: boolean, \"dpr\"?: number}")`. (Catatan: `null` pada field opsional diterima sebagai zero oleh decoder; `dpr` string/boolean di JSON akan gagal unmarshal -> invalid params, itu benar.)
- `SessionID == ""` -> `ErrInvalidParams` ("sessionId wajib").
- Panggil `s.SetProfile(p.SessionID, Profile{...})`: `errors.Is(err, ErrSessionNotFound)` -> `ipc.Errorf(ipc.ErrNotFound, "sesi tidak dikenal")`; `errors.Is(err, ErrInvalidProfile)` -> `ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())`; lainnya -> `ErrInternal`.
- Urutan cek: sessionId kosong -> validasi profil -> sesi tak dikenal boleh keduanya, tetapi untuk deterministik, `SetProfile` memvalidasi sebelum lookup (sesuai langkah 3).
- Sukses: `return struct{}{}, nil` (serialisasi `{}`).
- Satu-satunya pemanggilan `Register` untuk method ini; jangan mendaftarkan method lain.

### 6. `helper_emulation.js`

Timpa seluruh stub. Satu IIFE dibungkus `try { ... } catch (e) {}` terluar; tiap bagian di dalamnya punya try/catch sendiri sehingga satu kegagalan tidak membatalkan yang lain. ES5-compatible (`var`, fungsi biasa) cukup. Tanpa `</script` di dalam berkas. Struktur:

1. `var CFG = __SHIKIGAMI_EMU_CONFIG__;` (satu-satunya kemunculan placeholder). Lalu `var SID = String(CFG.sessionId || '');`. Guard idempotensi: `if (window.__shikigamiEmu) return; window.__shikigamiEmu = true;` (defineProperty non-enumerable bila memungkinkan, dalam try).
2. Helper `defGetter(obj, name, getter)`: `Object.defineProperty(obj, name, {get: getter, set: undefined?, configurable: true, enumerable: true})` dalam try/catch (jangan menggunakan setter yang melempar).
3. **UA** (bila `typeof CFG.userAgent === 'string' && CFG.userAgent`):
   - `Navigator.prototype` getter `userAgent` -> `CFG.userAgent`.
   - `appVersion`: turunkan dari UA dengan menghapus awalan `Mozilla/` (`ua.replace(/^Mozilla\//, '')`).
   - `platform`: heuristik dari UA: `/iPhone|iPad|iPod/` -> `'iPhone'`/`'iPad'` sesuai yang cocok; `/Android/` -> `'Linux armv81'`; `/Macintosh|Mac OS X/` -> `'MacIntel'`; `/Windows/` -> `'Win32'`; `/Linux|X11/` -> `'Linux x86_64'`; selain itu biarkan asli (tidak di-override).
   - Jangan override `userAgentData` (di luar lingkup); biarkan.
4. **DPR** (bila `typeof CFG.dpr === 'number' && CFG.dpr > 0`): `defGetter(window, 'devicePixelRatio', function(){ return CFG.dpr; })`.
5. **Touch** (bila `CFG.touch === true`):
   - `defGetter(Navigator.prototype, 'maxTouchPoints', () => 5)`.
   - `ontouchstart`: definisikan properti accessor pada `window` dan `Document.prototype`/`document` (nilai awal `null`, simpan handler; getter mengembalikan handler tersimpan, setter menyimpan dan memasang `addEventListener('touchstart', ...)` sekali per handler). Cukup agar `'ontouchstart' in window` true dan `window.ontouchstart = fn` berfungsi. Hindari mendefinisikan bila sudah `'ontouchstart' in window` (mis. engine sudah mendukung).
   - Terjemahan mouse -> touch, hanya bila `typeof Touch === 'function' && typeof TouchEvent === 'function'` (selain itu lewati diam-diam). Listener di `document` fase capture, `passive: true` untuk `mousedown`, `mousemove`, `mouseup`:
     - `mousedown` dengan `e.button === 0` (dan `e.isTrusted`, abaikan event sintetis buatan sendiri): set `down = true`, `target = e.target`, kirim `touchstart`.
     - `mousemove` saat `down`: kirim `touchmove` ke `target` yang sama.
     - `mouseup` saat `down` (listener juga di `window` agar mouse yang dilepas di luar jendela tetap menutup): kirim `touchend` (touches kosong; `changedTouches` berisi touch), set `down = false`.
     - Pembuatan: `new Touch({identifier: 1, target, clientX, clientY, screenX, screenY, pageX, pageY, radiusX: 1, radiusY: 1, force: 1})`; `new TouchEvent(type, {bubbles: true, cancelable: true, composed: true, touches: type==='touchend' ? [] : [t], targetTouches: sama, changedTouches: [t]})`; `target.dispatchEvent(ev)`. Seluruh dispatch dalam try/catch. Bila `target` tidak lagi terpasang di dokumen, lewati.
     - Jangan memanggil `preventDefault` pada mouse event; `click` tetap berjalan normal. Tanpa touch aktif: tidak ada listener sama sekali (tidak ada touch event).
6. **Console forwarding** (selalu aktif, terlepas dari profil):
   - Konstanta: `MAX_ARGS = 20`, `MAX_ARG_LEN = 2000`, `MAX_PER_SEC = 100`.
   - `safeStr(v)`: `string` -> apa adanya; `undefined` -> `'undefined'`; `Error` (atau objek dengan `stack`/`message` string) -> `stack || (name + ': ' + message)`; `function` -> `String(v)` dalam try; objek -> `JSON.stringify` dengan replacer sirkular (`WeakSet`; nilai berulang -> `'[Circular]'`; `bigint` -> `String`), fallback `String(v)` lalu `'[unserializable]'`; semuanya dalam try/catch dan dipotong ke `MAX_ARG_LEN` (+ `'...'` bila terpotong). Batasi kedalaman/ukuran kerja wajar (JSON.stringify sudah memotong hasil; potong sesudahnya).
   - Pembatas laju: jendela 1 detik (`Date.now()`); hitung pesan terkirim di jendela; bila melebihi `MAX_PER_SEC`, buang dan tambah `dropped`; saat jendela berikutnya dimulai atau pada pesan pertama sesudahnya, bila `dropped > 0` kirim SATU entri `{type:'console', level:'warn', args:['[shikigami] N pesan console dibuang (batas laju)']}` (entri ringkasan ini tidak dihitung terhadap batas berikutnya untuk menghindari rekursi tak berujung) lalu reset. Berlaku untuk pesan `console` maupun `error`.
   - `send(msg)`: `msg.src='shikigami-browser'; msg.sessionId=SID;` `window.parent.postMessage(msg, '*')` dalam try/catch; jangan kirim bila `window.parent === window` (tidak di iframe). Hanya objek terstruktur ini; JANGAN menyentuh `window.go`/`window.runtime`/`wails`.
   - Bungkus `console.log`, `console.warn`, `console.error` (level sama dengan nama): simpan `orig = console[level]`; ganti dengan fungsi yang LEBIH DULU memanggil `orig.apply(console, arguments)` (log asli tetap muncul; dibungkus try/catch dan galatnya tidak menggagalkan forwarding), lalu mengirim `args` = `Array.prototype.slice.call(arguments, 0, MAX_ARGS).map(safeStr)`. Tidak rekursi: bila forwarding sedang berjalan (flag `busy`), lewati forwarding.
   - `window.addEventListener('error', fn)`: `message = e.message || (e.error && e.error.message) || 'Error'`, `stack = (e.error && e.error.stack) || (e.filename ? e.filename + ':' + e.lineno + ':' + e.colno : '')`; kirim `{type:'error', message, stack}` (dipotong `MAX_ARG_LEN`). Abaikan event galat resource (`e.target !== window` dan tanpa `e.message`).
   - `window.addEventListener('unhandledrejection', fn)`: `r = e.reason`; `message = (r && r.message) ? String(r.message) : safeStr(r)`, awalan `'Unhandled rejection: '`; `stack = (r && r.stack) ? String(r.stack) : ''`; kirim `{type:'error', ...}`.
7. Pastikan seluruh berkas tidak mengakses `window.go`, `window.runtime`, `localStorage` frontend, dan tidak mendaftarkan `message` listener (helper hanya mengirim).

### 7. Verifikasi lokal (tanpa unit test)

- `gofmt -l internal/browserproxy` kosong.
- `go build ./...` lulus.
- `go vet ./internal/browserproxy/` (informatif).
- Periksa berkas JS: `grep -c "__SHIKIGAMI_EMU_CONFIG__" internal/browserproxy/helper_emulation.js` = 1 dan tidak ada `</script` di dalamnya. Bila `node` tersedia, `node --check internal/browserproxy/helper_emulation.js` setelah mengganti placeholder sementara di salinan di luar repo (scratch), bukan di repo.
- Pastikan tidak ada komentar `STUB` tersisa di kedua berkas.

## Perubahan

- Diubah (menimpa stub Foundation): `internal/browserproxy/emulation.go`
- Diubah (menimpa stub Foundation): `internal/browserproxy/helper_emulation.js`
- Tidak ada file lain dibuat atau diubah. Tidak ada dependensi baru, tidak ada unit test.

## Wiring

Fitur ini hanya mengekspos; penyambungan sudah/akan dilakukan Foundation dan langkah Wiring, BUKAN di sini:

- `RegisterEmulationIPC(srv *ipc.Server, s *Server)` untuk dipanggil `cmd/shikigamid/wire_browser.go` (satu baris, ditambah Foundation) setelah `RegisterIPC`.
- `(*Server).applyProfileHeaders` untuk `handler.go` `serveHTTP`; `(*Server).applyProfileToHeader` untuk `ws.go`.
- `(*Server).emulationInject` untuk `handler.go` (`c.emuScript = ...`) sebelum `editHTML`; `editHTML` menambahkannya setelah script bantu dasar.
- `(*Server).SetProfile` untuk pemanggil Go lain bila ada; `profileStore.delete` dipanggil `Server.Close` (Foundation).
- Wiring memverifikasi: tidak ada komentar `STUB` tersisa, `browser.profile.set` terdaftar sekali, nama simbol cocok. Mismatch nama simbol diperbaiki seminimal mungkin di sisi pemanggil oleh Wiring.

## Selesai bila

- `go build ./...` lulus (guard utama; tanpa unit test); `gofmt -l internal/browserproxy` kosong.
- Semua simbol kontrak overview 2.2 ada dengan signature persis; tidak ada `STUB` tersisa di dua berkas milik.
- `browser.profile.set`: sukses `{}`; sessionId kosong -> invalid params; sesi tak dikenal -> not found; dpr di luar (0,5]/NaN/Inf dan UA >512 rune atau berisi karakter kontrol (CR/LF) ditolak; semua field kosong menghapus profil.
- Dengan profil UA, header `User-Agent` request keluar (HTTP dan WebSocket lewat `applyProfileToHeader`) memakai UA profil; tanpa profil header klien tidak berubah.
- `emulationInject` selalu mengembalikan `<script>...</script>` non-kosong dengan konfigurasi JSON ter-escape aman (`</`, `<!--`, `-->`, U+2028/2029); placeholder diganti tepat sekali.
- `helper_emulation.js` mengimplementasikan override UA/appVersion/platform, maxTouchPoints, ontouchstart, devicePixelRatio, terjemahan mouse -> touch (hanya saat touch aktif dan konstruktor tersedia), console forwarding + `error`/`unhandledrejection` sesuai format pesan kontrak, batas 20 argumen / 2000 karakter / 100 pesan per detik dengan satu `warn` ringkasan, argumen sirkular aman, semua dalam try/catch, log asli tetap tampil, tanpa akses bridge Wails.
- Tidak ada file di luar ownedPaths yang diubah.

package webui

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gorilla/websocket"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

type env struct {
	t     *testing.T
	ts    *httptest.Server
	srv   *Server
	ipc   *ipc.Server
	token string
	dir   string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "ipc.sock"), slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = is.Serve(ctx) }()
	t.Cleanup(cancel)

	static := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>ui</title>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	s, err := New(Options{Addr: "127.0.0.1:0", DataDir: dir, IPC: is, Static: static, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	tok, _, _ := ReadToken(dir)
	return &env{t: t, ts: ts, srv: s, ipc: is, token: tok, dir: dir}
}

func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (e *env) login(c *http.Client, token string) int {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/api/login", strings.NewReader(`{"token":"`+token+`"}`))
	resp, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (e *env) dialWS(c *http.Client, origin string) (*websocket.Conn, *http.Response, error) {
	u, _ := url.Parse(e.ts.URL)
	hdr := http.Header{}
	if origin != "" {
		hdr.Set("Origin", origin)
	}
	for _, ck := range c.Jar.Cookies(u) {
		hdr.Add("Cookie", ck.Name+"="+ck.Value)
	}
	d := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	return d.Dial("ws"+strings.TrimPrefix(e.ts.URL, "http")+"/ws", hdr)
}

func TestTokenCreatedWith0600AndStable(t *testing.T) {
	e := newEnv(t)
	if len(e.token) < 40 {
		t.Fatalf("token terlalu pendek: %q", e.token)
	}
	again, err := LoadOrCreateToken(e.dir)
	if err != nil || again != e.token {
		t.Fatalf("token harus stabil: %q vs %q (%v)", again, e.token, err)
	}
}

func TestStaticAndSecurityHeaders(t *testing.T) {
	e := newEnv(t)
	resp, err := http.Get(e.ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("header keamanan kurang: %v", resp.Header)
	}
	r2, err := http.Get(e.ts.URL + "/some/spa/route")
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != 200 {
		t.Fatalf("rute SPA harus jatuh ke index: %d", r2.StatusCode)
	}
	r3, err := http.Get(e.ts.URL + "/assets/missing.js")
	if err != nil {
		t.Fatal(err)
	}
	defer r3.Body.Close()
	if r3.StatusCode != 404 {
		t.Fatalf("aset hilang harus 404: %d", r3.StatusCode)
	}
}

func TestSessionLoginLogout(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	resp, _ := c.Get(e.ts.URL + "/api/session")
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("sebelum login harus 401: %d", resp.StatusCode)
	}
	if code := e.login(c, "salah"); code != 401 {
		t.Fatalf("token salah harus 401: %d", code)
	}
	if code := e.login(c, e.token); code != 200 {
		t.Fatalf("token benar harus 200: %d", code)
	}
	u, _ := url.Parse(e.ts.URL)
	var ck *http.Cookie
	for _, x := range c.Jar.Cookies(u) {
		if x.Name == cookieName {
			ck = x
		}
	}
	if ck == nil {
		t.Fatal("cookie sesi tidak diset")
	}
	resp, _ = c.Get(e.ts.URL + "/api/session")
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("setelah login harus 200: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/api/logout", nil)
	resp, _ = c.Do(req)
	resp.Body.Close()
	resp, _ = c.Get(e.ts.URL + "/api/session")
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("setelah logout harus 401: %d", resp.StatusCode)
	}
}

func TestLoginCookieFlags(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/api/login", strings.NewReader(`{"token":"`+e.token+`"}`))
	req.Header.Set("X-Forwarded-Proto", "https") // peer loopback: dipercaya
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	var ck *http.Cookie
	for _, x := range resp.Cookies() {
		if x.Name == cookieName {
			ck = x
		}
	}
	if ck == nil || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie harus HttpOnly+Secure+SameSite=Strict: %+v", ck)
	}
}

func TestLoginRejectsForeignOrigin(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/api/login", strings.NewReader(`{"token":"`+e.token+`"}`))
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("origin asing harus 403: %d", resp.StatusCode)
	}
}

func TestWSRequiresLogin(t *testing.T) {
	e := newEnv(t)
	_, resp, err := e.dialWS(e.client(), "")
	if err == nil {
		t.Fatal("WS tanpa login harus ditolak")
	}
	if resp == nil || resp.StatusCode != 401 {
		t.Fatalf("harus 401: %+v", resp)
	}
}

func TestWSRejectsForeignOrigin(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	e.login(c, e.token)
	_, resp, err := e.dialWS(c, "https://evil.example")
	if err == nil {
		t.Fatal("origin asing harus ditolak")
	}
	if resp == nil || resp.StatusCode != 403 {
		t.Fatalf("harus 403: %+v", resp)
	}
}

func rpc(t *testing.T, ws *websocket.Conn, id int, method string, params any) json.RawMessage {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err := ws.WriteMessage(websocket.TextMessage, b); err != nil {
		t.Fatal(err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, msg, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("baca balasan: %v", err)
		}
		var m struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(msg, &m) != nil || m.ID == nil || *m.ID != id {
			continue // event atau pesan lain
		}
		if len(m.Error) > 0 {
			t.Fatalf("galat RPC: %s", m.Error)
		}
		return m.Result
	}
}

func TestWSRoundTripAndEvents(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if code := e.login(c, e.token); code != 200 {
		t.Fatalf("login: %d", code)
	}
	ws, _, err := e.dialWS(c, e.ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	res := rpc(t, ws, 1, "ping", nil)
	if !strings.Contains(string(res), `"pong":true`) {
		t.Fatalf("balasan ping: %s", res)
	}

	// Klien web otomatis berlangganan semua event (seperti Bridge desktop).
	e.ipc.Publish("session.output.abc", map[string]any{"data": "halo"})
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, msg, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("event tidak diterima: %v", err)
		}
		var m struct {
			Method string `json:"method"`
			Params struct {
				Topic string `json:"topic"`
			} `json:"params"`
		}
		if json.Unmarshal(msg, &m) == nil && m.Method == "event" && m.Params.Topic == "session.output.abc" {
			break
		}
	}
}

func TestRotateTokenRevokesSessionsAndClosesWS(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	e.login(c, e.token)
	ws, _, err := e.dialWS(c, "")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	if _, err := RotateToken(e.dir); err != nil {
		t.Fatal(err)
	}
	resp, _ := c.Get(e.ts.URL + "/api/session")
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("sesi lama harus gugur setelah rotasi: %d", resp.StatusCode)
	}
	if code := e.login(e.client(), e.token); code != 401 {
		t.Fatalf("token lama harus ditolak: %d", code)
	}
	// WS yang terbuka diputus oleh pemeriksa berkala (5 detik).
	_ = ws.SetReadDeadline(time.Now().Add(9 * time.Second))
	for {
		if _, _, err := ws.ReadMessage(); err != nil {
			break
		}
	}
}

func TestRateLimitLocksSource(t *testing.T) {
	a := newAuth(t.TempDir())
	if _, err := LoadOrCreateToken(a.dataDir); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	a.now = func() time.Time { return now }
	for i := 0; i < failFree; i++ {
		if _, err := a.Login("1.2.3.4", "x"); err != ErrBadToken {
			t.Fatalf("percobaan %d: %v", i, err)
		}
	}
	if _, err := a.Login("1.2.3.4", "x"); err != ErrBadToken {
		t.Fatalf("percobaan ke-%d masih dinilai: %v", failFree+1, err)
	}
	tok, _, _ := ReadToken(a.dataDir)
	if _, err := a.Login("1.2.3.4", tok); err != ErrRateLimited {
		t.Fatalf("setelah banyak gagal, bahkan token benar harus dikunci sementara: %v", err)
	}
	if _, err := a.Login("5.6.7.8", tok); err != nil {
		t.Fatalf("sumber lain tidak boleh ikut terkunci: %v", err)
	}
	now = now.Add(failMaxLock + time.Second)
	if _, err := a.Login("1.2.3.4", tok); err != nil {
		t.Fatalf("setelah jeda harus bisa lagi: %v", err)
	}
}

func TestRejectsNonLoopbackUnlessAllowed(t *testing.T) {
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "s"), nil)
	if _, err := New(Options{Addr: "0.0.0.0:8787", DataDir: dir, IPC: is}); err == nil {
		t.Fatal("0.0.0.0 harus ditolak")
	}
	if _, err := New(Options{Addr: "192.168.1.5:8787", DataDir: dir, IPC: is}); err == nil {
		t.Fatal("alamat LAN harus ditolak")
	}
	if _, err := New(Options{Addr: "127.0.0.1:8787", DataDir: dir, IPC: is}); err != nil {
		t.Fatalf("loopback harus boleh: %v", err)
	}
	if _, err := New(Options{Addr: "0.0.0.0:8787", DataDir: dir, IPC: is, AllowNonLoopback: true}); err != nil {
		t.Fatalf("dengan izin eksplisit harus boleh: %v", err)
	}
}

func TestNoUIPage(t *testing.T) {
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "s"), nil)
	s, err := New(Options{Addr: "127.0.0.1:0", DataDir: dir, IPC: is, Static: fstest.MapFS{}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), "belum dibangun") {
		t.Fatalf("tanpa UI harus 503 dengan petunjuk: %d %s", rec.Code, rec.Body.String())
	}
}

func newNoAuth(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "ipc.sock"), slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = is.Serve(ctx) }()
	t.Cleanup(cancel)
	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>ui</title>")}}
	s, err := New(Options{Addr: "127.0.0.1:0", DataDir: dir, IPC: is, Static: static, NoAuth: true,
		AllowHosts: []string{"shk.example.test"}, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, dir
}

func TestNoAuthSkipsTokenAndSession(t *testing.T) {
	ts, dir := newNoAuth(t)
	if _, ok, _ := ReadToken(dir); ok {
		t.Fatal("token tidak boleh dibuat saat NoAuth")
	}
	resp, err := http.Get(ts.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session = %d, mau 200", resp.StatusCode)
	}
	u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	c, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("ws tanpa login harus bisa: %v", err)
	}
	c.Close()
}

func TestNoAuthHostGuard(t *testing.T) {
	ts, _ := newNoAuth(t)
	for host, want := range map[string]int{
		"evil.example.com":    http.StatusForbidden,
		"shk.example.test":    http.StatusOK,
		"noobee.tail1.ts.net": http.StatusForbidden, // daftar eksplisit mengganti *.ts.net
		"localhost:8787":      http.StatusOK,
	} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/session", nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("host %q = %d, mau %d", host, resp.StatusCode, want)
		}
	}
}

func TestNoAuthRejectsNonLoopbackCombo(t *testing.T) {
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "ipc.sock"), slog.New(slog.DiscardHandler))
	if _, err := New(Options{Addr: "0.0.0.0:1", DataDir: dir, IPC: is, NoAuth: true, AllowNonLoopback: true}); err == nil {
		t.Fatal("harus ditolak")
	}
}

func TestNoAuthDefaultAllowsTailnetNames(t *testing.T) {
	s := &Server{opts: Options{NoAuth: true}}
	if !s.hostAllowed("noobee.tail1.ts.net") || !s.hostAllowed("localhost:1") || s.hostAllowed("evil.com") {
		t.Fatal("default: ts.net dan localhost boleh, lainnya tidak")
	}
}

// Package webui menyajikan UI Shikigami lewat HTTP dan membuka jembatan WebSocket ke
// server IPC daemon, supaya UI yang sama bisa dipakai dari browser.
//
// Daemon hanya mendengarkan di loopback; `tailscale serve` (atau reverse proxy lain)
// yang mengeksposnya. Setiap koneksi harus lolos otentikasi token karena akses ke
// daemon setara akses shell.
package webui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

//go:embed all:dist
var embedded embed.FS

// EmbeddedUI mengembalikan UI yang di-embed saat build (kosong bila belum dibangun).
func EmbeddedUI() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil
	}
	return sub
}

const cookieName = "shikigami_session"

// Options mengatur server web.
type Options struct {
	Addr             string // mis. 127.0.0.1:8787
	DataDir          string // tempat berkas token
	IPC              *ipc.Server
	Static           fs.FS // UI; nil = yang di-embed
	Logger           *slog.Logger
	AllowNonLoopback bool
	// NoAuth mematikan token: siapa pun yang bisa menjangkau alamat ini langsung masuk.
	// Hanya untuk loopback di belakang tailscale serve; Host dibatasi (anti DNS rebinding).
	NoAuth     bool
	AllowHosts []string // bila diisi, saat NoAuth hanya host ini (dan localhost) yang diterima; kosong = localhost dan *.ts.net
}

// Server adalah server HTTP untuk UI web.
type Server struct {
	opts   Options
	auth   *Auth
	logger *slog.Logger
	static fs.FS
	up     websocket.Upgrader
}

// New memvalidasi opsi dan menyiapkan token.
func New(opts Options) (*Server, error) {
	if opts.IPC == nil {
		return nil, errors.New("webui: IPC server wajib")
	}
	if !opts.AllowNonLoopback {
		if err := requireLoopback(opts.Addr); err != nil {
			return nil, err
		}
	}
	if opts.NoAuth && opts.AllowNonLoopback {
		return nil, errors.New("webui: --web-no-auth tidak boleh digabung dengan --web-allow-nonloopback")
	}
	if !opts.NoAuth {
		if _, err := LoadOrCreateToken(opts.DataDir); err != nil {
			return nil, fmt.Errorf("webui: token: %w", err)
		}
	}
	lg := opts.Logger
	if lg == nil {
		lg = slog.Default()
	}
	st := opts.Static
	if st == nil {
		st = EmbeddedUI()
	}
	a := newAuth(opts.DataDir)
	a.noAuth = opts.NoAuth
	s := &Server{opts: opts, auth: a, logger: lg, static: st}
	s.up = websocket.Upgrader{
		ReadBufferSize:  16 << 10,
		WriteBufferSize: 16 << 10,
		CheckOrigin:     func(r *http.Request) bool { return true }, // dicek sendiri di handleWS
	}
	return s, nil
}

func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("alamat web tidak valid %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("alamat web %q bukan loopback; UI web hanya boleh di 127.0.0.1 (ekspos lewat tailscale serve), atau beri --web-allow-nonloopback bila Anda paham risikonya", addr)
	}
	return nil
}

// Handler mengembalikan http.Handler (dipakai juga oleh tes).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.handleLogout)
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/", s.handleStatic)
	if s.opts.NoAuth {
		return secure(s.hostGuard(mux))
	}
	return secure(mux)
}

// hostGuard menolak Host selain localhost, *.ts.net, atau yang diizinkan eksplisit, agar
// halaman web lain tidak bisa memakai DNS rebinding untuk menjangkau daemon tanpa token.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hostAllowed(r.Host) {
			http.Error(w, "host tidak diizinkan", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) hostAllowed(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = strings.ToLower(strings.Trim(h, "[]"))
	switch h {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	explicit := false
	for _, a := range s.opts.AllowHosts {
		if a = strings.TrimSpace(a); a != "" {
			explicit = true
			if strings.EqualFold(a, h) {
				return true
			}
		}
	}
	// Tanpa daftar eksplisit, terima nama Tailscale mana pun; dengan daftar, hanya yang tercantum.
	return !explicit && strings.HasSuffix(h, ".ts.net")
}

// Run melayani sampai ctx selesai. ready (opsional) menerima alamat yang dipakai.
func (s *Server) Run(ctx context.Context, ready func(addr string)) error {
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("webui: gagal mendengarkan di %s: %w", s.opts.Addr, err)
	}
	if ready != nil {
		ready(ln.Addr().String())
	}
	hs := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
		_ = hs.Close()
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; "+
				"frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func isLoopbackPeer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// source adalah kunci pembatasan laju. Di balik proxy lokal (tailscale serve) alamat
// asli ada di X-Forwarded-For; header itu hanya dipercaya dari peer loopback.
func source(r *http.Request) string {
	if isLoopbackPeer(r) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if first = strings.TrimSpace(first); first != "" {
				return first
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return isLoopbackPeer(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sameOrigin: Origin (bila ada) harus sama dengan Host permintaan. Browser selalu
// mengirim Origin pada WebSocket dan POST lintas-situs.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *Server) sessionID(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if s.auth.Valid(s.sessionID(r)) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	if !sameOrigin(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin tidak cocok"})
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "permintaan tidak valid"})
		return
	}
	id, err := s.auth.Login(source(r), strings.TrimSpace(body.Token))
	switch {
	case errors.Is(err, ErrRateLimited):
		w.Header().Set("Retry-After", "30")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": err.Error()})
		return
	case errors.Is(err, ErrBadToken):
		s.logger.Warn("web: login gagal", "src", source(r))
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "token salah"})
		return
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL / time.Second),
	})
	s.logger.Info("web: login berhasil", "src", source(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !sameOrigin(r) {
		http.Error(w, "tidak diizinkan", http.StatusForbidden)
		return
	}
	s.auth.Logout(s.sessionID(r))
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	sid := s.sessionID(r)
	if !s.auth.Valid(sid) {
		http.Error(w, "belum login", http.StatusUnauthorized)
		return
	}
	if !sameOrigin(r) {
		http.Error(w, "origin tidak cocok", http.StatusForbidden)
		return
	}
	ws, err := s.up.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade sudah membalas
	}
	nc := newWSConn(ws)
	closeFn, done := s.opts.IPC.Attach(context.Background(), nc, []string{""})
	s.logger.Info("web: klien tersambung", "src", source(r))

	// Putuskan koneksi bila sesi dicabut (rotasi token, logout) selagi terbuka.
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			s.logger.Info("web: klien terputus", "src", source(r))
			return
		case <-t.C:
			if !s.auth.Valid(sid) {
				s.logger.Info("web: sesi dicabut, koneksi diputus", "src", source(r))
				closeFn()
				<-done
				return
			}
		}
	}
}

const noUI = `<!doctype html><meta charset="utf-8"><title>Shikigami</title>
<body style="font:16px system-ui;max-width:42rem;margin:4rem auto;padding:0 1rem">
<h1>UI web belum dibangun</h1>
<p>Daemon berjalan, tetapi biner ini dibangun tanpa UI. Jalankan
<code>make build-ui</code> lalu bangun ulang <code>shikigamid</code> (build script menyalin
<code>frontend/dist</code> ke <code>internal/webui/dist</code>), atau mulai daemon dengan
<code>--web-dir &lt;folder dist&gt;</code>.</p>`

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	if s.static == nil {
		s.serveNoUI(w)
		return
	}
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	f, err := s.static.Open(p)
	if err == nil {
		st, serr := f.Stat()
		f.Close()
		if serr == nil && st.IsDir() {
			err = os.ErrNotExist
		}
	}
	if err != nil {
		if p != "index.html" && strings.Contains(path.Base(p), ".") { // aset yang tidak ada: 404, bukan index
			http.NotFound(w, r)
			return
		}
		p = "index.html" // rute SPA
	}
	if _, err := fs.Stat(s.static, p); err != nil {
		s.serveNoUI(w)
		return
	}
	if p == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, r, s.static, p)
}

func (s *Server) serveNoUI(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(noUI))
}

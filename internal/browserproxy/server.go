package browserproxy

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Server adalah reverse proxy loopback dengan start malas.
type Server struct {
	alMu     sync.RWMutex
	al       Allowlist
	sessions *sessionStore
	emu      profileStore

	mu   sync.Mutex
	ln   net.Listener
	hs   *http.Server
	addr string
}

func NewServer(al Allowlist) *Server {
	if al == nil {
		al = DefaultAllowlist{}
	}
	return &Server{al: al, sessions: newSessionStore()}
}

// Open membuat sesi baru dan mengembalikan URL proxy-nya.
func (s *Server) Open(rawURL string) (Session, string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return Session{}, "", fmt.Errorf("%w: URL kosong", ErrInvalidURL)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return Session{}, "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return Session{}, "", fmt.Errorf("%w: skema harus http atau https", ErrInvalidURL)
	}
	if u.Host == "" || u.Hostname() == "" {
		return Session{}, "", fmt.Errorf("%w: host kosong", ErrInvalidURL)
	}
	if u.User != nil {
		return Session{}, "", fmt.Errorf("%w: userinfo tidak diizinkan", ErrInvalidURL)
	}
	u.Fragment = ""
	u.RawFragment = ""
	id, err := newSessionID()
	if err != nil {
		return Session{}, "", err
	}
	sess := Session{ID: id, Target: u}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hs == nil {
		if err := s.start(); err != nil {
			return Session{}, "", err
		}
	}
	s.sessions.add(sess)
	return sess, proxyURL(s.addr, sess), nil
}

// start dipanggil dengan s.mu dipegang.
func (s *Server) start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("browserproxy: gagal listen: %w", err)
	}
	s.ln = ln
	s.addr = ln.Addr().String()
	hs := &http.Server{Handler: NewHandler(s), ReadHeaderTimeout: 15 * time.Second}
	s.hs = hs
	go hs.Serve(ln)
	return nil
}

// Close menghapus sesi; sesi terakhir menghentikan server. Idempoten.
func (s *Server) Close(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions.get(sessionID); !ok {
		return
	}
	s.emu.delete(sessionID)
	if s.sessions.remove(sessionID) == 0 && s.hs != nil {
		s.hs.Close()
		s.ln, s.hs, s.addr = nil, nil, ""
	}
}

// Addr mengembalikan "127.0.0.1:<port>" atau "".
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

func (s *Server) allowlist() Allowlist {
	s.alMu.RLock()
	defer s.alMu.RUnlock()
	return s.al
}

// SetAllowlist mengganti allowlist; berlaku untuk permintaan berikutnya. nil = DefaultAllowlist.
func (s *Server) SetAllowlist(al Allowlist) {
	if al == nil {
		al = DefaultAllowlist{}
	}
	s.alMu.Lock()
	s.al = al
	s.alMu.Unlock()
}

func (s *Server) lookupSession(id string) (Session, bool) { return s.sessions.get(id) }

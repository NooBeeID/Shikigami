package browserproxy

import (
	"crypto/rand"
	"encoding/base64"
	"net/url"
	"strings"
	"sync"
)

// Session mewakili satu tab browser.
type Session struct {
	ID     string   // 32 byte crypto/rand, base64url tanpa padding
	Target *url.URL // scheme + host[:port] + path (+ query)
}

type sessionStore struct {
	mu sync.Mutex
	m  map[string]Session
}

func newSessionStore() *sessionStore {
	return &sessionStore{m: map[string]Session{}}
}

func (st *sessionStore) add(s Session) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.m[s.ID] = s
}

func (st *sessionStore) get(id string) (Session, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.m[id]
	return s, ok
}

func (st *sessionStore) remove(id string) (remaining int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.m, id)
	return len(st.m)
}

func (st *sessionStore) len() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.m)
}

func newSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hostSegment: "localhost:5173" (http) atau "https~example.com" (https).
func hostSegment(u *url.URL) string {
	if strings.EqualFold(u.Scheme, "https") {
		return HTTPSMarker + u.Host
	}
	return u.Host
}

// parseHostSegment: kebalikan hostSegment.
func parseHostSegment(seg string) (scheme, host string, ok bool) {
	scheme, host = "http", seg
	if strings.HasPrefix(seg, HTTPSMarker) {
		scheme, host = "https", strings.TrimPrefix(seg, HTTPSMarker)
	}
	if host == "" {
		return "", "", false
	}
	return scheme, host, true
}

// proxyURL membentuk http://<addr>/p/<id>/<hostSegment>/<path>?<query> (tanpa fragment).
func proxyURL(addr string, s Session) string {
	p := s.Target.EscapedPath()
	if p == "" {
		p = "/"
	}
	out := "http://" + addr + PathPrefix + s.ID + "/" + hostSegment(s.Target) + p
	if s.Target.RawQuery != "" {
		out += "?" + s.Target.RawQuery
	}
	return out
}

// parseProxyPath memecah "/p/<id>/<hostSegment>/<rest...>"; rest selalu diawali "/".
func parseProxyPath(path string) (sessionID, hostSegment, rest string, ok bool) {
	if !strings.HasPrefix(path, PathPrefix) {
		return "", "", "", false
	}
	parts := strings.SplitN(strings.TrimPrefix(path, PathPrefix), "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	rest = "/"
	if len(parts) == 3 {
		rest = "/" + parts[2]
	}
	return parts[0], parts[1], rest, true
}

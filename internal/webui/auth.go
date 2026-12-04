package webui

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	tokenFile     = "web-token"
	sessionTTL    = 30 * 24 * time.Hour
	maxSessions   = 1000
	failFree      = 5                // percobaan gagal pertama per sumber tanpa jeda
	failMaxLock   = 5 * time.Minute  // jeda maksimum
	failWindow    = 15 * time.Minute // riwayat gagal dilupakan setelah ini
	globalFailMax = 60               // gagal per menit dari semua sumber sebelum semua login dikunci
)

// ErrRateLimited dikembalikan saat terlalu banyak percobaan login gagal.
var ErrRateLimited = errors.New("terlalu banyak percobaan, coba lagi nanti")

// ErrBadToken dikembalikan untuk token yang salah.
var ErrBadToken = errors.New("token salah")

// TokenPath adalah lokasi berkas token di data dir.
func TokenPath(dataDir string) string { return filepath.Join(dataDir, tokenFile) }

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func writeToken(path, tok string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(tok+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadToken membaca token yang ada; ok=false bila belum dibuat.
func ReadToken(dataDir string) (tok string, ok bool, err error) {
	b, err := os.ReadFile(TokenPath(dataDir))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	tok = strings.TrimSpace(string(b))
	return tok, tok != "", nil
}

// LoadOrCreateToken mengembalikan token yang ada, atau membuat yang baru.
func LoadOrCreateToken(dataDir string) (string, error) {
	if tok, ok, err := ReadToken(dataDir); err != nil {
		return "", err
	} else if ok {
		return tok, nil
	}
	tok, err := newToken()
	if err != nil {
		return "", err
	}
	if err := writeToken(TokenPath(dataDir), tok); err != nil {
		return "", err
	}
	return tok, nil
}

// RotateToken mengganti token. Semua sesi web lama menjadi tidak sah.
func RotateToken(dataDir string) (string, error) {
	tok, err := newToken()
	if err != nil {
		return "", err
	}
	if err := writeToken(TokenPath(dataDir), tok); err != nil {
		return "", err
	}
	return tok, nil
}

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

type session struct {
	expires time.Time
	tokHash string
}

type failRec struct {
	n     int
	last  time.Time
	until time.Time
}

// Auth memverifikasi token dan menyimpan sesi cookie di memori.
type Auth struct {
	dataDir string
	noAuth  bool // tanpa token: semua sesi sah
	now     func() time.Time

	mu       sync.Mutex
	sessions map[string]*session
	fails    map[string]*failRec
	gWindow  time.Time
	gCount   int
}

func newAuth(dataDir string) *Auth {
	return &Auth{
		dataDir:  dataDir,
		now:      time.Now,
		sessions: map[string]*session{},
		fails:    map[string]*failRec{},
	}
}

func (a *Auth) currentToken() (string, error) {
	tok, ok, err := ReadToken(a.dataDir)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("token web belum dibuat")
	}
	return tok, nil
}

// Login memeriksa token dari sumber src; sukses mengembalikan id sesi baru.
// Token dibaca ulang dari berkas tiap kali, jadi rotasi langsung berlaku.
func (a *Auth) Login(src, token string) (string, error) {
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()

	if now.Sub(a.gWindow) > time.Minute {
		a.gWindow, a.gCount = now, 0
	}
	if a.gCount >= globalFailMax {
		return "", ErrRateLimited
	}
	if f := a.fails[src]; f != nil {
		if now.Sub(f.last) > failWindow {
			delete(a.fails, src)
		} else if now.Before(f.until) {
			return "", ErrRateLimited
		}
	}

	cur, err := a.currentToken()
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(hashToken(cur))) != 1 {
		a.gCount++
		f := a.fails[src]
		if f == nil {
			f = &failRec{}
			a.fails[src] = f
		}
		f.n++
		f.last = now
		if f.n > failFree {
			d := time.Second << uint(min(f.n-failFree-1, 8))
			if d > failMaxLock {
				d = failMaxLock
			}
			f.until = now.Add(d)
		}
		if len(a.fails) > 10000 { // jangan tumbuh tanpa batas
			a.fails = map[string]*failRec{src: f}
		}
		return "", ErrBadToken
	}
	delete(a.fails, src)

	if len(a.sessions) >= maxSessions {
		a.pruneLocked(now)
		if len(a.sessions) >= maxSessions {
			return "", fmt.Errorf("terlalu banyak sesi aktif")
		}
	}
	id, err := newToken()
	if err != nil {
		return "", err
	}
	a.sessions[id] = &session{expires: now.Add(sessionTTL), tokHash: hashToken(cur)}
	return id, nil
}

func (a *Auth) pruneLocked(now time.Time) {
	for id, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, id)
		}
	}
}

// Valid memeriksa id sesi dan memperpanjang masa berlakunya.
func (a *Auth) Valid(id string) bool {
	if a.noAuth {
		return true
	}
	if id == "" {
		return false
	}
	cur, err := a.currentToken()
	if err != nil {
		return false
	}
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sessions[id]
	if s == nil {
		return false
	}
	if now.After(s.expires) || s.tokHash != hashToken(cur) {
		delete(a.sessions, id)
		return false
	}
	s.expires = now.Add(sessionTTL)
	return true
}

// Logout menghapus sesi.
func (a *Auth) Logout(id string) {
	a.mu.Lock()
	delete(a.sessions, id)
	a.mu.Unlock()
}

package browserproxy

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

//go:embed helper_emulation.js
var helperEmulationJS string

// Profile adalah profil emulasi perangkat per sesi.
type Profile struct {
	UserAgent string // kosong = tidak menimpa
	Touch     bool
	DPR       float64 // 0 = tidak menimpa
}

// IsZero true bila profil tidak menimpa apa pun.
func (p Profile) IsZero() bool { return p.UserAgent == "" && !p.Touch && p.DPR == 0 }

var (
	ErrSessionNotFound = errors.New("browserproxy: sesi tidak dikenal")
	ErrInvalidProfile  = errors.New("browserproxy: profil emulasi tidak valid")
)

// profileStore: nilai nol siap pakai (map dibuat malas).
type profileStore struct {
	mu sync.RWMutex
	m  map[string]Profile
}

func (ps *profileStore) set(sessionID string, p Profile) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if p.IsZero() {
		delete(ps.m, sessionID)
		return
	}
	if ps.m == nil {
		ps.m = make(map[string]Profile)
	}
	ps.m[sessionID] = p
}

func (ps *profileStore) get(sessionID string) (Profile, bool) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	p, ok := ps.m[sessionID]
	return p, ok
}

func (ps *profileStore) delete(sessionID string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	delete(ps.m, sessionID)
}

// validateProfile memeriksa profil sesuai aturan kontrak (DPR, UA).
func validateProfile(p Profile) error {
	if p.DPR != 0 {
		if math.IsNaN(p.DPR) || math.IsInf(p.DPR, 0) || p.DPR <= 0 || p.DPR > 5 {
			return fmt.Errorf("%w: dpr harus lebih dari 0 dan maksimal 5", ErrInvalidProfile)
		}
	}
	if p.UserAgent != "" {
		if !utf8.ValidString(p.UserAgent) {
			return fmt.Errorf("%w: userAgent bukan UTF-8 yang valid", ErrInvalidProfile)
		}
		if utf8.RuneCountInString(p.UserAgent) > 512 {
			return fmt.Errorf("%w: userAgent maksimal 512 karakter", ErrInvalidProfile)
		}
		for _, r := range p.UserAgent {
			if r < 0x20 || r == 0x7f {
				return fmt.Errorf("%w: userAgent tidak boleh berisi karakter kontrol", ErrInvalidProfile)
			}
		}
	}
	return nil
}

// SetProfile memvalidasi dan menyimpan profil sesi (Profile zero = hapus).
func (s *Server) SetProfile(sessionId string, p Profile) error {
	if err := validateProfile(p); err != nil {
		return err
	}
	if _, ok := s.lookupSession(sessionId); !ok {
		return fmt.Errorf("%w", ErrSessionNotFound)
	}
	s.emu.set(sessionId, p)
	return nil
}

func (s *Server) profileFor(sessionId string) (Profile, bool) { return s.emu.get(sessionId) }

func (s *Server) applyProfileHeaders(r *http.Request, sessionId string) {
	if r == nil {
		return
	}
	s.applyProfileToHeader(r.Header, sessionId)
}

func (s *Server) applyProfileToHeader(h http.Header, sessionId string) {
	if h == nil {
		return
	}
	if p, ok := s.profileFor(sessionId); ok && p.UserAgent != "" {
		h.Set("User-Agent", p.UserAgent)
	}
}

type emuConfig struct {
	SessionID string  `json:"sessionId"`
	UserAgent string  `json:"userAgent,omitempty"`
	Touch     bool    `json:"touch,omitempty"`
	DPR       float64 `json:"dpr,omitempty"`
}

var emuEscaper = strings.NewReplacer(
	"</", `<\/`,
	"<!--", `<\!--`,
	"-->", `--\>`,
	"\u2028", `\u2028`,
	"\u2029", `\u2029`,
)

// emulationInject mengembalikan "<script>...</script>" berisi helper emulasi
// dengan konfigurasi JSON tersuntik. Selalu non-kosong.
func (s *Server) emulationInject(sessionId string) string {
	cfg := emuConfig{SessionID: sessionId}
	if p, ok := s.profileFor(sessionId); ok {
		cfg.UserAgent, cfg.Touch, cfg.DPR = p.UserAgent, p.Touch, p.DPR
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		b, err = json.Marshal(map[string]string{"sessionId": sessionId})
		if err != nil {
			b = []byte("{}")
		}
	}
	cfgJSON := emuEscaper.Replace(string(b))
	js := strings.Replace(helperEmulationJS, "__SHIKIGAMI_EMU_CONFIG__", cfgJSON, 1)
	return "<script>" + js + "</script>"
}

type profileSetParams struct {
	SessionID string  `json:"sessionId"`
	UserAgent string  `json:"userAgent"`
	Touch     bool    `json:"touch"`
	DPR       float64 `json:"dpr"`
}

// RegisterEmulationIPC mendaftarkan browser.profile.set.
func RegisterEmulationIPC(srv *ipc.Server, s *Server) {
	srv.Register("browser.profile.set", func(ctx context.Context, params json.RawMessage) (any, error) {
		const bad = "params tidak valid: butuh {\"sessionId\": string, \"userAgent\"?: string, \"touch\"?: boolean, \"dpr\"?: number}"
		var p profileSetParams
		if len(params) == 0 || json.Unmarshal(params, &p) != nil {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, bad)
		}
		if p.SessionID == "" {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "sessionId wajib")
		}
		err := s.SetProfile(p.SessionID, Profile{UserAgent: p.UserAgent, Touch: p.Touch, DPR: p.DPR})
		switch {
		case err == nil:
			return struct{}{}, nil
		case errors.Is(err, ErrSessionNotFound):
			return nil, ipc.Errorf(ipc.ErrNotFound, "sesi tidak dikenal")
		case errors.Is(err, ErrInvalidProfile):
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())
		default:
			return nil, ipc.Errorf(ipc.ErrInternal, "%s", err.Error())
		}
	})
}

// Package launchpreset menyimpan preset peluncuran sesi: nama tampilan, jenis dasar
// provider (claude/codex/shell), perintah kustom (mis. "claude-ac --foo"), dan env.
// Preset tidak menjadi provider baru: sesi tetap berjenis provider dasar sehingga
// integrasi (hooks, MCP, status, grimoire) tetap jalan; preset hanya mengganti
// binary dan menambah argumen/env.
package launchpreset

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Preset adalah satu preset peluncuran.
type Preset struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Provider string            `json:"provider"`          // claude | codex | shell
	Command  string            `json:"command,omitempty"` // "binary arg arg"; kosong = binary bawaan provider
	Env      map[string]string `json:"env,omitempty"`
}

// ErrNotFound dikembalikan bila preset tidak ada.
var ErrNotFound = errors.New("preset tidak ditemukan")

var baseProviders = map[string]bool{"claude": true, "codex": true, "shell": true}

// Normalize merapikan dan memvalidasi preset (ID diisi bila kosong).
func Normalize(p Preset) (Preset, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Provider = strings.TrimSpace(p.Provider)
	p.Command = strings.TrimSpace(p.Command)
	if p.Name == "" {
		return p, errors.New("nama preset wajib diisi")
	}
	if len([]rune(p.Name)) > 40 {
		return p, errors.New("nama preset maksimal 40 karakter")
	}
	if !baseProviders[p.Provider] {
		return p, fmt.Errorf("jenis dasar %q tidak dikenal; pilih claude, codex, atau shell", p.Provider)
	}
	if p.Command != "" {
		if _, err := SplitCommand(p.Command); err != nil {
			return p, err
		}
	}
	env := map[string]string{}
	for k, v := range p.Env {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if strings.ContainsAny(k, "= \t\r\n") {
			return p, fmt.Errorf("nama env %q tidak valid", k)
		}
		env[k] = v
	}
	if len(env) == 0 {
		env = nil
	}
	p.Env = env
	if p.ID == "" {
		b := make([]byte, 5)
		if _, err := rand.Read(b); err != nil {
			return p, err
		}
		p.ID = hex.EncodeToString(b)
	}
	return p, nil
}

// SplitCommand memecah baris perintah menjadi token; mendukung kutip tunggal/ganda
// dan backslash di luar kutip tunggal. Mengembalikan galat bila kutip tidak ditutup.
func SplitCommand(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inTok := false
	var quote rune
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch {
			case r == '"':
				quote = 0
			case r == '\\' && i+1 < len(rs) && (rs[i+1] == '"' || rs[i+1] == '\\'):
				i++
				cur.WriteRune(rs[i])
			default:
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inTok = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if quote != 0 {
		return nil, errors.New("perintah punya tanda kutip yang tidak ditutup")
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out, nil
}

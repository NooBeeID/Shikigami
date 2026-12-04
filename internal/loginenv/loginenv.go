// Package loginenv mengambil PATH login-shell pengguna agar daemon yang
// dibuka dari Finder tetap menemukan binary seperti claude dan codex.
package loginenv

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	markerStart = "__SHIKIGAMI_PATH__"
	markerEnd   = "__END__"
	timeout     = 3 * time.Second
)

var (
	once     sync.Once
	resolved string
)

// Merge menggabungkan string PATH dan lokasi umum tanpa duplikat; argumen dulu, lokasi umum di belakang.
func Merge(parts ...string) string {
	seen := map[string]bool{}
	var out []string
	add := func(e string) {
		if e == "" || seen[e] {
			return
		}
		seen[e] = true
		out = append(out, e)
	}
	for _, p := range parts {
		for _, e := range filepath.SplitList(p) {
			add(e)
		}
	}
	for _, e := range extraDirs() {
		add(e)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// Resolve menjalankan resolusi PATH (idempoten) dan mengembalikan hasil final. logger boleh nil.
func Resolve(logger *slog.Logger) string {
	once.Do(func() {
		p, err := fromLoginShell()
		if err == nil {
			resolved = Merge(p)
			if logger != nil {
				logger.Info("loginenv: PATH login-shell dipakai", "entries", len(filepath.SplitList(resolved)))
			}
			return
		}
		resolved = Merge(os.Getenv("PATH"))
		if logger != nil {
			logger.Warn("loginenv: PATH login-shell gagal, memakai fallback",
				"reason", err.Error(), "entries", len(filepath.SplitList(resolved)))
		}
	})
	return resolved
}

// Path mengembalikan PATH login-shell yang di-cache; memicu Resolve(nil) bila belum.
func Path() string { return Resolve(nil) }

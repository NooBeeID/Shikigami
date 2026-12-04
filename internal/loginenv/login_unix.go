//go:build !windows

package loginenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// extraDirs adalah lokasi umum biner CLI di macOS/Linux yang sering tidak ada di PATH aplikasi GUI.
func extraDirs() []string {
	out := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		m, _ := filepath.Glob(home + "/.nvm/versions/node/*/bin")
		sort.Sort(sort.Reverse(sort.StringSlice(m)))
		out = append(out, m...)
		out = append(out, home+"/.local/bin")
	}
	return append(out, "/usr/bin", "/bin", "/usr/sbin", "/sbin")
}

// fromLoginShell menjalankan login shell interaktif untuk membaca $PATH.
func fromLoginShell() (string, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-l", "-i", "-c", `printf "__SHIKIGAMI_PATH__%s__END__" "$PATH"`)
	cmd.Stdin = nil
	cmd.Stderr = nil
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", errors.New("timeout menjalankan login shell")
		}
		return "", errors.New("gagal menjalankan login shell: " + err.Error())
	}
	s := string(out)
	i := strings.Index(s, markerStart)
	if i < 0 {
		return "", errors.New("keluaran tanpa penanda")
	}
	s = s[i+len(markerStart):]
	j := strings.Index(s, markerEnd)
	if j < 0 {
		return "", errors.New("keluaran tanpa penanda")
	}
	p := strings.TrimSpace(s[:j])
	if p == "" {
		return "", errors.New("PATH kosong")
	}
	return p, nil
}

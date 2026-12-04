//go:build windows

package loginenv

import (
	"errors"
	"os"
	"path/filepath"
)

// extraDirs adalah lokasi umum biner CLI di Windows (npm global, ~/.local/bin).
func extraDirs() []string {
	var out []string
	if v := os.Getenv("APPDATA"); v != "" {
		out = append(out, filepath.Join(v, "npm"))
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		out = append(out, filepath.Join(v, "Programs", "claude"), filepath.Join(v, "Microsoft", "WindowsApps"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, ".local", "bin"))
	}
	return out
}

// fromLoginShell: proses GUI di Windows sudah mewarisi PATH pengguna dari
// registry, jadi tidak perlu menjalankan shell; cukup baca PATH proses.
func fromLoginShell() (string, error) {
	p := os.Getenv("PATH")
	if p == "" {
		return "", errors.New("PATH kosong")
	}
	return p, nil
}

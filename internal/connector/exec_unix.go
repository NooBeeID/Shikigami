//go:build !windows

package connector

import (
	"os"
	"path/filepath"
)

// executableIn mencari berkas yang bisa dieksekusi bernama name di dir.
func executableIn(dir, name string) (string, bool) {
	p := filepath.Join(dir, name)
	info, err := os.Stat(p)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return "", false
	}
	return p, true
}

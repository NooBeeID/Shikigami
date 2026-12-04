//go:build windows

package connector

import (
	"os"
	"path/filepath"
	"strings"
)

// executableIn mencari name di dir dengan ekstensi dari PATHEXT (.exe, .cmd, ...).
func executableIn(dir, name string) (string, bool) {
	exts := []string{""}
	if filepath.Ext(name) == "" {
		pe := os.Getenv("PATHEXT")
		if pe == "" {
			pe = ".COM;.EXE;.BAT;.CMD"
		}
		exts = strings.Split(strings.ToLower(pe), ";")
	}
	for _, e := range exts {
		p := filepath.Join(dir, name+e)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

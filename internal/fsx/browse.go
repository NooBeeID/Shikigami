package fsx

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// BrowseEntry adalah satu sub-direktori pada hasil Browse.
type BrowseEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// BrowseResult adalah isi satu direktori untuk pemilih folder (khusus direktori).
type BrowseResult struct {
	Path    string        `json:"path"`
	Parent  string        `json:"parent"`
	Home    string        `json:"home"`
	Sep     string        `json:"sep"`
	OS      string        `json:"os"`
	Entries []BrowseEntry `json:"entries"`
}

// Browse mendaftar sub-direktori dari path (kosong = home pengguna). Dipakai
// pemilih folder pada host remote, yang tidak bisa memakai dialog native.
// Direktori tersembunyi (awalan ".") disembunyikan kecuali showHidden.
func Browse(path string, showHidden bool) (*BrowseResult, error) {
	home, _ := os.UserHomeDir()
	if strings.TrimSpace(path) == "" {
		path = home
	}
	if path == "" {
		return nil, Wrap(ErrInvalid, "path kosong dan home tidak diketahui")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	abs = filepath.Clean(abs)
	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, Wrap(ErrNotFound, "%s", abs)
		}
		return nil, err
	}
	if !st.IsDir() {
		return nil, Wrap(ErrInvalid, "%s bukan direktori", abs)
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	out := &BrowseResult{
		Path:    abs,
		Home:    home,
		Sep:     string(filepath.Separator),
		OS:      runtime.GOOS,
		Entries: []BrowseEntry{},
	}
	if parent := filepath.Dir(abs); parent != abs {
		out.Parent = parent
	}
	for _, de := range des {
		name := de.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(abs, name)
		isDir := de.IsDir()
		if !isDir && de.Type()&os.ModeSymlink != 0 {
			if t, serr := os.Stat(full); serr == nil && t.IsDir() {
				isDir = true
			}
		}
		if isDir {
			out.Entries = append(out.Entries, BrowseEntry{Name: name, Path: full})
		}
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		return strings.ToLower(out.Entries[i].Name) < strings.ToLower(out.Entries[j].Name)
	})
	return out, nil
}

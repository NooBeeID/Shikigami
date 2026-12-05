package launchpreset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const fileVersion = 1

type fileState struct {
	Version int      `json:"version"`
	Presets []Preset `json:"presets"`
}

// Store menyimpan preset di berkas JSON (presets.json di data dir).
type Store struct {
	mu   sync.Mutex
	path string
}

// DefaultPath mengembalikan lokasi presets.json di data dir.
func DefaultPath(dataDir string) string { return filepath.Join(dataDir, "presets.json") }

// Open membuat Store tanpa I/O.
func Open(path string) *Store { return &Store{path: path} }

func (s *Store) load() (fileState, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fileState{}, err
	}
	st := fileState{Version: fileVersion, Presets: []Preset{}}
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return st, nil
	}
	if jerr := json.Unmarshal(raw, &st); jerr != nil {
		bak := s.path + ".bak"
		if rerr := os.Rename(s.path, bak); rerr != nil {
			return fileState{}, fmt.Errorf("berkas %s rusak dan tidak bisa dicadangkan: %v", s.path, rerr)
		}
		log.Printf("launchpreset: %s rusak (%v); dicadangkan ke %s", s.path, jerr, bak)
		return fileState{Version: fileVersion, Presets: []Preset{}}, nil
	}
	if st.Version > fileVersion {
		return fileState{}, fmt.Errorf("presets.json versi %d lebih baru dari yang didukung (%d); perbarui aplikasi", st.Version, fileVersion)
	}
	if st.Presets == nil {
		st.Presets = []Preset{}
	}
	return st, nil
}

func (s *Store) save(st fileState) error {
	st.Version = fileVersion
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".presets-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// List mengembalikan semua preset sesuai urutan tersimpan (tidak pernah nil).
func (s *Store) List() ([]Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, err
	}
	return st.Presets, nil
}

// Get mengambil satu preset.
func (s *Store) Get(id string) (Preset, error) {
	l, err := s.List()
	if err != nil {
		return Preset{}, err
	}
	for _, p := range l {
		if p.ID == id {
			return p, nil
		}
	}
	return Preset{}, ErrNotFound
}

// Upsert menambah (ID kosong) atau memperbarui preset.
func (s *Store) Upsert(in Preset) (Preset, error) {
	p, err := Normalize(in)
	if err != nil {
		return Preset{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return Preset{}, err
	}
	replaced := false
	for i := range st.Presets {
		if st.Presets[i].ID == p.ID {
			if in.ID == "" {
				break
			}
			st.Presets[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		if in.ID != "" {
			return Preset{}, ErrNotFound
		}
		st.Presets = append(st.Presets, p)
	}
	if err := s.save(st); err != nil {
		return Preset{}, err
	}
	return p, nil
}

// Delete menghapus preset.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	out := st.Presets[:0]
	found := false
	for _, p := range st.Presets {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return ErrNotFound
	}
	st.Presets = out
	return s.save(st)
}

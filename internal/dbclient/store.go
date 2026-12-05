package dbclient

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
	Version     int          `json:"version"`
	Connections []Connection `json:"connections"`
}

// Store menyimpan koneksi di dbconnections.json (data dir), atomik, mode 0600.
// Password tersimpan sebagai teks biasa; perlindungannya hanya izin berkas.
type Store struct {
	mu   sync.Mutex
	path string
}

// DefaultPath mengembalikan lokasi dbconnections.json di data dir.
func DefaultPath(dataDir string) string { return filepath.Join(dataDir, "dbconnections.json") }

// Open membuat Store tanpa I/O.
func Open(path string) *Store { return &Store{path: path} }

func (s *Store) load() (fileState, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fileState{}, err
	}
	st := fileState{Version: fileVersion, Connections: []Connection{}}
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return st, nil
	}
	if jerr := json.Unmarshal(raw, &st); jerr != nil {
		bak := s.path + ".bak"
		if rerr := os.Rename(s.path, bak); rerr != nil {
			return fileState{}, fmt.Errorf("berkas %s rusak dan tidak bisa dicadangkan: %v", s.path, rerr)
		}
		log.Printf("dbclient: %s rusak (%v); dicadangkan ke %s", s.path, jerr, bak)
		return fileState{Version: fileVersion, Connections: []Connection{}}, nil
	}
	if st.Version > fileVersion {
		return fileState{}, fmt.Errorf("dbconnections.json versi %d lebih baru dari yang didukung (%d); perbarui aplikasi", st.Version, fileVersion)
	}
	if st.Connections == nil {
		st.Connections = []Connection{}
	}
	return st, nil
}

// atomicWrite menulis data ke path lewat berkas sementara ber-izin 0600.
func atomicWrite(path, prefix string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), prefix+"*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(e error) error {
		tmp.Close()
		os.Remove(name)
		return e
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func (s *Store) save(st fileState) error {
	st.Version = fileVersion
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.path, ".dbconn-", data)
}

// List mengembalikan semua koneksi (dengan rahasia; jangan kirim langsung ke UI).
func (s *Store) List() ([]Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, err
	}
	return st.Connections, nil
}

// Get mengambil satu koneksi.
func (s *Store) Get(id string) (Connection, error) {
	l, err := s.List()
	if err != nil {
		return Connection{}, err
	}
	for _, c := range l {
		if c.ID == id {
			return c, nil
		}
	}
	return Connection{}, ErrNotFound
}

// Upsert menambah (ID kosong) atau memperbarui koneksi. Pada edit, password/URI
// kosong mempertahankan nilai lama kecuali dihapus eksplisit; ReadOnly nil tidak mengubah.
func (s *Store) Upsert(in Input) (Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return Connection{}, err
	}
	idx := -1
	if in.ID != "" {
		for i := range st.Connections {
			if st.Connections[i].ID == in.ID {
				idx = i
			}
		}
		if idx < 0 {
			return Connection{}, ErrNotFound
		}
	}
	c := in.Connection
	if idx >= 0 {
		old := st.Connections[idx]
		if c.Password == "" && !in.ClearPassword {
			c.Password = old.Password
		}
		if c.URI == "" && !in.ClearURI {
			c.URI = old.URI
		}
		if in.ReadOnly == nil {
			c.AllowWrite = old.AllowWrite
		}
		if old.Kind != c.Kind {
			return Connection{}, errors.New("jenis database tidak bisa diubah; buat koneksi baru")
		}
	}
	if in.ReadOnly != nil {
		c.AllowWrite = !*in.ReadOnly
	} else if idx < 0 {
		c.AllowWrite = false
	}
	if in.ClearPassword {
		c.Password = ""
	}
	if in.ClearURI {
		c.URI = ""
	}
	c, err = Normalize(c)
	if err != nil {
		return Connection{}, err
	}
	if idx >= 0 {
		st.Connections[idx] = c
	} else {
		st.Connections = append(st.Connections, c)
	}
	if err := s.save(st); err != nil {
		return Connection{}, err
	}
	return c, nil
}

// Delete menghapus koneksi.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	out := st.Connections[:0]
	found := false
	for _, c := range st.Connections {
		if c.ID == id {
			found = true
			continue
		}
		out = append(out, c)
	}
	if !found {
		return ErrNotFound
	}
	st.Connections = out
	return s.save(st)
}

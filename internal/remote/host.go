// Package remote menjalankan Shikigami terhadap daemon di mesin lain lewat SSH.
//
// Model: shikigamid berjalan di server (sesi agen, file, git ada di sana), klien
// (GUI/CLI) menyambung lewat `ssh <host> shikigamid proxy`, yang menjembatani
// stdin/stdout ke socket daemon di server. Otentikasi sepenuhnya milik SSH
// (public key); Shikigami tidak membuka port jaringan.
package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/NooBeeID/shikigami/internal/paths"
)

const hostsFile = "hosts.json"

// Host adalah satu server remote.
type Host struct {
	Name     string `json:"name"`               // label pendek, unik
	Target   string `json:"target"`             // user@host atau alias di ~/.ssh/config
	Port     int    `json:"port,omitempty"`     // 0 = default ssh
	Identity string `json:"identity,omitempty"` // path private key; kosong = default/agent/ssh config
	OS       string `json:"os,omitempty"`       // GOOS server: linux|darwin|windows (diisi saat install)
	Arch     string `json:"arch,omitempty"`     // GOARCH server
	BinPath  string `json:"binPath,omitempty"`  // path absolut shikigamid di server; kosong = default
}

var (
	nameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
	targetRe = regexp.MustCompile(`^[A-Za-z0-9._@:\[\]%-]+$`)
)

// ErrNotFound dikembalikan Store bila nama host tidak ada.
var ErrNotFound = errors.New("host tidak ditemukan")

// Validate memeriksa field host. Target tidak boleh diawali "-" (cegah injeksi opsi ssh).
func (h Host) Validate() error {
	if !nameRe.MatchString(h.Name) {
		return fmt.Errorf("nama host tidak valid %q (huruf/angka/._-, maks 32)", h.Name)
	}
	if strings.EqualFold(h.Name, "local") {
		return errors.New(`nama "local" dicadangkan untuk mesin ini`)
	}
	if h.Target == "" || strings.HasPrefix(h.Target, "-") || !targetRe.MatchString(h.Target) {
		return fmt.Errorf("target tidak valid %q (contoh: user@host atau alias ssh)", h.Target)
	}
	if h.Port < 0 || h.Port > 65535 {
		return fmt.Errorf("port tidak valid: %d", h.Port)
	}
	if strings.HasPrefix(h.Identity, "-") {
		return fmt.Errorf("path key tidak valid %q", h.Identity)
	}
	switch h.OS {
	case "", "linux", "darwin", "windows":
	default:
		return fmt.Errorf("os tidak didukung: %q", h.OS)
	}
	return nil
}

// IsWindows melaporkan apakah server Windows.
func (h Host) IsWindows() bool { return h.OS == "windows" }

// Store menyimpan daftar host di <DataDir>/hosts.json (di mesin klien).
type Store struct {
	mu   sync.Mutex
	path string
}

type hostsDoc struct {
	Version int    `json:"version"`
	Hosts   []Host `json:"hosts"`
}

// OpenStore membuka store di path tertentu.
func OpenStore(path string) *Store { return &Store{path: path} }

// DefaultStore membuka store di DataDir.
func DefaultStore() (*Store, error) {
	dir, err := paths.DataDir()
	if err != nil {
		return nil, err
	}
	return OpenStore(filepath.Join(dir, hostsFile)), nil
}

func (s *Store) load() ([]Host, error) {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Host{}, nil
		}
		return nil, err
	}
	var doc hostsDoc
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("hosts.json korup: %w", err)
	}
	if doc.Hosts == nil {
		doc.Hosts = []Host{}
	}
	return doc.Hosts, nil
}

func (s *Store) save(hosts []Host) error {
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	b, err := json.MarshalIndent(hostsDoc{Version: 1, Hosts: hosts}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// List mengembalikan semua host (urut nama).
func (s *Store) List() ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, err := s.load()
	if err != nil {
		return nil, err
	}
	sort.Slice(h, func(i, j int) bool { return h[i].Name < h[j].Name })
	return h, nil
}

// Get mengambil host menurut nama.
func (s *Store) Get(name string) (Host, error) {
	hosts, err := s.List()
	if err != nil {
		return Host{}, err
	}
	for _, h := range hosts {
		if h.Name == name {
			return h, nil
		}
	}
	return Host{}, fmt.Errorf("%w: %s", ErrNotFound, name)
}

// Put menambah atau mengganti host (kunci: Name).
func (s *Store) Put(h Host) error {
	if err := h.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts, err := s.load()
	if err != nil {
		return err
	}
	replaced := false
	for i := range hosts {
		if hosts[i].Name == h.Name {
			hosts[i] = h
			replaced = true
		}
	}
	if !replaced {
		hosts = append(hosts, h)
	}
	return s.save(hosts)
}

// Remove menghapus host; ErrNotFound bila tidak ada.
func (s *Store) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts, err := s.load()
	if err != nil {
		return err
	}
	out := hosts[:0]
	found := false
	for _, h := range hosts {
		if h.Name == name {
			found = true
			continue
		}
		out = append(out, h)
	}
	if !found {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return s.save(out)
}

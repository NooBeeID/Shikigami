package browserproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

const allowlistFileName = "browser-allowlist.json"

// defaultHosts adalah host bawaan (loopback) dengan urutan tetap.
var defaultHosts = []string{"localhost", "127.0.0.1", "[::1]"}

type allowlistFile struct {
	Hosts []string `json:"hosts"`
}

// invalidHostError menandai galat validasi entri host (bukan galat I/O).
type invalidHostError struct{ msg string }

func (e *invalidHostError) Error() string { return e.msg }

func invalidHost(format string, args ...any) error {
	return &invalidHostError{msg: fmt.Sprintf(format, args...)}
}

// AllowlistStore menyimpan host bawaan dan host pengguna yang persisten.
type AllowlistStore struct {
	mu   sync.RWMutex
	path string
	user []string
}

var _ Allowlist = (*AllowlistStore)(nil)

// AllowlistPath mengembalikan lokasi file allowlist di dataDir.
func AllowlistPath(dataDir string) string {
	return filepath.Join(dataDir, allowlistFileName)
}

// NormalizeHost memvalidasi dan menormalkan host atau host:port.
func NormalizeHost(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", invalidHost("host kosong")
	}
	bad := strings.Contains(s, "://") || strings.ContainsAny(s, "/?#@*")
	if !bad {
		for _, r := range s {
			if unicode.IsSpace(r) {
				bad = true
				break
			}
		}
	}
	if bad {
		return "", invalidHost("host %q tidak valid: tidak boleh memuat skema, path, wildcard, atau spasi", raw)
	}

	var host, port string
	hasPort := false
	isV6 := false
	if strings.HasPrefix(s, "[") {
		end := strings.Index(s, "]")
		if end < 0 {
			return "", invalidHost("host %q tidak valid: kurung IPv6 tidak ditutup", raw)
		}
		inner := s[1:end]
		if net.ParseIP(inner) == nil || !strings.Contains(inner, ":") {
			return "", invalidHost("host %q tidak valid: alamat IPv6 salah", raw)
		}
		rest := s[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return "", invalidHost("host %q tidak valid: sisa setelah ']' harus berupa :port", raw)
			}
			port, hasPort = rest[1:], true
		}
		host = "[" + inner + "]"
		isV6 = true
	} else {
		switch c := strings.Count(s, ":"); {
		case c > 1:
			return "", invalidHost("host %q tidak valid: IPv6 harus memakai kurung, mis. [::1]", raw)
		case c == 1:
			i := strings.Index(s, ":")
			host, port, hasPort = s[:i], s[i+1:], true
		default:
			host = s
		}
	}

	if hasPort {
		ok := port != ""
		for _, r := range port {
			if r < '0' || r > '9' {
				ok = false
				break
			}
		}
		if ok {
			n, err := strconv.Atoi(port)
			ok = err == nil && n >= 1 && n <= 65535
		}
		if !ok {
			return "", invalidHost("port %q tidak valid (1-65535)", raw)
		}
	}

	if !isV6 {
		host = strings.TrimSuffix(host, ".")
		if host == "" || len(host) > 253 {
			return "", invalidHost("host %q tidak valid: nama host kosong atau terlalu panjang", raw)
		}
		allDigitDot := true
		for _, r := range host {
			if r != '.' && (r < '0' || r > '9') {
				allDigitDot = false
				break
			}
		}
		if allDigitDot && strings.Count(host, ".") == 3 && net.ParseIP(host) == nil {
			return "", invalidHost("host %q tidak valid: alamat IPv4 salah", raw)
		}
		for _, label := range strings.Split(host, ".") {
			if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
				return "", invalidHost("host %q tidak valid: label nama host salah", raw)
			}
			for _, r := range label {
				if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' {
					return "", invalidHost("host %q tidak valid: karakter tidak diizinkan", raw)
				}
			}
		}
	}

	if hasPort {
		return host + ":" + port, nil
	}
	return host, nil
}

// normalizeList menormalkan, membuang bawaan, dedup, dan mengurutkan.
func normalizeList(hosts []string) ([]string, error) {
	seen := make(map[string]struct{})
	next := []string{}
	for _, h := range hosts {
		n, err := NormalizeHost(h)
		if err != nil {
			return nil, err
		}
		if (DefaultAllowlist{}).Allowed(n) {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		next = append(next, n)
	}
	sort.Strings(next)
	return next, nil
}

// OpenAllowlistStore membuka store; selalu mengembalikan store non-nil.
func OpenAllowlistStore(path string) (*AllowlistStore, error) {
	s := &AllowlistStore{path: path, user: []string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return s, fmt.Errorf("gagal membaca allowlist browser %s: %w", path, err)
	}
	var f allowlistFile
	if err := json.Unmarshal(data, &f); err != nil {
		log.Printf("browserproxy: allowlist rusak (%s): %v; memakai daftar kosong", path, err)
		return s, nil
	}
	seen := make(map[string]struct{})
	for _, h := range f.Hosts {
		n, err := NormalizeHost(h)
		if err != nil {
			log.Printf("browserproxy: entri allowlist dibuang: %v", err)
			continue
		}
		if (DefaultAllowlist{}).Allowed(n) {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		s.user = append(s.user, n)
	}
	sort.Strings(s.user)
	return s, nil
}

// Allowed: bawaan (hostname saja) atau cocok literal dengan entri pengguna.
func (s *AllowlistStore) Allowed(host string) bool {
	if (DefaultAllowlist{}).Allowed(host) {
		return true
	}
	n, err := NormalizeHost(host)
	if err != nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	i := sort.SearchStrings(s.user, n)
	return i < len(s.user) && s.user[i] == n
}

// Hosts mengembalikan bawaan lalu pengguna terurut.
func (s *AllowlistStore) Hosts() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(defaultHosts)+len(s.user))
	out = append(out, defaultHosts...)
	out = append(out, s.user...)
	return out
}

// SetUserHosts mengganti seluruh daftar pengguna; gagal = state lama utuh.
func (s *AllowlistStore) SetUserHosts(hosts []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := normalizeList(hosts)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(allowlistFile{Hosts: next}, "", "  ")
	if err != nil {
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(s.path, data); err != nil {
		return err
	}
	s.user = next
	return nil
}

// writeFileAtomic menulis lewat file sementara lalu rename.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "browser-allowlist-*.tmp")
	if err != nil {
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("gagal menyimpan allowlist browser: %w", err)
	}
	return nil
}

package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
)

// Sealer mengenkripsi nilai secret. aad mengikat ciphertext ke konteksnya
// (workspaceID|entryID|field) sehingga blob tak bisa ditukar antar entry.
type Sealer interface {
	Seal(plain, aad []byte) ([]byte, error)
	Open(sealed, aad []byte) ([]byte, error)
	// Name adalah label mekanisme ("dpapi", "keychain+aes-gcm", "aes-gcm-file").
	Name() string
	// Strong false berarti perlindungan hanya setara obfuscation (UI menampilkan peringatan).
	Strong() bool
}

var errSealFormat = errors.New("format data vault tidak dikenali atau rusak")

const formatAESGCM byte = 1

// aesSealer: AES-256-GCM dengan kunci 32 byte. Format: 0x01 | nonce(12) | ct.
type aesSealer struct {
	aead   cipher.AEAD
	name   string
	strong bool
}

func newAESSealer(key []byte, name string, strong bool) (*aesSealer, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("kunci master harus 32 byte")
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	return &aesSealer{aead: g, name: name, strong: strong}, nil
}

func (s *aesSealer) Name() string { return s.name }
func (s *aesSealer) Strong() bool { return s.strong }

func (s *aesSealer) Seal(plain, aad []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{formatAESGCM}, nonce...)
	return s.aead.Seal(out, nonce, plain, aad), nil
}

func (s *aesSealer) Open(sealed, aad []byte) ([]byte, error) {
	ns := s.aead.NonceSize()
	if len(sealed) < 1+ns+s.aead.Overhead() || sealed[0] != formatAESGCM {
		return nil, errSealFormat
	}
	plain, err := s.aead.Open(nil, sealed[1:1+ns], sealed[1+ns:], aad)
	if err != nil {
		return nil, errors.New("gagal mendekripsi data vault (kunci berbeda atau data diubah)")
	}
	return plain, nil
}

func newMasterKey() ([]byte, error) {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	return k, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

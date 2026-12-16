package vault

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// newFileKeySealer: AES-GCM dengan kunci master di berkas 0600 (fallback lemah).
func newFileKeySealer(path string) (Sealer, error) {
	raw, err := os.ReadFile(path)
	var key []byte
	switch {
	case err == nil:
		key, err = hex.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || len(key) != 32 {
			return nil, errors.New("berkas kunci master vault rusak")
		}
	case errors.Is(err, fs.ErrNotExist):
		if key, err = newMasterKey(); err != nil {
			return nil, err
		}
		if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err = os.WriteFile(path, []byte(hex.EncodeToString(key)), 0o600); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return newAESSealer(key, "aes-gcm-file", false)
}

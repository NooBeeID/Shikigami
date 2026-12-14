//go:build darwin

package vault

import (
	"encoding/hex"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	keychainService = "shikigami-vault-master"
	keychainAccount = "shikigami"
)

// NewPlatformSealer: kunci master 32 byte disimpan di Keychain macOS (lewat CLI
// `security`, tanpa cgo); data disegel AES-256-GCM.
//
// Catatan keamanan: `security add-generic-password -w <hex>` menaruh kunci di
// argv proses `security` sesaat (terlihat via ps oleh user yang sama) hanya saat
// pembuatan pertama kali. Diterima & didokumentasikan (docs/vault.md).
func NewPlatformSealer(dataDir string) (Sealer, error) {
	out, err := exec.Command("security", "find-generic-password",
		"-a", keychainAccount, "-s", keychainService, "-w").Output()
	var key []byte
	if err == nil {
		key, err = hex.DecodeString(strings.TrimSpace(string(out)))
		if err != nil || len(key) != 32 {
			return nil, errors.New("kunci master vault di Keychain rusak")
		}
	} else {
		if key, err = newMasterKey(); err != nil {
			return nil, err
		}
		if err = exec.Command("security", "add-generic-password", "-U",
			"-a", keychainAccount, "-s", keychainService, "-w", hex.EncodeToString(key)).Run(); err != nil {
			// Keychain tak tersedia: jatuh ke kunci berkas (lemah, ditandai di UI).
			return newFileKeySealer(filepath.Join(dataDir, "vault", ".mk"))
		}
	}
	return newAESSealer(key, "keychain+aes-gcm", true)
}

//go:build !windows && !darwin

package vault

import "path/filepath"

// NewPlatformSealer: AES-GCM dengan kunci master di <dataDir>/vault/.mk (0600).
// LEMAH: siapa pun yang bisa membaca berkas kunci bisa membuka vault.
func NewPlatformSealer(dataDir string) (Sealer, error) {
	return newFileKeySealer(filepath.Join(dataDir, "vault", ".mk"))
}

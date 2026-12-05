//go:build windows

package remote

import (
	"os"
	"os/exec"
	"testing"
)

// restrictKey membatasi ACL private key ke pengguna saat ini (OpenSSH Windows menolak key terbuka).
func restrictKey(t *testing.T, path string) {
	t.Helper()
	user := os.Getenv("USERNAME")
	for _, args := range [][]string{
		{path, "/inheritance:r"},
		{path, "/grant:r", user + ":(R)"},
	} {
		if out, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
			t.Fatalf("icacls %v: %v\n%s", args, err, out)
		}
	}
}

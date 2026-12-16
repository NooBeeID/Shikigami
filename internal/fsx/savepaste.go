package fsx

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// maxPasteBytes membatasi lampiran tempelan (gambar/file dari clipboard) agar tidak membebani daemon.
const maxPasteBytes = 25 << 20

var pasteExtRe = regexp.MustCompile(`^[a-z0-9]{1,8}$`)

// SavePaste menulis data base64 ke berkas sementara <tmp>/shikigami-paste/ dan mengembalikan
// path absolutnya, agar bisa diketik ke terminal sebagai lampiran (mis. gambar untuk Claude Code).
// Berkas ditulis di mesin tempat daemon berjalan, sama dengan tempat sesi PTY.
func SavePaste(dataB64, ext string) (string, error) {
	if !pasteExtRe.MatchString(ext) {
		ext = "bin"
	}
	data, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", Wrap(ErrInvalid, "data tempelan bukan base64 yang valid")
	}
	if len(data) == 0 {
		return "", Wrap(ErrInvalid, "data tempelan kosong")
	}
	if len(data) > maxPasteBytes {
		return "", Wrap(ErrInvalid, "tempelan terlalu besar (maks 25 MB)")
	}
	dir := filepath.Join(os.TempDir(), "shikigami-paste")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("paste-%s.%s", time.Now().Format("20060102-150405.000"), ext)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", err
	}
	return p, nil
}

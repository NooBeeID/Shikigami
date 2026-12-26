package screenchat

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// newConversationDir membuat folder <root>/<YYYYMMDD-HHMMSS>[-n] yang belum ada.
func newConversationDir(root string, now time.Time) (string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	base := now.Format("20060102-150405")
	name := base
	for n := 2; ; n++ {
		err := os.Mkdir(filepath.Join(root, name), 0o700)
		if err == nil {
			return name, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// saveFrame menulis frame sebagai frame-NNN.jpg berikutnya dan mengembalikan namanya.
// Isi yang sama persis (balasan, kirim ulang) memakai berkas yang sudah ada.
func saveFrame(dir string, data []byte) (string, error) {
	for n := 1; ; n++ {
		name := fmt.Sprintf("frame-%03d.jpg", n)
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			if old, rerr := os.ReadFile(path); rerr == nil && bytes.Equal(old, data) {
				return name, nil
			}
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		return name, werr
	}
}

// appendMoment menambah momen yang ditandai tanpa bertanya.
func appendMoment(dir, note, frame string) error {
	s := "## " + time.Now().Format("15:04:05") + " — Momen ditandai\n\n"
	if note != "" {
		s += note + "\n\n"
	}
	if frame != "" {
		s += "![](" + frame + ")\n\n"
	}
	return appendNotes(dir, s)
}

func appendNotes(dir, s string) error {
	f, err := os.OpenFile(filepath.Join(dir, "catatan.md"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(s)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

// appendNote menambah satu tanya jawab ke catatan.md.
func appendNote(dir, question, frame, answer, errText string) error {
	s := "## " + time.Now().Format("15:04:05") + "\n\n**Tanya:** " + question + "\n\n"
	if frame != "" {
		s += "![](" + frame + ")\n\n"
	}
	if answer != "" {
		s += answer + "\n\n"
	}
	if errText != "" {
		s += "_Gagal: " + errText + "_\n\n"
	}
	return appendNotes(dir, s)
}

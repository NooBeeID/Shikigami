package screenchat

import (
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
func saveFrame(dir string, data []byte) (string, error) {
	for n := 1; ; n++ {
		name := fmt.Sprintf("frame-%03d.jpg", n)
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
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

// appendNote menambah satu tanya jawab ke catatan.md.
func appendNote(dir, question, frame, answer, errText string) error {
	f, err := os.OpenFile(filepath.Join(dir, "catatan.md"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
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
	_, werr := f.WriteString(s)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

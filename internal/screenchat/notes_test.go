package screenchat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotesAppend(t *testing.T) {
	dir := t.TempDir()
	if err := appendNote(dir, "satu", "frame-001.jpg", "jawab satu", ""); err != nil {
		t.Fatal(err)
	}
	if err := appendNote(dir, "dua", "", "", "dibatalkan"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "catatan.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"satu", "![](frame-001.jpg)", "jawab satu", "dua", "_Gagal: dibatalkan_"} {
		if !strings.Contains(s, want) {
			t.Errorf("tidak memuat %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "satu") > strings.Index(s, "dua") {
		t.Error("urutan salah")
	}
}

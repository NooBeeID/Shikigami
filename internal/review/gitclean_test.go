package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitT(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b.c", "-c", "user.name=t"}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestFilesDropsCommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git tidak ada")
	}
	repo := t.TempDir()
	gitT(t, repo, "init", "-q")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "lama\n")
	write("b.txt", "lama\n")
	gitT(t, repo, "add", ".")
	gitT(t, repo, "commit", "-qm", "init")

	s := NewStore(t.TempDir())
	const sid = "s1"
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := s.Capture(sid, repo, n); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "baru\n")
	write("b.txt", "baru\n")
	write("c.txt", "file baru\n")
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		_ = s.MarkChanged(sid, repo, n)
	}

	got, _ := s.Files(sid, repo)
	if len(got) != 3 {
		t.Fatalf("sebelum commit: %d file, mau 3", len(got))
	}

	gitT(t, repo, "add", "a.txt", "c.txt")
	gitT(t, repo, "commit", "-qm", "sebagian")
	got, _ = s.Files(sid, repo)
	if len(got) != 1 || got[0].Path != "b.txt" {
		t.Fatalf("setelah commit sebagian: %+v, mau hanya b.txt", got)
	}
	if n := len(s.Touched(sid)); n != 1 {
		t.Fatalf("index harus dipangkas, sisa %d", n)
	}

	// Agent mengedit lagi file yang sudah di-commit: baseline baru = isi ter-commit.
	_ = s.Capture(sid, repo, "a.txt")
	write("a.txt", "edit lagi\n")
	got, _ = s.Files(sid, repo)
	if len(got) != 2 {
		t.Fatalf("edit ulang harus muncul lagi: %+v", got)
	}
}

package review

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/NooBeeID/shikigami/internal/platform"
)

const gitCleanTimeout = 5 * time.Second

func gitRun(cwd string, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCleanTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", cwd}, args...)...)
	// Daemon berjalan tanpa konsol (DETACHED_PROCESS); tanpa ini Windows membuka
	// jendela konsol kosong yang berkedip tiap git dipanggil.
	platform.HideWindow(cmd)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd.Output()
}

// gitCleanPaths mengembalikan subset rels (path relatif cwd, pemisah '/') yang
// sudah bersih menurut git: tidak ada perubahan belum-commit (staged, unstaged,
// maupun untracked) dan tidak di-ignore. Tanpa repo git / galat git hasilnya
// kosong, sehingga review tetap memakai perbandingan baseline saja.
func gitCleanPaths(cwd string, rels []string) map[string]bool {
	clean := map[string]bool{}
	if len(rels) == 0 {
		return clean
	}
	out, err := gitRun(cwd, nil, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	if err != nil {
		return clean
	}
	lines := strings.SplitN(string(out), "\n", 3)
	if len(lines) < 1 || strings.TrimSpace(lines[0]) != "true" {
		return clean
	}
	prefix := ""
	if len(lines) > 1 {
		prefix = strings.TrimSpace(lines[1])
	}

	args := []string{"status", "--porcelain", "-z", "--untracked-files=all", "--"}
	for _, r := range rels {
		args = append(args, ":(literal)"+r)
	}
	st, err := gitRun(cwd, nil, args...)
	if err != nil {
		return clean
	}
	dirty := map[string]bool{}
	fields := strings.Split(string(st), "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		dirty[f[3:]] = true
		// rename/copy: entri berikutnya adalah path asal.
		if f[0] == 'R' || f[0] == 'C' || f[1] == 'R' || f[1] == 'C' {
			i++
			if i < len(fields) {
				dirty[fields[i]] = true
			}
		}
	}

	ignored := map[string]bool{}
	var in bytes.Buffer
	for _, r := range rels {
		in.WriteString(r)
		in.WriteByte(0)
	}
	if ig, err := gitRun(cwd, in.Bytes(), "check-ignore", "-z", "--stdin"); err == nil || len(ig) > 0 {
		for _, p := range strings.Split(string(ig), "\x00") {
			if p != "" {
				ignored[filepath.ToSlash(p)] = true
			}
		}
	}

	for _, r := range rels {
		if !dirty[prefix+r] && !ignored[r] {
			clean[r] = true
		}
	}
	return clean
}

// dropTouched membuang entri (dan salinan baseline-nya) dari index sesi, agar
// sentuhan agent berikutnya menangkap baseline baru dari kondisi saat ini.
func (s *Store) dropTouched(sessionID string, rels map[string]bool) {
	if len(rels) == 0 {
		return
	}
	defer s.storeLock(sessionID)()
	idx := s.storeLoad(sessionID)
	kept := make([]TouchedFile, 0, len(idx.Files))
	for _, t := range idx.Files {
		if rels[t.Path] {
			_ = os.Remove(s.BaselinePath(sessionID, t.Path))
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == len(idx.Files) {
		return
	}
	idx.Files = kept
	_ = s.storeSave(sessionID, idx)
}

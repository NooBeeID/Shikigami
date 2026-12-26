package screenchat

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/NooBeeID/shikigami/internal/platform"
)

const maxStderr = 8 << 10

type limitWriter struct{ buf bytes.Buffer }

func (w *limitWriter) Write(p []byte) (int, error) {
	if room := maxStderr - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// RunClaude adalah RunFunc asli. Saat ctx batal, seluruh pohon proses dimatikan.
func RunClaude(ctx context.Context, dir string, args []string, stdin []byte, onLine func([]byte)) error {
	bin, err := exec.LookPath("claude")
	if err != nil {
		return errors.New("claude tidak ditemukan di PATH; pasang Claude Code lalu login")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	platform.HideWindow(cmd)
	cmd.Env = os.Environ()
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Cancel = func() error { platform.KillTree(cmd.Process.Pid); return nil }
	cmd.WaitDelay = 3 * time.Second
	stderr := &limitWriter{}
	cmd.Stderr = stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r := bufio.NewReader(out)
	for {
		line, rerr := r.ReadBytes('\n')
		if len(line) > 0 {
			onLine(line)
		}
		if rerr != nil {
			if rerr != io.EOF && ctx.Err() == nil {
				err = rerr
			}
			break
		}
	}
	if werr := cmd.Wait(); werr != nil {
		if msg := strings.TrimSpace(stderr.buf.String()); msg != "" {
			return errors.New(msg)
		}
		return werr
	}
	return err
}

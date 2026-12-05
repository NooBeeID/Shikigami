package docker

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/platform"
)

// Runner mengeksekusi Docker CLI. Dipisah dari logika agar bisa diuji dengan fake.
type Runner interface {
	// Run menjalankan `docker args...` sampai selesai dan mengembalikan stdout.
	// Galat membawa stderr (lihat classify).
	Run(ctx context.Context, args ...string) ([]byte, error)
	// Stream menjalankan `docker args...` dan memanggil onLine untuk tiap baris
	// stdout/stderr (digabung) sampai proses selesai atau ctx dibatalkan.
	// Setelah Stream kembali, onLine tidak dipanggil lagi. onLine boleh dipanggil
	// serentak dari dua goroutine.
	Stream(ctx context.Context, args []string, onLine func(line string)) error
}

// maxLineLen membatasi panjang satu baris log yang dikirim ke UI.
const maxLineLen = 16 * 1024

// CLIRunner adalah Runner sungguhan berbasis os/exec.
type CLIRunner struct {
	// Bin adalah nama/jalur biner; default "docker".
	Bin string
}

func (c CLIRunner) bin() string {
	if c.Bin != "" {
		return c.Bin
	}
	return "docker"
}

func (c CLIRunner) command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	platform.HideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// Run implementasi Runner.
func (c CLIRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := c.command(ctx, args)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &runError{stderr: errb.String(), err: ctx.Err()}
		}
		return nil, &runError{stderr: errb.String(), err: err}
	}
	return out.Bytes(), nil
}

// Stream implementasi Runner.
func (c CLIRunner) Stream(ctx context.Context, args []string, onLine func(string)) error {
	cmd := c.command(ctx, args)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return &runError{err: err}
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		errTail []string
	)
	wg.Add(2)
	go func() { defer wg.Done(); readLines(stdout, onLine) }()
	go func() {
		defer wg.Done()
		readLines(stderr, func(l string) {
			mu.Lock()
			errTail = append(errTail, l)
			if len(errTail) > 20 {
				errTail = errTail[1:]
			}
			mu.Unlock()
			onLine(l)
		})
	}()
	wg.Wait()
	werr := cmd.Wait()
	if werr == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	mu.Lock()
	tail := strings.Join(errTail, "\n")
	mu.Unlock()
	return &runError{stderr: tail, err: werr}
}

// readLines membaca baris dari r; baris lebih panjang dari maxLineLen dipotong.
func readLines(r io.Reader, fn func(string)) {
	br := bufio.NewReaderSize(r, 64*1024)
	var buf []byte
	truncated := false
	for {
		chunk, isPrefix, err := br.ReadLine()
		if len(chunk) > 0 && !truncated {
			if len(buf)+len(chunk) > maxLineLen {
				chunk = chunk[:maxLineLen-len(buf)]
				truncated = true
			}
			buf = append(buf, chunk...)
		}
		if err != nil {
			if len(buf) > 0 {
				fn(string(buf))
			}
			return
		}
		if isPrefix {
			continue
		}
		line := string(buf)
		if truncated {
			line += " ...[dipotong]"
		}
		fn(line)
		buf, truncated = buf[:0], false
	}
}

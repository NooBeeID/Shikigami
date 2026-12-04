//go:build windows

package pty

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"

	"github.com/NooBeeID/shikigami/internal/platform"
	"github.com/UserExistsError/conpty"
)

type winPTY struct {
	mu     sync.Mutex
	cp     *conpty.ConPty
	closed bool
}

// New mengembalikan implementasi PTY berbasis ConPTY (Windows 10 1809+).
func New() PTY { return &winPTY{} }

func (p *winPTY) Start(cmd string, args []string, env []string, cwd string, size Size) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cp != nil {
		return errors.New("pty sudah dimulai")
	}
	if !conpty.IsConPtyAvailable() {
		return errors.New("ConPTY tidak tersedia; butuh Windows 10 versi 1809 atau lebih baru")
	}
	opts := []conpty.ConPtyOption{conpty.ConPtyDimensions(int(size.Cols), int(size.Rows))}
	if cwd != "" {
		opts = append(opts, conpty.ConPtyWorkDir(cwd))
	}
	if env != nil {
		opts = append(opts, conpty.ConPtyEnv(env))
	}
	cp, err := conpty.Start(commandLine(cmd, args), opts...)
	if err != nil {
		return fmt.Errorf("gagal memulai pty: %w", err)
	}
	p.cp = cp
	return nil
}

// commandLine menyusun baris perintah Windows dengan quoting yang benar.
func commandLine(cmd string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, syscall.EscapeArg(cmd))
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}

func (p *winPTY) get() *conpty.ConPty {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cp
}

func (p *winPTY) Read(b []byte) (int, error) {
	c := p.get()
	if c == nil {
		return 0, errors.New("pty belum dimulai")
	}
	return c.Read(b)
}

func (p *winPTY) Write(b []byte) (int, error) {
	c := p.get()
	if c == nil {
		return 0, errors.New("pty belum dimulai")
	}
	return c.Write(b)
}

func (p *winPTY) Resize(size Size) error {
	p.mu.Lock()
	c, closed := p.cp, p.closed
	p.mu.Unlock()
	if c == nil || closed {
		return errors.New("pty tidak aktif")
	}
	return c.Resize(int(size.Cols), int(size.Rows))
}

func (p *winPTY) Pid() int {
	c := p.get()
	if c == nil {
		return 0
	}
	return c.Pid()
}

func (p *winPTY) Close() error {
	p.mu.Lock()
	if p.closed || p.cp == nil {
		p.closed = true
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	c := p.cp
	p.mu.Unlock()
	// ConPTY tidak menghentikan proses anak saat ditutup; hentikan pohonnya dulu.
	platform.KillTree(c.Pid())
	return c.Close()
}

func (p *winPTY) Wait() (int, error) {
	c := p.get()
	if c == nil {
		return -1, errors.New("pty belum dimulai")
	}
	code, err := c.Wait(context.Background())
	if err != nil {
		return -1, err
	}
	return int(code), nil
}

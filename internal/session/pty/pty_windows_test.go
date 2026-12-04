//go:build windows

package pty

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestConPTYEchoAndExitCode(t *testing.T) {
	p := New()
	if err := p.Start("cmd.exe", []string{"/c", "echo halo-shikigami & exit 3"}, nil, "", Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			sb.Write(buf[:n])
			if err != nil || err == io.EOF {
				return
			}
		}
	}()
	code, err := p.Wait()
	if err != nil || code != 3 {
		t.Fatalf("Wait = %d, %v; want 3, nil", code, err)
	}
	_ = p.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("reader tidak berhenti setelah Close")
	}
	if !strings.Contains(sb.String(), "halo-shikigami") {
		t.Fatalf("output tak terduga: %q", sb.String())
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close kedua harus idempoten: %v", err)
	}
}

func TestConPTYResizeAndKill(t *testing.T) {
	p := New()
	if err := p.Start("cmd.exe", nil, nil, "", Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if p.Pid() <= 0 {
		t.Fatal("Pid kosong")
	}
	if err := p.Resize(Size{Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	go func() { p.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait tidak kembali setelah Close")
	}
}

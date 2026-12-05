//go:build windows

package provider

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveWindowsScriptCmdShim(t *testing.T) {
	dir := t.TempDir()
	shim := filepath.Join(dir, "claude-ac-test.cmd")
	if err := os.WriteFile(shim, []byte("@echo off\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd, args := resolveWindowsScript("claude-ac-test", []string{"--flag"})
	if !strings.EqualFold(filepath.Base(cmd), "cmd.exe") {
		t.Fatalf("cmd = %q, want cmd.exe", cmd)
	}
	want := []string{"/d", "/c", shim, "--flag"}
	if strings.Join(args, "|") != strings.Join(want, "|") {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

func TestResolveWindowsScriptUnknownAndExe(t *testing.T) {
	if c, a := resolveWindowsScript("tidak-ada-binary-ini", []string{"x"}); c != "tidak-ada-binary-ini" || len(a) != 1 {
		t.Fatalf("tidak ditemukan harus apa adanya: %q %v", c, a)
	}
	c, _ := resolveWindowsScript("cmd", nil)
	if !strings.HasSuffix(strings.ToLower(c), "cmd.exe") {
		t.Fatalf("exe harus jadi path penuh: %q", c)
	}
}

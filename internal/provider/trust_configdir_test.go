package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigDirFromScriptAndTrustInIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	name, body, mode := "wrap-claude-test", "#!/usr/bin/env bash\nexport CLAUDE_CONFIG_DIR=\"$HOME/.claude-x\"\nexec claude \"$@\"\n", os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		name, body, mode = "wrap-claude-test.cmd", "@echo off\r\nset \"CLAUDE_CONFIG_DIR=%USERPROFILE%\\.claude-x\"\r\nclaude %*\r\n", 0o644
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(body), mode); err != nil {
		t.Fatal(err)
	}

	dir := configDirFromScript("wrap-claude-test")
	want := filepath.Join(home, ".claude-x")
	if dir != want {
		t.Fatalf("dir = %q, want %q", dir, want)
	}

	cwd := t.TempDir()
	if err := trustClaudeFolderInConfigDir(dir, cwd); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Projects map[string]map[string]any `json:"projects"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	if root.Projects[cwd]["hasTrustDialogAccepted"] != true {
		t.Fatalf("folder tidak ditandai trusted: %s", b)
	}
	// ~/.claude.json bawaan tidak disentuh
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
		t.Fatal("~/.claude.json tidak seharusnya dibuat")
	}
}

func TestConfigDirFromScriptUnknown(t *testing.T) {
	if d := configDirFromScript("tidak-ada-binary-ini"); d != "" {
		t.Fatalf("d = %q", d)
	}
	if err := trustClaudeFolderInConfigDir("", t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

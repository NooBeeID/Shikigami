package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTrustClaudeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows
	cfg := filepath.Join(home, ".claude.json")
	os.WriteFile(cfg, []byte(`{"theme":"dark","projects":{"/a":{"allowedTools":[]}}}`), 0o600)
	cwd := t.TempDir()
	if err := trustClaudeFolder(cwd); err != nil {
		t.Fatal(err)
	}
	if err := trustClaudeFolder("/a"); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Theme    string                    `json:"theme"`
		Projects map[string]map[string]any `json:"projects"`
	}
	b, _ := os.ReadFile(cfg)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Theme != "dark" || got.Projects["/a"]["hasTrustDialogAccepted"] != true || got.Projects["/a"]["allowedTools"] == nil {
		t.Fatalf("hasil tak terduga: %s", b)
	}
	r, _ := filepath.EvalSymlinks(cwd)
	if got.Projects[r]["hasTrustDialogAccepted"] != true {
		t.Fatalf("cwd tidak trusted: %s", b)
	}
}

// Claude Code di Windows menyimpan key projects dengan '/' (dan drive huruf kecil/besar);
// semua varian harus ditandai trusted agar dialog trust tidak muncul lagi.
func TestTrustKeysWindowsVariants(t *testing.T) {
	got := trustKeys(`C:\Users\x\AppData\Local\shikigami\threads\T1\master`)
	want := map[string]bool{
		`C:\Users\x\AppData\Local\shikigami\threads\T1\master`: true,
		`C:/Users/x/AppData/Local/shikigami/threads/T1/master`: true,
		`c:/Users/x/AppData/Local/shikigami/threads/T1/master`: true,
	}
	if runtime.GOOS != "windows" {
		// ToSlash tidak mengubah apa pun di unix; hanya pastikan tanpa duplikat.
		seen := map[string]bool{}
		for _, k := range got {
			if seen[k] {
				t.Fatalf("key duplikat: %q", k)
			}
			seen[k] = true
		}
		return
	}
	for _, k := range got {
		delete(want, k)
	}
	if len(want) != 0 {
		t.Fatalf("varian key hilang: %v (got %v)", want, got)
	}
}

package provider

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var trustMu sync.Mutex

// trustClaudeFolder menandai cwd sebagai trusted di ~/.claude.json agar Claude Code
// tidak menampilkan dialog "trust this folder" (yang menahan sesi tanpa input user).
// Field lain di berkas dipertahankan apa adanya; tulis atomik lewat rename.
func trustClaudeFolder(cwd string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return trustClaudeFolderAt(filepath.Join(home, ".claude.json"), cwd)
}

// trustClaudeFolderInConfigDir sama seperti trustClaudeFolder, untuk Claude Code yang
// dijalankan dengan CLAUDE_CONFIG_DIR sendiri (mis. wrapper akun kantor): berkas
// konfigurasinya <dir>/.claude.json, bukan ~/.claude.json.
func trustClaudeFolderInConfigDir(configDir, cwd string) error {
	if configDir == "" {
		return nil
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return err
	}
	return trustClaudeFolderAt(filepath.Join(configDir, ".claude.json"), cwd)
}

// configDirFromScript mencari CLAUDE_CONFIG_DIR yang di-set di skrip wrapper (.cmd/.bat/sh)
// milik binary preset, mis. `set "CLAUDE_CONFIG_DIR=%USERPROFILE%\.claude-ac"`. Hanya
// %USERPROFILE%, %HOME%, $HOME, ${HOME}, dan ~ yang diperluas; hasil yang masih memuat
// variabel lain dianggap tidak diketahui (string kosong).
func configDirFromScript(bin string) string {
	full, err := exec.LookPath(bin)
	if err != nil {
		return ""
	}
	switch strings.ToLower(filepath.Ext(full)) {
	case ".exe", ".com":
		return ""
	}
	f, err := os.Open(full)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 16<<10)
	n, _ := f.Read(buf)
	m := configDirRe.FindSubmatch(buf[:n])
	if m == nil {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(m[1]))
	for _, tok := range []string{"%USERPROFILE%", "%HOME%", "${HOME}", "$HOME"} {
		v = strings.ReplaceAll(v, tok, home)
	}
	if v == "~" || strings.HasPrefix(v, "~/") || strings.HasPrefix(v, "~\\") {
		v = home + v[1:]
	}
	if v == "" || strings.ContainsAny(v, "%$") || !filepath.IsAbs(filepath.FromSlash(v)) {
		return ""
	}
	return filepath.FromSlash(v)
}

var configDirRe = regexp.MustCompile(`CLAUDE_CONFIG_DIR=["']?([^"'\r\n]+)`)

func trustClaudeFolderAt(path, cwd string) error {
	if cwd == "" {
		return nil
	}
	trustMu.Lock()
	defer trustMu.Unlock()

	root := map[string]json.RawMessage{}
	mode := os.FileMode(0o600)
	if b, err := os.ReadFile(path); err == nil {
		if st, serr := os.Stat(path); serr == nil {
			mode = st.Mode().Perm()
		}
		if err := json.Unmarshal(b, &root); err != nil {
			return fmt.Errorf("~/.claude.json tidak valid, tidak diubah: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	projects := map[string]map[string]json.RawMessage{}
	if raw, ok := root["projects"]; ok {
		if err := json.Unmarshal(raw, &projects); err != nil {
			return fmt.Errorf("field projects tidak valid: %w", err)
		}
	}
	keys := trustKeys(cwd)
	changed := false
	for _, k := range keys {
		entry := projects[k]
		if entry == nil {
			entry = map[string]json.RawMessage{}
		}
		if string(entry["hasTrustDialogAccepted"]) == "true" {
			continue
		}
		entry["hasTrustDialogAccepted"] = json.RawMessage("true")
		projects[k] = entry
		changed = true
	}
	if !changed {
		return nil
	}
	raw, err := json.Marshal(projects)
	if err != nil {
		return err
	}
	root["projects"] = raw
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".claude.json.shikigami-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// trustKeys mengembalikan semua bentuk key projects yang mungkin dipakai Claude Code
// untuk cwd. Di Windows Claude Code menyimpan key dengan pemisah '/' (F:/a/b) dan
// kadang huruf drive kecil, sedangkan cwd dari Go memakai '\'; tanpa varian ini entri
// trust tidak pernah cocok dan dialog "trust this folder" muncul lagi.
func trustKeys(cwd string) []string {
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	bases := []string{cwd}
	if r, err := filepath.EvalSymlinks(cwd); err == nil && r != cwd {
		bases = append(bases, r)
	}
	for _, b := range bases {
		add(b)
		sl := filepath.ToSlash(b)
		add(sl)
		if len(sl) >= 2 && sl[1] == ':' {
			add(strings.ToUpper(sl[:1]) + sl[1:])
			add(strings.ToLower(sl[:1]) + sl[1:])
		}
	}
	return keys
}

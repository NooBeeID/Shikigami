package vault

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	promptPrefix  = "vault-prompt-"
	promptMaxAge  = 7 * 24 * time.Hour
	promptMaxList = 50
)

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max]) + "…"
	}
	return s
}

// ComposePrompt menyusun blok system prompt: HANYA nama + deskripsi + nama
// field. Tidak pernah memuat nilai. "" bila tidak ada entry.
func ComposePrompt(entries []AgentEntry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s) — credentials workspace ini\n\n", DisplayName, Subtitle)
	b.WriteString("Workspace ini punya Vault berisi credentials. Isinya TIDAK ditampilkan di sini; ambil lewat tool MCP shikigami-mention.\n\n")
	for i, e := range entries {
		if i >= promptMaxList {
			fmt.Fprintf(&b, "- ... dan %d entry lain (panggil vault_list)\n", len(entries)-promptMaxList)
			break
		}
		fmt.Fprintf(&b, "- %s", e.Name)
		if d := oneLine(e.Description, 140); d != "" {
			fmt.Fprintf(&b, " — %s", d)
		}
		if len(e.Fields) > 1 || (len(e.Fields) == 1 && e.Fields[0] != DefaultField) {
			fmt.Fprintf(&b, " [field: %s]", strings.Join(e.Fields, ", "))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nAturan:\n")
	b.WriteString("- Bila pengguna menulis @Vault/<nama> atau @Kekkai/<nama> (mis. @Vault/" + entries[0].Name + "), itu rujukan ke entry di atas, BUKAN berkas atau agent. Jangan mencoba membaca berkas bernama itu.\n")
	b.WriteString("- Pakai tool vault_run (disarankan): perintah dijalankan dengan credentials sebagai environment variable dan outputnya di-scrub. Contoh: env {\"API_TOKEN\":\"<nama>\"} lalu pakai $API_TOKEN di perintah. Untuk field tertentu: \"<nama>.<field>\".\n")
	b.WriteString("- vault_get hanya bila nilai mentah benar-benar diperlukan; pengguna mungkin diminta menyetujui. Nilainya akan masuk ke percakapan ini.\n")
	b.WriteString("- JANGAN mencetak, mengulang, menulis ke berkas, meng-commit, atau menaruh nilai credentials di argumen perintah, log, atau pesan ke agent lain.\n")
	b.WriteString("- Daftar di atas bisa berubah; panggil vault_list bila ragu.\n")
	return b.String()
}

// WritePromptFile menulis teks ke <dir>/vault-prompt-<hex>.md (0600) dan
// membersihkan berkas lama.
func WritePromptFile(dir, text string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	path := filepath.Join(dir, promptPrefix+hex.EncodeToString(raw[:])+".md")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	_ = os.Chmod(path, 0o600)
	if es, err := os.ReadDir(dir); err == nil {
		for _, e := range es {
			if !strings.HasPrefix(e.Name(), promptPrefix) {
				continue
			}
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > promptMaxAge {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	return path, nil
}

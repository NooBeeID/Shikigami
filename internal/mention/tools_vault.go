package mention

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/vault"
)

// VaultAPI dipenuhi *vault.Manager. Workspace SELALU berasal dari token sesi
// pemanggil (caller), tidak pernah dari argumen agent.
type VaultAPI interface {
	ListForAgent(ws, actor string) ([]vault.AgentEntry, error)
	Get(ctx context.Context, ws, sessionID, name, field string) (string, error)
	Run(ctx context.Context, ws, sessionID string, req vault.RunRequest) (vault.RunResult, error)
}

var _ VaultAPI = (*vault.Manager)(nil)

// Batas panggilan tool vault per sesi.
const (
	vaultRateLimit  = 30
	vaultRateWindow = time.Minute
)

var vaultLimiter = &rateLimiter{hits: map[string][]time.Time{}}

type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (r *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	kept := r.hits[key][:0]
	for _, t := range r.hits[key] {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		r.hits[key] = kept
		return false
	}
	r.hits[key] = append(kept, now)
	return true
}

func vaultToolDefs() []toolDef {
	return []toolDef{
		{
			Name:        "vault_list",
			Description: "Daftar entry Vault (Kekkai) workspace ini: nama, deskripsi, jenis, nama field. Tidak mengembalikan nilai.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		},
		{
			Name: "vault_run",
			Description: "DISARANKAN. Jalankan perintah shell dengan credentials Vault diinjeksi sebagai environment variable (hanya di proses anak). " +
				"Nilai tidak pernah dikembalikan; output di-scrub. Pakai $NAMA_ENV di perintah, jangan menaruh nilai di perintah.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string", "description": "Perintah shell; rujuk secret lewat env var, mis. curl -H \"Authorization: Bearer $API_TOKEN\" ..."},
					"env":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "Peta NAMA_ENV -> entry atau entry.field (mis. {\"API_TOKEN\":\"stripe\", \"DB_USER\":\"prod-db.user\"}); awalan @Vault/ atau @Kekkai/ boleh"},
					"cwd":     map[string]any{"type": "string", "description": "Direktori kerja (default: direktori sesi Anda)"},
					"timeout": map[string]any{"type": "integer", "minimum": 1, "maximum": 300, "description": "Detik (default 60)"},
				},
				"required": []string{"command"},
			},
		},
		{
			Name: "vault_get",
			Description: "Ambil NILAI MENTAH satu entry Vault. Nilai masuk ke konteks/transkrip Anda; gunakan hanya bila vault_run tidak cukup. " +
				"Jangan mencetak ulang, menulis ke berkas, commit, atau log. Dapat meminta persetujuan pengguna (menunggu hingga ~90 detik).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string", "description": "Nama entry (awalan @Vault/ atau @Kekkai/ boleh)"},
					"field": map[string]any{"type": "string", "description": "Nama field (default: value)"},
				},
				"required": []string{"name"},
			},
		},
	}
}

func isVaultTool(name string) bool {
	return name == "vault_list" || name == "vault_run" || name == "vault_get"
}

func callVaultTool(ctx context.Context, rt *Runtime, c caller, name string, args json.RawMessage) toolResult {
	if rt.Vault == nil {
		return toolError(errors.New("vault tidak tersedia"))
	}
	if !vaultLimiter.allow(c.SessionID, vaultRateLimit, vaultRateWindow) {
		return toolError(errors.New("terlalu banyak panggilan vault; coba lagi sebentar"))
	}
	ws := c.WorkspaceID // satu-satunya sumber workspace
	actor := "agent:" + c.SessionID
	switch name {
	case "vault_list":
		l, err := rt.Vault.ListForAgent(ws, actor)
		if err != nil {
			return toolError(err)
		}
		return toolJSON(l)
	case "vault_get":
		var a struct {
			Name  string `json:"name"`
			Field string `json:"field"`
		}
		if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Name) == "" {
			return toolError(fmt.Errorf("%w: name wajib diisi", ErrInvalid))
		}
		v, err := rt.Vault.Get(ctx, ws, c.SessionID, a.Name, a.Field)
		if err != nil {
			return toolError(err)
		}
		return toolText(v)
	default: // vault_run
		var a struct {
			Command string            `json:"command"`
			Env     map[string]string `json:"env"`
			Cwd     string            `json:"cwd"`
			Timeout int               `json:"timeout"`
		}
		if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Command) == "" {
			return toolError(fmt.Errorf("%w: command wajib diisi", ErrInvalid))
		}
		cwd := a.Cwd
		if strings.TrimSpace(cwd) == "" {
			cwd = c.Cwd
		}
		res, err := rt.Vault.Run(ctx, ws, c.SessionID, vault.RunRequest{
			Command: a.Command, Env: a.Env, Cwd: cwd, Timeout: time.Duration(a.Timeout) * time.Second,
		})
		if err != nil {
			return toolError(err)
		}
		return toolJSON(res)
	}
}

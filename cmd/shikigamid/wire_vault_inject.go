package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/provider"
	"github.com/NooBeeID/shikigami/internal/vault"
)

func init() {
	RegisterModule("vault-inject", func(srv *ipc.Server, d *Deps) {
		// OnReady + nama modul setelah "grimoire-inject" => kontribusi ini jalan
		// SESUDAH grimoire, sehingga bisa menggabung ke --append-system-prompt-file miliknya.
		d.OnReady(func() { wireVaultInject(d) })
	})
}

// vaultInjectEnabled membaca WorkspaceConfig.VaultInject lewat IPC internal.
// Gagal membaca -> default aktif.
func vaultInjectEnabled(socket, workspaceID string) bool {
	c, err := ipc.Dial(socket)
	if err != nil {
		return true
	}
	defer c.Close()
	var raw json.RawMessage
	if err := c.Call("workspace.list", struct{}{}, &raw); err != nil {
		return true
	}
	type ws struct {
		ID     string `json:"id"`
		Config struct {
			VaultInject *bool `json:"vaultInject"`
		} `json:"config"`
	}
	var list []ws
	if err := json.Unmarshal(raw, &list); err != nil {
		var obj struct {
			Workspaces []ws `json:"workspaces"`
		}
		if json.Unmarshal(raw, &obj) != nil {
			return true
		}
		list = obj.Workspaces
	}
	for _, w := range list {
		if w.ID == workspaceID && w.Config.VaultInject != nil {
			return *w.Config.VaultInject
		}
	}
	return true
}

func vaultInjectApply(ctx *provider.LaunchContext, d *Deps, m *vault.Manager, logger *slog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			logger.Warn("vault: panic di launch contribution", "panic", r)
		}
	}()
	// Prompt menyebut tool MCP, jadi hanya untuk provider yang MCP-nya terpasang.
	if ctx == nil || ctx.Provider == nil || ctx.Provider.ID() != provider.IDClaude || !ctx.Provider.Capabilities().MCP {
		return
	}
	ws := ctx.Session.WorkspaceID
	if ws == "" || !vaultInjectEnabled(d.SocketPath, ws) {
		return
	}
	entries, err := m.PromptEntries(ws)
	if err != nil {
		logger.Warn("vault: gagal membaca daftar entry untuk prompt", "err", err)
		return
	}
	text := vault.ComposePrompt(entries)
	if text == "" {
		return
	}
	runDir := filepath.Join(d.DataDir, "run")
	// Sudah ada --append-system-prompt-file (mis. grimoire): gabungkan, jangan gandakan.
	for i, a := range ctx.Args {
		if a == "--append-system-prompt-file" && i+1 < len(ctx.Args) {
			prev, err := os.ReadFile(ctx.Args[i+1])
			if err != nil {
				logger.Warn("vault: gagal membaca prompt yang ada; vault tidak disuntik", "err", err)
				return
			}
			path, err := vault.WritePromptFile(runDir, strings.TrimRight(string(prev), "\n")+"\n\n"+text)
			if err != nil {
				logger.Warn("vault: gagal menulis prompt", "err", err)
				return
			}
			ctx.Args[i+1] = path
			return
		}
	}
	path, err := vault.WritePromptFile(runDir, text)
	if err != nil {
		logger.Warn("vault: gagal menulis prompt", "err", err)
		return
	}
	ctx.Args = append(ctx.Args, "--append-system-prompt-file", path)
}

var vaultInjectOnce sync.Once

func wireVaultInject(d *Deps) {
	v, ok := d.Lookup("vault.manager")
	m, ok2 := v.(*vault.Manager)
	if !ok || !ok2 || m == nil {
		return
	}
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	vaultInjectOnce.Do(func() {
		provider.RegisterLaunchContribution(func(ctx *provider.LaunchContext) {
			vaultInjectApply(ctx, d, m, logger)
		})
	})
}

package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NooBeeID/shikigami/internal/provider"
	"github.com/NooBeeID/shikigami/internal/session"
	"github.com/NooBeeID/shikigami/internal/vault"
)

func testVaultManager(t *testing.T, dir string) *vault.Manager {
	t.Helper()
	s, err := vault.NewPlatformSealer(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := vault.NewManager(dir, s, nil)
	if _, err := m.Upsert("WS1", vault.Input{Name: "stripe", Description: "kunci api", Fields: map[string]string{"value": "TOPSECRET-value-1"}}); err != nil {
		t.Fatal(err)
	}
	return m
}

func claudeCtx(ws string, args ...string) *provider.LaunchContext {
	p, _ := provider.Get(provider.IDClaude)
	return &provider.LaunchContext{Session: session.SessionSpec{WorkspaceID: ws}, Provider: p, Args: args}
}

func TestVaultInjectClaudeFreshAndMerge(t *testing.T) {
	dir := t.TempDir()
	d := &Deps{DataDir: dir}
	m := testVaultManager(t, dir)
	lg := slog.Default()

	ctx := claudeCtx("WS1")
	vaultInjectApply(ctx, d, m, lg)
	if len(ctx.Args) != 2 || ctx.Args[0] != "--append-system-prompt-file" {
		t.Fatalf("args: %v", ctx.Args)
	}
	b, _ := os.ReadFile(ctx.Args[1])
	if !strings.Contains(string(b), "stripe") || strings.Contains(string(b), "TOPSECRET") {
		t.Fatalf("isi prompt: %s", b)
	}

	// sudah ada file dari grimoire: digabung, tidak digandakan
	gp := filepath.Join(dir, "grim.md")
	_ = os.WriteFile(gp, []byte("LAWS GRIMOIRE"), 0o600)
	ctx = claudeCtx("WS1", "--append-system-prompt-file", gp)
	vaultInjectApply(ctx, d, m, lg)
	if len(ctx.Args) != 2 || ctx.Args[1] == gp {
		t.Fatalf("args: %v", ctx.Args)
	}
	b, _ = os.ReadFile(ctx.Args[1])
	if !strings.Contains(string(b), "LAWS GRIMOIRE") || !strings.Contains(string(b), "stripe") {
		t.Fatalf("merge: %s", b)
	}

	// workspace tanpa entry / provider lain: tak berubah
	ctx = claudeCtx("WS-KOSONG")
	vaultInjectApply(ctx, d, m, lg)
	if len(ctx.Args) != 0 {
		t.Fatalf("workspace kosong: %v", ctx.Args)
	}
	cp, _ := provider.Get(provider.IDCodex)
	ctx = &provider.LaunchContext{Session: session.SessionSpec{WorkspaceID: "WS1"}, Provider: cp}
	vaultInjectApply(ctx, d, m, lg)
	if len(ctx.Args) != 0 {
		t.Fatalf("codex tak boleh disuntik: %v", ctx.Args)
	}
}

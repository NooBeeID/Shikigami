package provider

import (
	"strings"
	"testing"

	"github.com/NooBeeID/shikigami/internal/session"
)

func withPreset(t *testing.T, spec PresetSpec) {
	t.Helper()
	SetPresetSource(func(id string) (PresetSpec, bool) { return spec, id == "p1" })
	t.Cleanup(func() { SetPresetSource(nil) })
}

func TestLauncherPresetOverridesBinaryKeepsAutoFlag(t *testing.T) {
	withPreset(t, PresetSpec{ProviderID: IDClaude, Binary: "preset-bin-fiktif", Args: []string{claudeSkipPermissionsFlag, "--foo"}, Env: map[string]string{"AC_X": "1"}})
	cmd, args, env := Launcher{}.Command(session.SessionSpec{ProviderID: IDClaude, Preset: "p1", Cwd: t.TempDir()})
	if cmd != "preset-bin-fiktif" {
		t.Fatalf("cmd=%q", cmd)
	}
	n := 0
	for _, a := range args {
		if a == claudeSkipPermissionsFlag {
			n++
		}
	}
	if n != 1 || !contains(args, "--foo") {
		t.Fatalf("args=%v", args)
	}
	if !containsEnv(env, "AC_X=1") {
		t.Fatal("env preset tidak ikut")
	}
}

func TestLauncherPresetAddsAutoFlagWhenMissing(t *testing.T) {
	withPreset(t, PresetSpec{ProviderID: IDClaude, Binary: "claude-ac"})
	_, args, _ := Launcher{}.Command(session.SessionSpec{ProviderID: IDClaude, Preset: "p1", Cwd: t.TempDir()})
	if !contains(args, claudeSkipPermissionsFlag) {
		t.Fatalf("flag otomatis hilang: %v", args)
	}
}

func TestLauncherWithoutPresetUnchanged(t *testing.T) {
	cmd, _, _ := Launcher{}.Command(session.SessionSpec{ProviderID: IDClaude, Cwd: t.TempDir()})
	if cmd != "claude" {
		t.Fatalf("cmd=%q", cmd)
	}
}

func TestValidatePreset(t *testing.T) {
	SetPresetSource(nil)
	if _, err := ValidatePreset("p1"); err == nil || !strings.Contains(err.Error(), "tidak ditemukan") {
		t.Fatalf("err=%v", err)
	}
	withPreset(t, PresetSpec{ProviderID: IDClaude, Binary: "binary-yang-pasti-tidak-ada-xyz"})
	if _, err := ValidatePreset("p1"); err == nil || !strings.Contains(err.Error(), "binary-yang-pasti-tidak-ada-xyz") {
		t.Fatalf("err=%v", err)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func containsEnv(l []string, s string) bool { return contains(l, s) }

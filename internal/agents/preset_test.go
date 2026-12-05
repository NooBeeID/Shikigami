package agents

import (
	"path/filepath"
	"testing"
)

func withPresets(t *testing.T, m map[string]string) {
	t.Helper()
	old := PresetLookup
	PresetLookup = func(id string) (string, bool) { p, ok := m[id]; return p, ok }
	t.Cleanup(func() { PresetLookup = old })
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return Open(filepath.Join(t.TempDir(), "agents.json"), globalLookup{})
}

func TestUpsertAgentPreset(t *testing.T) {
	withPresets(t, map[string]string{"p-kantor": "claude", "p-codex": "codex"})
	s := newStore(t)

	a, err := s.UpsertAgent(AgentInput{Name: "kantor", CategoryID: idExecutor, ProviderID: "claude", PresetID: "p-kantor"})
	if err != nil {
		t.Fatalf("preset yang cocok ditolak: %v", err)
	}
	if a.PresetID != "p-kantor" {
		t.Fatalf("PresetID = %q", a.PresetID)
	}
	if _, list := s.List(); len(list) != 1 || list[0].PresetID != "p-kantor" {
		t.Fatalf("preset tidak tersimpan: %+v", list)
	}

	// Mengosongkan preset kembali ke bawaan provider.
	a, err = s.UpsertAgent(AgentInput{ID: a.ID, Name: "kantor", CategoryID: idExecutor, ProviderID: "claude"})
	if err != nil || a.PresetID != "" {
		t.Fatalf("kosongkan preset: %+v %v", a, err)
	}
}

func TestUpsertAgentPresetInvalid(t *testing.T) {
	withPresets(t, map[string]string{"p-codex": "codex"})
	s := newStore(t)
	for name, in := range map[string]AgentInput{
		"tidak ada":     {Name: "a", CategoryID: idExecutor, ProviderID: "claude", PresetID: "hilang"},
		"provider beda": {Name: "b", CategoryID: idExecutor, ProviderID: "claude", PresetID: "p-codex"},
	} {
		if _, err := s.UpsertAgent(in); err == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
	PresetLookup = nil
	if _, err := s.UpsertAgent(AgentInput{Name: "c", CategoryID: idExecutor, ProviderID: "claude", PresetID: "x"}); err == nil {
		t.Error("tanpa PresetLookup, presetId harus ditolak")
	}
}

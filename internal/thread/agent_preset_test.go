package thread

import (
	"strings"
	"testing"

	"github.com/NooBeeID/shikigami/internal/agents"
	"github.com/NooBeeID/shikigami/internal/provider"
)

func TestAgentProviderWithPreset(t *testing.T) {
	provider.SetPresetSource(func(id string) (provider.PresetSpec, bool) {
		switch id {
		case "ada":
			return provider.PresetSpec{ProviderID: provider.IDClaude, Binary: "sh"}, true // sh selalu ada
		case "binhilang":
			return provider.PresetSpec{ProviderID: provider.IDClaude, Binary: "claude-tidak-ada-xyz"}, true
		}
		return provider.PresetSpec{}, false
	})
	t.Cleanup(func() { provider.SetPresetSource(nil) })

	// Preset dengan binary kustom valid tanpa bergantung pada binary "claude" bawaan.
	p, err := agentProvider(agents.Agent{Name: "kantor", ProviderID: provider.IDClaude, PresetID: "ada"})
	if err != nil || p.ID() != provider.IDClaude {
		t.Fatalf("preset valid ditolak: %v", err)
	}
	for _, id := range []string{"binhilang", "tidak-ada"} {
		_, err = agentProvider(agents.Agent{Name: "kantor", ProviderID: provider.IDClaude, PresetID: id})
		if err == nil || !strings.Contains(err.Error(), "kantor") {
			t.Errorf("preset %q: error = %v", id, err)
		}
	}
}

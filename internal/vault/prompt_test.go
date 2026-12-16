package vault

import (
	"strings"
	"testing"
)

func TestComposePromptNoValuesAndRules(t *testing.T) {
	m, _ := newTestManager(t)
	f := false
	mustUpsert(t, m, Input{Name: "stripe", Description: "API\nkey\tprod  ", RequireConfirm: &f, Fields: map[string]string{"value": secretVal}})
	mustUpsert(t, m, Input{Name: "db", Kind: KindPassword, Fields: map[string]string{"user": "adminuser1", "pass": secretVal + "2"}})
	es, _ := m.PromptEntries(testWS)
	p := ComposePrompt(es)
	for _, bad := range []string{secretVal, "adminuser1"} {
		if strings.Contains(p, bad) {
			t.Fatalf("prompt memuat nilai %q", bad)
		}
	}
	for _, want := range []string{"- stripe — API key prod", "- db [field: pass, user]", "@Vault/", "@Kekkai/", "vault_run", "vault_get", "vault_list", DisplayName, Subtitle} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt kurang %q:\n%s", want, p)
		}
	}
	if ComposePrompt(nil) != "" {
		t.Fatal("tanpa entry tidak boleh ada prompt")
	}
	if n := len(m.Audit(testWS, 100)); n != 2 { // hanya create x2; PromptEntries tak diaudit
		t.Fatalf("audit: %d", n)
	}
}

func TestWritePromptFile(t *testing.T) {
	p, err := WritePromptFile(t.TempDir(), "halo")
	if err != nil || !strings.Contains(p, promptPrefix) {
		t.Fatal(err, p)
	}
}

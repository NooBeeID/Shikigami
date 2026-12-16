package mention

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NooBeeID/shikigami/internal/vault"
)

type fakeVault struct{ lastWS, lastSession, lastCwd string }

func (f *fakeVault) ListForAgent(ws, actor string) ([]vault.AgentEntry, error) {
	f.lastWS = ws
	return []vault.AgentEntry{{Name: "api", Fields: []string{"value"}}}, nil
}
func (f *fakeVault) Get(_ context.Context, ws, sid, name, field string) (string, error) {
	f.lastWS, f.lastSession = ws, sid
	return "the-value", nil
}
func (f *fakeVault) Run(_ context.Context, ws, sid string, r vault.RunRequest) (vault.RunResult, error) {
	f.lastWS, f.lastSession, f.lastCwd = ws, sid, r.Cwd
	return vault.RunResult{Output: "ok"}, nil
}

func TestVaultToolsScopedToCallerWorkspace(t *testing.T) {
	fv := &fakeVault{}
	rt := &Runtime{Vault: fv}
	c := caller{SessionID: "sess1", WorkspaceID: "wsA", Cwd: "/work"}
	// agen mencoba menyelundupkan workspaceId lewat argumen: harus diabaikan
	args := json.RawMessage(`{"name":"api","command":"echo","workspaceId":"wsB","workspace":"wsB"}`)
	for _, tool := range []string{"vault_list", "vault_get", "vault_run"} {
		fv.lastWS = ""
		res := callTool(context.Background(), rt, c, tool, args)
		if res.IsError {
			t.Fatalf("%s: %+v", tool, res)
		}
		if fv.lastWS != "wsA" {
			t.Fatalf("%s memakai workspace %q, harus wsA", tool, fv.lastWS)
		}
	}
	if fv.lastCwd != "/work" || fv.lastSession != "sess1" {
		t.Fatalf("cwd/session: %q %q", fv.lastCwd, fv.lastSession)
	}
}

func TestVaultToolsAbsentWithoutVault(t *testing.T) {
	for _, d := range toolDefs(&Runtime{}) {
		if isVaultTool(d.Name) {
			t.Fatalf("tool %s tidak boleh ditawarkan tanpa Vault", d.Name)
		}
	}
	n := 0
	for _, d := range toolDefs(&Runtime{Vault: &fakeVault{}}) {
		if isVaultTool(d.Name) {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("harus 3 tool vault, dapat %d", n)
	}
	if res := callTool(context.Background(), &Runtime{}, caller{}, "vault_list", nil); !res.IsError {
		t.Fatal("tanpa Vault harus galat")
	}
}

func TestVaultRateLimit(t *testing.T) {
	rt := &Runtime{Vault: &fakeVault{}}
	c := caller{SessionID: "rate-sess", WorkspaceID: "w"}
	var blocked bool
	for i := 0; i < vaultRateLimit+5; i++ {
		if r := callTool(context.Background(), rt, c, "vault_list", nil); r.IsError {
			blocked = true
		}
	}
	if !blocked {
		t.Fatal("rate limit harus aktif")
	}
}

func TestVaultToolsRejectNoToken(t *testing.T) {
	rt := &Runtime{Vault: &fakeVault{}}
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"vault_list"}}`))
	rec := httptest.NewRecorder()
	handler(rt)(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token harus 401, dapat %d", rec.Code)
	}
}

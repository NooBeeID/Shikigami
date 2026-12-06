package status

import "testing"

// PromptSubmits menghitung event UserPromptSubmit, termasuk saat status sudah
// "running" (Set tidak berubah), karena itulah satu-satunya bukti bahwa prompt
// benar-benar ter-submit (SessionStart juga membuat status running).
func TestPromptSubmitsCountsOnlyUserPromptSubmit(t *testing.T) {
	e := newListenerEngine()
	e.RegisterLaunch(LaunchInfo{Token: "tok", WorkspaceID: "ws1", ProviderID: "claude"})

	if err := e.Apply("s1", HookSessionStart, nil); err != nil {
		t.Fatal(err)
	}
	n, reliable := e.PromptSubmits("s1")
	if n != 0 || !reliable {
		t.Fatalf("setelah SessionStart: n=%d reliable=%v, want 0 true", n, reliable)
	}

	_ = e.Apply("s1", HookUserPromptSubmit, nil)
	if n, _ := e.PromptSubmits("s1"); n != 1 {
		t.Fatalf("setelah UserPromptSubmit: n=%d, want 1", n)
	}

	_ = e.Apply("s1", HookStop, nil)
	if n, _ := e.PromptSubmits("s1"); n != 1 {
		t.Fatalf("Stop tidak boleh menambah: n=%d, want 1", n)
	}

	// status sudah running dari prompt sebelumnya? Paksa running lalu submit lagi.
	_ = e.Apply("s1", HookSessionStart, nil)
	_ = e.Apply("s1", HookUserPromptSubmit, nil)
	if n, _ := e.PromptSubmits("s1"); n != 2 {
		t.Fatalf("submit kedua saat status sudah running: n=%d, want 2", n)
	}
}

// Sesi tanpa hooks aktif (tidak terikat launch token) tidak bisa dikonfirmasi.
func TestPromptSubmitsUnreliableWithoutHooks(t *testing.T) {
	e := newListenerEngine()
	if _, reliable := e.PromptSubmits("s1"); reliable {
		t.Fatal("sesi tanpa token seharusnya tidak reliable")
	}
}

// Agent yang baru start (SessionStart tanpa prompt) menunggu input: harus idle agar
// antrean pesan thread bisa terkirim tanpa user mengetik dulu.
func TestSessionStartLeavesFreshSessionIdle(t *testing.T) {
	e := newListenerEngine()
	e.RegisterLaunch(LaunchInfo{Token: "tok", WorkspaceID: "ws1", ProviderID: "claude"})

	_ = e.Apply("s1", HookUserPromptSubmit, nil)
	if st, _ := e.Get("s1"); st.Status != StatusRunning {
		t.Fatalf("setelah prompt: %s, want running", st.Status)
	}
	e2 := newListenerEngine()
	e2.RegisterLaunch(LaunchInfo{Token: "tok", WorkspaceID: "ws1", ProviderID: "claude"})
	_ = e2.Apply("s1", HookSessionStart, map[string]any{"source": "startup"})
	if st, _ := e2.Get("s1"); !isIdleStatus(st.Status) {
		t.Fatalf("setelah SessionStart startup: %s, want idle", st.Status)
	}

	// hook SessionStart yang telat (setelah prompt pertama) tidak menimpa running
	e3 := newListenerEngine()
	e3.RegisterLaunch(LaunchInfo{Token: "tok", WorkspaceID: "ws1", ProviderID: "claude"})
	_ = e3.Apply("s1", HookUserPromptSubmit, nil)
	_ = e3.Apply("s1", HookSessionStart, map[string]any{"source": "startup"})
	if st, _ := e3.Get("s1"); st.Status != StatusRunning {
		t.Fatalf("SessionStart telat menimpa running: %s", st.Status)
	}

	// compact terjadi di tengah kerja: tetap running
	e4 := newListenerEngine()
	e4.RegisterLaunch(LaunchInfo{Token: "tok", WorkspaceID: "ws1", ProviderID: "claude"})
	_ = e4.Apply("s1", HookSessionStart, map[string]any{"source": "compact"})
	if st, _ := e4.Get("s1"); st.Status != StatusRunning {
		t.Fatalf("SessionStart compact: %s, want running", st.Status)
	}
}

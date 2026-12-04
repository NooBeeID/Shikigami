package webui

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

type fakeTS struct {
	mu    sync.Mutex
	calls []string
	json  string
}

func (f *fakeTS) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.Join(args, " "))
	switch {
	case len(args) >= 2 && args[0] == "status":
		return []byte(`{"BackendState":"Running","Self":{"DNSName":"noobee.tail1.ts.net."}}`), nil
	case len(args) >= 2 && args[0] == "serve" && args[1] == "status":
		return []byte(f.json), nil
	}
	return nil, nil
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func newMgr(t *testing.T) (*Manager, *fakeTS, string) {
	t.Helper()
	dir := t.TempDir()
	is := ipc.NewServer(filepath.Join(dir, "ipc.sock"), slog.New(slog.DiscardHandler))
	m := NewManager(dir, is, fstest.MapFS{"index.html": {Data: []byte("ok")}}, slog.New(slog.DiscardHandler))
	f := &fakeTS{}
	m.ts = f.run
	t.Cleanup(m.Close)
	return m, f, dir
}

func TestManagerStartStopPersists(t *testing.T) {
	m, _, dir := newMgr(t)
	port := freePort(t)
	if err := m.Configure(Config{Port: port, NoAuth: true, AllowHosts: []string{" HTTPS://Noobee.tail1.ts.net/ ", "noobee.tail1.ts.net"}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	st := m.Status(context.Background())
	if !st.Running || !st.Config.Enabled || len(st.Config.AllowHosts) != 1 || st.Config.AllowHosts[0] != "noobee.tail1.ts.net" {
		t.Fatalf("status: %+v", st)
	}
	resp, err := http.Get("http://" + st.Addr + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden { // Host 127.0.0.1 tidak ada di daftar eksplisit? localhost tetap boleh
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("session = %d", resp.StatusCode)
		}
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if m.Status(context.Background()).Running {
		t.Fatal("harus berhenti")
	}
	// Pengaturan bertahan setelah daemon dimulai ulang.
	m2 := NewManager(dir, m.ipc, nil, slog.New(slog.DiscardHandler))
	if c := m2.cfg; c.Port != port || !c.NoAuth || c.Enabled {
		t.Fatalf("config termuat: %+v", c)
	}
}

func TestManagerConfigureRestartsAndTailscale(t *testing.T) {
	m, f, _ := newMgr(t)
	p1, p2 := freePort(t), freePort(t)
	if err := m.Configure(Config{Port: p1, TailscaleServe: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Configure(Config{Port: p2, TailscaleServe: true}); err != nil {
		t.Fatal(err)
	}
	st := m.Status(context.Background())
	if !strings.HasSuffix(st.Addr, ":"+strconv.Itoa(p2)) {
		t.Fatalf("addr = %s, mau port %d", st.Addr, p2)
	}
	_ = m.Stop()
	joined := strings.Join(f.calls, "|")
	for _, want := range []string{"serve --bg " + strconv.Itoa(p1), "serve --bg " + strconv.Itoa(p2), "serve --https=443 off"} {
		if !strings.Contains(joined, want) {
			t.Errorf("perintah tailscale %q tidak dipanggil: %s", want, joined)
		}
	}
}

func TestManagerStatusTailscaleInfo(t *testing.T) {
	m, f, _ := newMgr(t)
	f.json = `{"Web":{"x":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:8787"}}}}}`
	st := m.Status(context.Background())
	if !st.Tailscale.Running || st.Tailscale.DNSName != "noobee.tail1.ts.net" || !st.Tailscale.Serving {
		t.Fatalf("tailscale: %+v", st.Tailscale)
	}
}

func TestManagerValidationAndForced(t *testing.T) {
	m, _, _ := newMgr(t)
	if err := m.Configure(Config{Port: 70000}); err == nil {
		t.Fatal("port tidak valid harus ditolak")
	}
	if err := m.Configure(Config{Port: 8787, AllowHosts: []string{"a b"}}); err == nil {
		t.Fatal("host tidak valid harus ditolak")
	}
	port := freePort(t)
	if err := m.StartForced(Options{Addr: "127.0.0.1:" + strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(); err == nil || m.Configure(Config{Port: 1}) == nil {
		t.Fatal("mode flag tidak boleh diubah dari UI")
	}
	if !m.Status(context.Background()).Forced {
		t.Fatal("Forced harus true")
	}
}

func TestManagerListenFailure(t *testing.T) {
	m, _, _ := newMgr(t)
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	if err := m.Configure(Config{Port: l.Addr().(*net.TCPAddr).Port}); err != nil {
		t.Fatal(err)
	}
	err := m.Start()
	if err == nil {
		t.Fatal("port terpakai harus gagal")
	}
	if m.Status(context.Background()).Config.Enabled {
		t.Fatal("Enabled harus kembali false")
	}
}

func TestManagerConfigureInvalidatesTailscaleCache(t *testing.T) {
	m, f, _ := newMgr(t)
	f.json = `{"Web":{"x":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:8787"}}}}}`
	if !m.Status(context.Background()).Tailscale.Serving {
		t.Fatal("port 8787 harus terdeteksi dipublikasikan")
	}
	if err := m.Configure(Config{Port: 8799}); err != nil {
		t.Fatal(err)
	}
	if m.Status(context.Background()).Tailscale.Serving {
		t.Fatal("setelah ganti port, status serving harus dihitung ulang")
	}
}

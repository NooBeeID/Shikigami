package main

import (
	"testing"

	"github.com/NooBeeID/shikigami/internal/paths"
	"github.com/NooBeeID/shikigami/internal/remote"
)

func newTestBridge(t *testing.T) *Bridge {
	t.Helper()
	t.Setenv(paths.EnvDataDir, t.TempDir())
	return NewBridge()
}

func TestHostSaveListRemove(t *testing.T) {
	b := newTestBridge(t)
	if err := b.HostSave(remote.Host{Name: "rumah", Target: "me@100.64.0.5"}); err != nil {
		t.Fatal(err)
	}
	l, err := b.HostList()
	if err != nil || len(l) != 1 || l[0].Name != "rumah" {
		t.Fatalf("list: %+v %v", l, err)
	}
	if err := b.HostRemove("rumah"); err != nil {
		t.Fatal(err)
	}
	if l, _ := b.HostList(); len(l) != 0 {
		t.Fatalf("harus kosong: %+v", l)
	}
}

func TestHostSaveRejectsInvalid(t *testing.T) {
	b := newTestBridge(t)
	if err := b.HostSave(remote.Host{Name: "x", Target: "-oProxyCommand=evil"}); err == nil {
		t.Fatal("target berawalan '-' harus ditolak")
	}
}

func TestHostConnectUnknownKeepsLocal(t *testing.T) {
	b := newTestBridge(t)
	st, err := b.HostConnect("tidak-ada")
	if err == nil {
		t.Fatal("host tak dikenal harus galat")
	}
	if st.Active != "" {
		t.Fatalf("harus tetap di local, dapat %q", st.Active)
	}
}

func TestHostRemoveActiveRefused(t *testing.T) {
	b := newTestBridge(t)
	_ = b.HostSave(remote.Host{Name: "rumah", Target: "me@h"})
	b.hosts.active = "rumah"
	if err := b.HostRemove("rumah"); err == nil {
		t.Fatal("host aktif tidak boleh dihapus")
	}
}

func TestHostStatusLocalAlwaysConnected(t *testing.T) {
	b := newTestBridge(t)
	if st := b.HostStatus(); st.Active != "" || st.State != "connected" {
		t.Fatalf("status local: %+v", st)
	}
}

func TestHostConnectFailureRestoresPrevious(t *testing.T) {
	b := newTestBridge(t)
	// Host valid tapi tidak terjangkau: koneksi harus gagal cepat dan tidak mengubah host aktif.
	t.Setenv(remote.EnvSSH, "definitely-not-an-ssh-binary")
	_ = b.HostSave(remote.Host{Name: "mati", Target: "me@127.0.0.1", OS: "linux"})
	b.hosts.active = "" // local
	// Hindari dial lokal sungguhan: pada kegagalan, rollback memanggil connect() lokal,
	// yang tak punya daemon di test ini; cukup periksa host aktif akhir.
	_, err := b.HostConnect("mati")
	if err == nil {
		t.Fatal("harus gagal")
	}
	if b.hosts.active != "" {
		t.Fatalf("host aktif harus kembali ke local, dapat %q", b.hosts.active)
	}
}

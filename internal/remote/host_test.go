package remote

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostValidate(t *testing.T) {
	ok := Host{Name: "rumah", Target: "reyhan@100.64.0.5", Port: 22}
	if err := ok.Validate(); err != nil {
		t.Fatalf("host sah ditolak: %v", err)
	}
	bad := []Host{
		{Name: "", Target: "a@b"},
		{Name: "local", Target: "a@b"},
		{Name: "x y", Target: "a@b"},
		{Name: "x", Target: ""},
		{Name: "x", Target: "-oProxyCommand=evil"},
		{Name: "x", Target: "a@b c"},
		{Name: "x", Target: "a@b", Port: 70000},
		{Name: "x", Target: "a@b", Identity: "-evil"},
		{Name: "x", Target: "a@b", OS: "plan9"},
	}
	for _, h := range bad {
		if err := h.Validate(); err == nil {
			t.Errorf("host %+v seharusnya ditolak", h)
		}
	}
}

func TestStoreCRUD(t *testing.T) {
	s := OpenStore(filepath.Join(t.TempDir(), "hosts.json"))
	if l, err := s.List(); err != nil || len(l) != 0 {
		t.Fatalf("list awal: %v %v", l, err)
	}
	if err := s.Put(Host{Name: "b", Target: "u@b"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(Host{Name: "a", Target: "u@a", Port: 2222}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(Host{Name: "a", Target: "u@a2"}); err != nil { // ganti
		t.Fatal(err)
	}
	l, _ := s.List()
	if len(l) != 2 || l[0].Name != "a" || l[0].Target != "u@a2" {
		t.Fatalf("hasil tak terduga: %+v", l)
	}
	if _, err := s.Get("zzz"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("harus ErrNotFound: %v", err)
	}
	if err := s.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus ganda harus ErrNotFound: %v", err)
	}
	if err := s.Put(Host{Name: "bad name", Target: "u@b"}); err == nil {
		t.Fatal("Put harus memvalidasi")
	}
}

func TestRemoteCommand(t *testing.T) {
	u := Host{Name: "n", Target: "u@h", OS: "linux"}
	if got := u.RemoteCommand("proxy"); got != `exec "$HOME/.shikigami/bin/shikigamid" proxy` {
		t.Errorf("unix default: %q", got)
	}
	u.BinPath = "/opt/o'neil/shikigamid"
	if got := u.RemoteCommand("stop"); got != `exec '/opt/o'\''neil/shikigamid' stop` {
		t.Errorf("unix kustom: %q", got)
	}
	w := Host{Name: "n", Target: "u@h", OS: "windows"}
	if got := w.RemoteCommand("proxy"); got != `cmd /c "cd /d %USERPROFILE%\.shikigami\bin && .\shikigamid.exe proxy"` {
		t.Errorf("windows default: %q", got)
	}
	w.BinPath = `D:\Apps\Shiki gami\shikigamid.exe`
	if got := w.RemoteCommand("version"); got != `cmd /c "cd /d D:\Apps\Shiki gami && .\shikigamid.exe version"` {
		t.Errorf("windows kustom: %q", got)
	}
}

func TestSSHArgs(t *testing.T) {
	t.Setenv(EnvSSHOpts, "")
	a := strings.Join(Host{Name: "n", Target: "u@h", Port: 2200, Identity: "/k/id"}.sshArgs(), " ")
	for _, want := range []string{"BatchMode=yes", "-p 2200", "-i /k/id", "IdentitiesOnly=yes", "StrictHostKeyChecking=accept-new"} {
		if !strings.Contains(a, want) {
			t.Errorf("argumen ssh tanpa %q: %s", want, a)
		}
	}
	if !strings.HasSuffix(a, " u@h") {
		t.Errorf("target harus terakhir: %s", a)
	}
}

func TestParseUname(t *testing.T) {
	cases := []struct {
		in, os, arch string
		ok           bool
	}{
		{"Linux x86_64", "linux", "amd64", true},
		{"Linux aarch64", "linux", "arm64", true},
		{"Darwin arm64", "darwin", "arm64", true},
		{"MINGW64_NT-10.0-26200 x86_64", "windows", "amd64", true},
		{"FreeBSD amd64", "", "", false},
		{"Linux riscv64", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		o, a, ok := parseUname(c.in)
		if o != c.os || a != c.arch || ok != c.ok {
			t.Errorf("parseUname(%q) = %q %q %v", c.in, o, a, ok)
		}
	}
}

func TestMapArchWindowsQuoted(t *testing.T) {
	for in, want := range map[string]string{`AMD64"`: "amd64", `"ARM64"`: "arm64", "AMD64\r\n": "amd64", "x86_64": "amd64"} {
		got, ok := mapArch(in)
		if !ok || got != want {
			t.Errorf("mapArch(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := mapArch(`x86"`); ok {
		t.Error("x86 seharusnya tidak dikenali")
	}
}

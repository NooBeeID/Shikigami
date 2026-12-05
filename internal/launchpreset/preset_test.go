package launchpreset

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  bool
	}{
		{"claude-ac --dangerously-skip-permissions", []string{"claude-ac", "--dangerously-skip-permissions"}, false},
		{`  a   "b c"  'd e' f\ g`, []string{"a", "b c", "d e", `f\`, "g"}, false},
		{`x "a \"q\" b"`, []string{"x", `a "q" b`}, false},
		{`x ""`, []string{"x", ""}, false},
		{"", nil, false},
		{`x "oops`, nil, true},
	}
	for _, c := range cases {
		got, err := SplitCommand(c.in)
		if (err != nil) != c.err {
			t.Fatalf("%q: err=%v", c.in, err)
		}
		if !c.err && !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%q: got %#v want %#v", c.in, got, c.want)
		}
	}
}

func TestNormalizeValidation(t *testing.T) {
	if _, err := Normalize(Preset{Provider: "claude"}); err == nil {
		t.Fatal("nama kosong harus ditolak")
	}
	if _, err := Normalize(Preset{Name: "x", Provider: "gpt"}); err == nil {
		t.Fatal("provider tak dikenal harus ditolak")
	}
	if _, err := Normalize(Preset{Name: "x", Provider: "claude", Env: map[string]string{"A=B": "1"}}); err == nil {
		t.Fatal("nama env dengan '=' harus ditolak")
	}
	p, err := Normalize(Preset{Name: " Kantor ", Provider: "claude", Command: "claude-ac -x", Env: map[string]string{"": "z"}})
	if err != nil || p.ID == "" || p.Name != "Kantor" || p.Env != nil {
		t.Fatalf("p=%+v err=%v", p, err)
	}
}

func TestStoreCRUD(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "presets.json"))
	l, err := s.List()
	if err != nil || len(l) != 0 {
		t.Fatalf("awal: %v %v", l, err)
	}
	a, err := s.Upsert(Preset{Name: "Kantor", Provider: "claude", Command: "claude-ac --dangerously-skip-permissions"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.Upsert(Preset{Name: "Pribadi", Provider: "codex"})
	a.Name = "Kantor 2"
	if _, err := s.Upsert(a); err != nil {
		t.Fatal(err)
	}
	l, _ = s.List()
	if len(l) != 2 || l[0].ID != a.ID || l[0].Name != "Kantor 2" || l[1].ID != b.ID {
		t.Fatalf("urutan/isi salah: %+v", l)
	}
	if _, err := s.Upsert(Preset{ID: "tidakada", Name: "x", Provider: "shell"}); err != ErrNotFound {
		t.Fatalf("upsert id tak dikenal: %v", err)
	}
	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(a.ID); err != ErrNotFound {
		t.Fatalf("hapus ulang: %v", err)
	}
	l, _ = s.List()
	if len(l) != 1 || l[0].ID != b.ID {
		t.Fatalf("sisa: %+v", l)
	}
}

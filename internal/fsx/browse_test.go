package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseListsOnlyDirsSorted(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"beta", "Alpha", ".hidden"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Browse(root, false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range res.Entries {
		names = append(names, e.Name)
	}
	if len(names) != 2 || names[0] != "Alpha" || names[1] != "beta" {
		t.Fatalf("hanya direktori tak tersembunyi, urut tanpa peka huruf: %v", names)
	}
	if res.Parent == "" || res.Home == "" || res.Sep == "" {
		t.Fatalf("metadata kurang: %+v", res)
	}

	res, err = Browse(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("showHidden harus menyertakan .hidden: %+v", res.Entries)
	}
}

func TestBrowseErrors(t *testing.T) {
	root := t.TempDir()
	if _, err := Browse(filepath.Join(root, "tidak-ada"), false); !IsCode(err, ErrNotFound.Code) {
		t.Fatalf("path tak ada harus ErrNotFound: %v", err)
	}
	f := filepath.Join(root, "f.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Browse(f, false); !IsCode(err, ErrInvalid.Code) {
		t.Fatalf("berkas harus ErrInvalid: %v", err)
	}
}

func TestBrowseEmptyPathIsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("tanpa home")
	}
	res, err := Browse("", false)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(res.Path) != filepath.Clean(home) {
		t.Fatalf("path kosong = home: %q vs %q", res.Path, home)
	}
}

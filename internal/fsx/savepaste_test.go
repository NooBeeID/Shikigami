package fsx

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestSavePaste(t *testing.T) {
	p, err := SavePaste(base64.StdEncoding.EncodeToString([]byte("png")), "PNG;../")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(p)
	if !strings.HasSuffix(p, ".bin") {
		t.Fatalf("ext tak valid harus jadi .bin: %s", p)
	}
	if b, _ := os.ReadFile(p); string(b) != "png" {
		t.Fatalf("isi salah: %q", b)
	}
	if _, err := SavePaste("!!!", "png"); err == nil {
		t.Fatal("base64 rusak harus error")
	}
}

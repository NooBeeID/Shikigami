package browserproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// HTML yang disunting tidak boleh di-cache browser: isinya bergantung pada profil emulasi.
func TestEditedHTMLNotCacheable(t *testing.T) {
	be := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("ETag", `"abc"`)
		w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
		w.Header().Set("Cache-Control", "max-age=3600")
		io.WriteString(w, "<!doctype html><html><head></head><body>hi</body></html>")
	}))
	defer be.Close()

	s := NewServer(nil)
	sess, purl, err := s.Open(be.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(sess.ID)

	resp, err := http.Get(purl)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)

	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	for _, k := range []string{"ETag", "Last-Modified", "Expires"} {
		if v := resp.Header.Get(k); v != "" {
			t.Errorf("%s = %q, want kosong", k, v)
		}
	}
	if !strings.Contains(string(b), "__shikigamiEmu") {
		t.Error("helper emulasi tidak tersuntik")
	}
}

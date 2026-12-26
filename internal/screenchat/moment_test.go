package screenchat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

func read(t *testing.T, path ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestMark(t *testing.T) {
	dir := t.TempDir()
	s := NewService(dir, newRecorder().publish, nil) // tanpa AI sama sekali
	id, err := s.Mark(MarkParams{Note: "cek soal cache", Image: b64("slide-a")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Mark(MarkParams{ConversationID: id, Image: b64("slide-a")}); err != nil {
		t.Fatal(err)
	}
	notes := read(t, dir, "screenchat", id, "catatan.md")
	if strings.Count(notes, "Momen ditandai") != 2 || !strings.Contains(notes, "cek soal cache") {
		t.Fatalf("catatan:\n%s", notes)
	}
	// Frame yang sama persis tidak disimpan dua kali.
	if strings.Count(notes, "![](frame-001.jpg)") != 2 {
		t.Fatalf("frame harus dipakai ulang:\n%s", notes)
	}
	if _, err := s.Mark(MarkParams{ConversationID: id}); code(err) != ipc.ErrInvalid {
		t.Fatalf("momen kosong harus ditolak: %v", err)
	}
	if _, err := s.Mark(MarkParams{ConversationID: "../x", Note: "n"}); code(err) != ipc.ErrInvalid {
		t.Fatalf("id buruk harus ditolak: %v", err)
	}
}

func TestSummarize(t *testing.T) {
	dir, r := t.TempDir(), newRecorder()
	var args []string
	var stdin string
	s := NewService(dir, r.publish, func(_ context.Context, _ string, a []string, in []byte, onLine func([]byte)) error {
		args, stdin = a, string(in)
		onLine([]byte(`{"type":"result","subtype":"success","result":"# Ringkasan\n![](frame-001.jpg)","session_id":"sum"}`))
		return nil
	})
	id, err := s.Mark(MarkParams{Note: "soal cache", Image: b64("slide-a")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Summarize("sum1", id); err != nil {
		t.Fatal(err)
	}
	a := r.wait(t)
	if a.Error != "" || !strings.HasPrefix(a.Text, "# Ringkasan") || a.RequestID != "sum1" {
		t.Fatalf("%+v", a)
	}
	var msg struct {
		Message struct {
			Content []struct {
				Type, Text string
				Source     struct{ Data string }
			}
		}
	}
	if err := json.Unmarshal([]byte(stdin), &msg); err != nil {
		t.Fatal(err)
	}
	var texts, images []string
	for _, c := range msg.Message.Content {
		if c.Type == "image" {
			images = append(images, c.Source.Data)
		} else {
			texts = append(texts, c.Text)
		}
	}
	if !slices.Equal(images, []string{b64("slide-a")}) || !strings.Contains(strings.Join(texts, "|"), "soal cache") || !strings.Contains(strings.Join(texts, "|"), "frame-001.jpg") {
		t.Fatalf("isi permintaan: %v %v", texts, images)
	}
	if slices.Contains(args, "--resume") {
		t.Fatal("rangkuman tidak boleh melanjutkan sesi chat")
	}
	folder := filepath.Join(dir, "screenchat", id)
	files, _ := filepath.Glob(filepath.Join(folder, "rangkuman-*.md"))
	if len(files) != 1 || !strings.Contains(read(t, files[0]), "# Ringkasan") {
		t.Fatalf("berkas rangkuman: %v", files)
	}
	if _, err := os.Stat(filepath.Join(folder, sessionFile)); err == nil {
		t.Fatal("sesi rangkuman tidak boleh menjadi sesi chat")
	}
}

func TestSummarizeRejects(t *testing.T) {
	r := newRecorder()
	started := make(chan struct{}, 1)
	s := NewService(t.TempDir(), r.publish, blocking(started))
	if err := s.Summarize("x", "tidak-ada"); code(err) != ipc.ErrNotFound {
		t.Fatalf("%v", err)
	}
	id := send(t, s, "r1", "", "q", "")
	<-started
	if err := s.Summarize("x", id); code(err) != ipc.ErrConflict {
		t.Fatalf("harus ErrConflict: %v", err)
	}
	s.Cancel("r1")
	r.wait(t)
}

func TestSummaryLimitsImages(t *testing.T) {
	dir := t.TempDir()
	for i := range maxSummaryFrames + 5 {
		if _, err := saveFrame(dir, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	line, err := summaryLine(dir, "catatan")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(line), `"type":"image"`); n != maxSummaryFrames {
		t.Fatalf("jumlah gambar %d", n)
	}
	if strings.Contains(string(line), "frame-001.jpg") || !strings.Contains(string(line), "frame-045.jpg") {
		t.Fatal("yang dipakai harus frame terbaru")
	}
}

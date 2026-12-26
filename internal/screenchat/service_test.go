package screenchat

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

type recorder struct {
	mu   sync.Mutex
	all  []Answer
	done chan Answer
}

func newRecorder() *recorder { return &recorder{done: make(chan Answer, 8)} }

func (r *recorder) publish(a Answer) {
	r.mu.Lock()
	r.all = append(r.all, a)
	r.mu.Unlock()
	if a.Done {
		r.done <- a
	}
}

func (r *recorder) wait(t *testing.T) Answer {
	t.Helper()
	select {
	case a := <-r.done:
		return a
	case <-time.After(3 * time.Second):
		t.Fatal("tidak ada event done")
		return Answer{}
	}
}

// answering membalas dengan sejumlah delta lalu result sukses.
func answering(sessionID string, deltas int, gotArgs *[][]string) RunFunc {
	return func(_ context.Context, _ string, args []string, _ []byte, onLine func([]byte)) error {
		if gotArgs != nil {
			*gotArgs = append(*gotArgs, args)
		}
		for range deltas {
			onLine([]byte(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"a"}}}`))
		}
		onLine([]byte(fmt.Sprintf(`{"type":"result","subtype":"success","result":%q,"session_id":%q}`, strings.Repeat("a", deltas), sessionID)))
		return nil
	}
}

var jpegB64 = base64.StdEncoding.EncodeToString([]byte("jpegpalsu"))

func send(t *testing.T, s *Service, req, conv, question, image string) string {
	t.Helper()
	id, err := s.Send(SendParams{RequestID: req, ConversationID: conv, Question: question, Image: image})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSendCreatesNotes(t *testing.T) {
	dir, r := t.TempDir(), newRecorder()
	s := NewService(dir, r.publish, answering("sess1", 3, nil))
	id := send(t, s, "r1", "", "apa itu idempotency?", jpegB64)
	r.wait(t)
	if !regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?$`).MatchString(id) {
		t.Fatalf("nama percakapan: %q", id)
	}
	folder := filepath.Join(dir, "screenchat", id)
	notes, err := os.ReadFile(filepath.Join(folder, "catatan.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"apa itu idempotency?", "aaa", "frame-001.jpg"} {
		if !strings.Contains(string(notes), want) {
			t.Errorf("catatan tidak memuat %q:\n%s", want, notes)
		}
	}
	img, err := os.ReadFile(filepath.Join(folder, "frame-001.jpg"))
	if err != nil || string(img) != "jpegpalsu" {
		t.Fatalf("frame: %q %v", img, err)
	}
	if id2 := send(t, s, "r2", "", "lagi", ""); id2 == id {
		t.Fatal("percakapan baru harus folder baru")
	}
	r.wait(t)
}

func TestSendResumes(t *testing.T) {
	r := newRecorder()
	var args [][]string
	dir := t.TempDir()
	s := NewService(dir, r.publish, answering("sess1", 1, &args))
	id := send(t, s, "r1", "", "satu", "")
	r.wait(t)
	send(t, s, "r2", id, "dua", "")
	r.wait(t)
	// Daemon dijalankan ulang: ID sesi dibaca lagi dari folder percakapan.
	s2 := NewService(dir, r.publish, answering("sess2", 1, &args))
	send(t, s2, "r3", id, "tiga", "")
	r.wait(t)
	if slices.Contains(args[0], "--resume") {
		t.Fatal("pertanyaan pertama tidak boleh resume")
	}
	for _, a := range args[1:] {
		i := slices.Index(a, "--resume")
		if i < 0 || a[i+1] != "sess1" {
			t.Fatalf("harus --resume sess1: %q", a)
		}
	}
}

func TestDeltaBatched(t *testing.T) {
	r := newRecorder()
	s := NewService(t.TempDir(), r.publish, answering("s", 1000, nil))
	send(t, s, "r1", "", "panjang", "")
	last := r.wait(t)
	if len(r.all) > 3 {
		t.Fatalf("terlalu banyak event: %d", len(r.all))
	}
	if last.Text != strings.Repeat("a", 1000) || last.RequestID != "r1" || last.Error != "" {
		t.Fatalf("event akhir: %+v", last)
	}
}

// blocking menunggu sampai dibatalkan.
func blocking(started chan<- struct{}) RunFunc {
	return func(ctx context.Context, _ string, _ []string, _ []byte, onLine func([]byte)) error {
		onLine([]byte(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"sebagian"}}}`))
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
}

func code(err error) int {
	var e *ipc.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func TestCancelAndBusy(t *testing.T) {
	r := newRecorder()
	started := make(chan struct{}, 2)
	s := NewService(t.TempDir(), r.publish, blocking(started))
	id := send(t, s, "r1", "", "satu", "")
	<-started
	if _, err := s.Send(SendParams{RequestID: "r2", ConversationID: id, Question: "dua"}); code(err) != ipc.ErrConflict {
		t.Fatalf("harus ErrConflict: %v", err)
	}
	s.Cancel("lain") // requestId lain tidak membatalkan apa pun
	s.Cancel("r1")
	a := r.wait(t)
	if a.Error != "dibatalkan" || a.Text != "sebagian" {
		t.Fatalf("%+v", a)
	}
	send(t, s, "r3", id, "tiga", "")
	<-started
	s.Cancel("r3")
	r.wait(t)
}

func TestBadInput(t *testing.T) {
	s := NewService(t.TempDir(), newRecorder().publish, answering("s", 1, nil))
	for _, p := range []SendParams{
		{RequestID: "r", ConversationID: `..\x`, Question: "q"},
		{RequestID: "r", ConversationID: "a/b", Question: "q"},
		{RequestID: "r", Question: "  "},
		{RequestID: "", Question: "q"},
		{RequestID: "r", Question: "q", Image: "%%%"},
	} {
		if _, err := s.Send(p); code(err) != ipc.ErrInvalid {
			t.Errorf("%+v: harus ErrInvalid, dapat %v", p, err)
		}
	}
}

func TestRunError(t *testing.T) {
	r := newRecorder()
	s := NewService(t.TempDir(), r.publish, func(context.Context, string, []string, []byte, func([]byte)) error {
		return errors.New("claude tidak ditemukan di PATH")
	})
	send(t, s, "r1", "", "q", "")
	a := r.wait(t)
	if !a.Done || !strings.Contains(a.Error, "claude tidak ditemukan") {
		t.Fatalf("%+v", a)
	}
}

func TestForgetsMissingSession(t *testing.T) {
	r := newRecorder()
	var args [][]string
	calls := 0
	s := NewService(t.TempDir(), r.publish, func(_ context.Context, _ string, a []string, _ []byte, onLine func([]byte)) error {
		args = append(args, a)
		calls++
		if calls == 2 {
			onLine([]byte(`{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["No conversation found with session ID: s1"]}`))
			return errors.New("exit status 1")
		}
		onLine([]byte(`{"type":"result","subtype":"success","result":"ok","session_id":"s1"}`))
		return nil
	})
	id := send(t, s, "r1", "", "satu", "")
	r.wait(t)
	for _, req := range []string{"r2", "r3"} {
		send(t, s, req, id, req, "")
		r.wait(t)
	}
	if slices.Contains(args[2], "--resume") {
		t.Fatalf("sesi hilang harus dilupakan: %q", args[2])
	}
}

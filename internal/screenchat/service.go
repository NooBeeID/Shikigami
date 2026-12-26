package screenchat

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

const (
	model           = "sonnet"
	answerTimeout   = 5 * time.Minute
	publishInterval = 100 * time.Millisecond
	sessionFile     = "session-id"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Answer adalah isi event screenchat.answer. Text selalu jawaban kumulatif.
type Answer struct {
	RequestID string `json:"requestId"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	Error     string `json:"error"`
}

// SendParams adalah satu pertanyaan.
type SendParams struct {
	RequestID      string `json:"requestId"`
	ConversationID string `json:"conversationId"`
	Question       string `json:"question"`
	Image          string `json:"image"`
}

// RunFunc menjalankan claude dan memanggil onLine untuk tiap baris stdout.
type RunFunc func(ctx context.Context, dir string, args []string, stdin []byte, onLine func([]byte)) error

// Service menjalankan satu pertanyaan pada satu waktu.
type Service struct {
	root    string
	publish func(Answer)
	run     RunFunc

	mu        sync.Mutex
	requestID string // "" bila tidak ada yang berjalan
	cancel    context.CancelFunc
}

// NewService menyimpan percakapan di <dataDir>/screenchat.
func NewService(dataDir string, publish func(Answer), run RunFunc) *Service {
	return &Service{root: filepath.Join(dataDir, "screenchat"), publish: publish, run: run}
}

func invalid(msg string) error { return ipc.NewError(ipc.ErrInvalid, msg) }

func (s *Service) dir(conversationID string) (string, error) {
	if !idPattern.MatchString(conversationID) {
		return "", invalid("conversationId tidak valid")
	}
	d := filepath.Join(s.root, conversationID)
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		return "", ipc.NewError(ipc.ErrNotFound, "percakapan tidak ditemukan")
	}
	return d, nil
}

// Send menyimpan frame lalu menjawab di latar; hasilnya lewat publish.
func (s *Service) Send(p SendParams) (string, error) {
	if !idPattern.MatchString(p.RequestID) {
		return "", invalid("requestId tidak valid")
	}
	if strings.TrimSpace(p.Question) == "" {
		return "", invalid("pertanyaan kosong")
	}
	var img []byte
	if p.Image != "" {
		var err error
		if img, err = base64.StdEncoding.DecodeString(p.Image); err != nil {
			return "", invalid("gambar bukan base64")
		}
	}
	line, err := userLine(p.Question, p.Image)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.requestID != "" {
		return "", ipc.NewError(ipc.ErrConflict, "masih ada pertanyaan yang berjalan")
	}
	id := p.ConversationID
	if id == "" {
		if id, err = newConversationDir(s.root, time.Now()); err != nil {
			return "", err
		}
	}
	dir, err := s.dir(id)
	if err != nil {
		return "", err
	}
	frame := ""
	if img != nil {
		if frame, err = saveFrame(dir, img); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), answerTimeout)
	s.requestID, s.cancel = p.RequestID, cancel
	go s.answer(ctx, p, dir, frame, line)
	return id, nil
}

// Cancel menghentikan pertanyaan yang sedang berjalan bila requestId cocok.
func (s *Service) Cancel(requestID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.requestID == requestID && s.cancel != nil {
		s.cancel()
	}
}

// stream menjalankan claude sambil menerbitkan jawaban bertahap, lalu mengembalikan
// jawaban akhir (belum diterbitkan) dan ID sesi claude bila berhasil.
func (s *Service) stream(ctx context.Context, requestID, dir string, args []string, line []byte) (Answer, string) {
	var mu sync.Mutex
	var text strings.Builder
	var result streamEvent
	dirty := false

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		t := time.NewTicker(publishInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				mu.Lock()
				send, cur := dirty, text.String()
				dirty = false
				mu.Unlock()
				if send {
					s.publish(Answer{RequestID: requestID, Text: cur})
				}
			}
		}
	}()

	runErr := s.run(ctx, dir, args, line, func(b []byte) {
		ev, ok := parseLine(b)
		if !ok {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if ev.Delta != "" {
			text.WriteString(ev.Delta)
			dirty = true
		}
		if ev.Done {
			result = ev
		}
	})
	close(stop)
	<-stopped

	final := Answer{RequestID: requestID, Text: text.String(), Done: true}
	sessionID := ""
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		final.Error = "dibatalkan"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		final.Error = "waktu habis"
	case result.Err != "":
		final.Error = result.Err
	case result.Done:
		final.Text, sessionID = result.Final, result.SessionID
	case runErr != nil:
		final.Error = runErr.Error()
	default:
		final.Error = "claude berhenti tanpa jawaban"
	}
	return final, sessionID
}

// finish membuka kunci lalu menerbitkan jawaban akhir.
func (s *Service) finish(final Answer) {
	s.mu.Lock()
	s.cancel()
	s.requestID, s.cancel = "", nil
	s.mu.Unlock()
	s.publish(final)
}

func (s *Service) answer(ctx context.Context, p SendParams, dir, frame string, line []byte) {
	sessionPath := filepath.Join(dir, sessionFile)
	resume := ""
	if b, err := os.ReadFile(sessionPath); err == nil {
		resume = strings.TrimSpace(string(b))
	}
	final, sessionID := s.stream(ctx, p.RequestID, dir, claudeArgs(model, resume), line)
	if sessionID != "" {
		if err := os.WriteFile(sessionPath, []byte(sessionID), 0o600); err != nil {
			slog.Warn("screenchat: gagal menyimpan id sesi", "err", err)
		}
	}
	// Sesi yang sudah dihapus claude tidak boleh membuat percakapan macet selamanya.
	if resume != "" && strings.Contains(final.Error, "No conversation found") {
		_ = os.Remove(sessionPath)
	}
	if err := appendNote(dir, p.Question, frame, final.Text, final.Error); err != nil {
		slog.Warn("screenchat: gagal menulis catatan", "err", err)
	}
	s.finish(final)
}

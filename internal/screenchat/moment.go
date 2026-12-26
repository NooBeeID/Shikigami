package screenchat

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

// maxSummaryFrames membatasi gambar per permintaan rangkuman.
const maxSummaryFrames = 40

const summaryPrompt = "Susun rangkuman belajar dari catatan training berikut, dalam bahasa catatan. Isi: topik utama, penjelasan tiap momen yang ditandai, tanya jawab penting, dan hal yang perlu dipelajari lagi. Sisipkan slide terkait dengan sintaks ![](nama-berkas) memakai nama berkas yang diberikan. Balas hanya rangkumannya dalam markdown."

// MarkParams menandai momen tanpa bertanya.
type MarkParams struct {
	ConversationID string `json:"conversationId"`
	Note           string `json:"note"`
	Image          string `json:"image"`
}

// Mark menyimpan frame dan catatan singkat; tidak memanggil AI.
func (s *Service) Mark(p MarkParams) (string, error) {
	note := strings.TrimSpace(p.Note)
	if note == "" && p.Image == "" {
		return "", invalid("tidak ada yang bisa ditandai")
	}
	img, err := base64.StdEncoding.DecodeString(p.Image)
	if err != nil {
		return "", invalid("gambar bukan base64")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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
	if len(img) > 0 {
		if frame, err = saveFrame(dir, img); err != nil {
			return "", err
		}
	}
	return id, appendMoment(dir, note, frame)
}

// summaryLine menyusun permintaan rangkuman: catatan dan frame terbaru.
func summaryLine(dir, notes string) ([]byte, error) {
	frames, err := filepath.Glob(filepath.Join(dir, "frame-*.jpg"))
	if err != nil {
		return nil, err
	}
	// Urut nomor, bukan abjad: frame-1000 datang setelah frame-999.
	sort.Slice(frames, func(i, j int) bool {
		if len(frames[i]) != len(frames[j]) {
			return len(frames[i]) < len(frames[j])
		}
		return frames[i] < frames[j]
	})
	intro := summaryPrompt
	if skipped := len(frames) - maxSummaryFrames; skipped > 0 {
		frames = frames[skipped:]
		intro += fmt.Sprintf(" Sebutkan di akhir bahwa %d slide terlama tidak ikut dilihat.", skipped)
	}
	content := []any{map[string]string{"type": "text", "text": intro + "\n\n<catatan>\n" + notes + "\n</catatan>"}}
	for _, f := range frames {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		content = append(content,
			map[string]string{"type": "text", "text": filepath.Base(f) + ":"},
			map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": "image/jpeg", "data": base64.StdEncoding.EncodeToString(data)}},
		)
	}
	return contentLine(content)
}

// Summarize merangkum satu percakapan di latar, di sesi claude tersendiri.
func (s *Service) Summarize(requestID, conversationID string) error {
	if !idPattern.MatchString(requestID) {
		return invalid("requestId tidak valid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.dir(conversationID)
	if err != nil {
		return err
	}
	if s.requestID != "" {
		return ipc.NewError(ipc.ErrConflict, "masih ada pertanyaan yang berjalan")
	}
	notes, err := os.ReadFile(filepath.Join(dir, "catatan.md"))
	if err != nil {
		return ipc.NewError(ipc.ErrNotFound, "belum ada catatan untuk dirangkum")
	}
	line, err := summaryLine(dir, string(notes))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), answerTimeout)
	s.requestID, s.cancel = requestID, cancel
	go func() {
		final, _ := s.stream(ctx, requestID, dir, claudeArgs(model, ""), line)
		if final.Error == "" {
			name := "rangkuman-" + time.Now().Format("150405") + ".md"
			if err := os.WriteFile(filepath.Join(dir, name), []byte(final.Text+"\n"), 0o600); err != nil {
				slog.Warn("screenchat: gagal menyimpan rangkuman", "err", err)
				final.Error = "rangkuman jadi tetapi gagal disimpan: " + err.Error()
			}
		}
		s.finish(final)
	}()
	return nil
}

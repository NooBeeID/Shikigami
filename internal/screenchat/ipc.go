package screenchat

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

func decode(params json.RawMessage, v any) error {
	if err := json.Unmarshal(params, v); err != nil {
		return ipc.NewError(ipc.ErrInvalidParams, "parameter tidak valid: "+err.Error())
	}
	return nil
}

// openFolder membuka folder di Explorer. explorer.exe memberi exit code 1
// walau berhasil, jadi hanya Start yang diperiksa.
func openFolder(dir string) error {
	if runtime.GOOS != "windows" {
		return errors.New("buka folder hanya didukung di Windows")
	}
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// RegisterIPC mendaftarkan method screenchat.*.
func RegisterIPC(srv *ipc.Server, s *Service) {
	srv.Register("screenchat.send", func(_ context.Context, params json.RawMessage) (any, error) {
		var p SendParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		id, err := s.Send(p)
		if err != nil {
			return nil, err
		}
		return map[string]string{"conversationId": id}, nil
	})
	srv.Register("screenchat.mark", func(_ context.Context, params json.RawMessage) (any, error) {
		var p MarkParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		id, err := s.Mark(p)
		if err != nil {
			return nil, err
		}
		return map[string]string{"conversationId": id}, nil
	})
	srv.Register("screenchat.summarize", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			RequestID      string `json:"requestId"`
			ConversationID string `json:"conversationId"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if err := s.Summarize(p.RequestID, p.ConversationID); err != nil {
			return nil, err
		}
		return struct{}{}, nil
	})
	srv.Register("screenchat.cancel", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			RequestID string `json:"requestId"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		s.Cancel(p.RequestID)
		return struct{}{}, nil
	})
	srv.Register("screenchat.openFolder", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			ConversationID string `json:"conversationId"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		dir, err := s.dir(p.ConversationID)
		if err != nil {
			return nil, err
		}
		if err := openFolder(dir); err != nil {
			return nil, err
		}
		return struct{}{}, nil
	})
}

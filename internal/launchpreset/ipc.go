package launchpreset

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

func toIPCError(err error) error {
	var ie *ipc.Error
	switch {
	case errors.As(err, &ie):
		return err
	case errors.Is(err, ErrNotFound):
		return ipc.NewError(ipc.ErrNotFound, err.Error())
	default:
		return ipc.NewError(ipc.ErrInvalid, err.Error())
	}
}

func decode(params json.RawMessage, v any) error {
	if len(strings.TrimSpace(string(params))) == 0 || string(params) == "null" {
		return nil
	}
	if err := json.Unmarshal(params, v); err != nil {
		return ipc.Errorf(ipc.ErrInvalidParams, "parameter tidak valid: %v", err)
	}
	return nil
}

// RegisterIPC mendaftarkan presets.list/upsert/delete dan menerbitkan
// presets.changed setelah tiap mutasi sukses.
func RegisterIPC(srv *ipc.Server, s *Store) {
	changed := func() { srv.Publish("presets.changed", map[string]any{}) }

	srv.Register("presets.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		l, err := s.List()
		if err != nil {
			return nil, toIPCError(err)
		}
		return map[string]any{"presets": l}, nil
	})

	srv.Register("presets.upsert", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in Preset
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		out, err := s.Upsert(in)
		if err != nil {
			return nil, toIPCError(err)
		}
		changed()
		return out, nil
	})

	srv.Register("presets.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if in.ID == "" {
			return nil, ipc.NewError(ipc.ErrInvalidParams, "id wajib diisi")
		}
		if err := s.Delete(in.ID); err != nil {
			return nil, toIPCError(err)
		}
		changed()
		return map[string]any{"ok": true}, nil
	})
}

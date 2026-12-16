package vault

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
		return ipc.Errorf(ipc.ErrInvalidParams, "parameter tidak valid")
	}
	return nil
}

// RegisterIPC mendaftarkan method vault.*. Tidak ada method yang mengembalikan
// nilai secret (tidak ada reveal di v1).
func RegisterIPC(srv *ipc.Server, m *Manager) {
	changed := func(ws string) { srv.Publish("vault.changed", map[string]any{"workspaceId": ws}) }

	srv.Register("vault.status", func(ctx context.Context, p json.RawMessage) (any, error) {
		return m.Status(), nil
	})
	srv.Register("vault.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			WorkspaceID string `json:"workspaceId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		l, err := m.List(in.WorkspaceID)
		if err != nil {
			return nil, toIPCError(err)
		}
		return map[string]any{"entries": l}, nil
	})
	srv.Register("vault.upsert", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			WorkspaceID string `json:"workspaceId"`
			Input
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		v, err := m.Upsert(in.WorkspaceID, in.Input)
		if err != nil {
			return nil, toIPCError(err)
		}
		changed(in.WorkspaceID)
		return v, nil
	})
	srv.Register("vault.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			WorkspaceID string `json:"workspaceId"`
			ID          string `json:"id"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if err := m.Delete(in.WorkspaceID, in.ID); err != nil {
			return nil, toIPCError(err)
		}
		changed(in.WorkspaceID)
		return map[string]any{"ok": true}, nil
	})
	srv.Register("vault.audit", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			WorkspaceID string `json:"workspaceId"`
			Limit       int    `json:"limit"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		return map[string]any{"events": m.Audit(in.WorkspaceID, in.Limit)}, nil
	})
	srv.Register("vault.approvals.pending", func(ctx context.Context, p json.RawMessage) (any, error) {
		return map[string]any{"requests": m.Approver.Pending()}, nil
	})
	srv.Register("vault.approvals.respond", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ID    string `json:"id"`
			Allow bool   `json:"allow"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if err := m.Approver.Respond(in.ID, in.Allow); err != nil {
			return nil, toIPCError(err)
		}
		return map[string]any{"ok": true}, nil
	})
}

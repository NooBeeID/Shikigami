package dbclient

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

// RegisterIPC mendaftarkan method db.*. Event db.connections.changed terbit setelah
// mutasi koneksi sukses.
func RegisterIPC(srv *ipc.Server, m *Manager) {
	changed := func() { srv.Publish("db.connections.changed", map[string]any{}) }

	srv.Register("db.connections.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		l, err := m.store.List()
		if err != nil {
			return nil, toIPCError(err)
		}
		views := make([]View, 0, len(l))
		for _, c := range l {
			views = append(views, c.ToView())
		}
		return map[string]any{"connections": views}, nil
	})

	srv.Register("db.connections.upsert", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in Input
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		c, err := m.store.Upsert(in)
		if err != nil {
			return nil, toIPCError(errors.New(Scrub(err.Error(), in.Connection)))
		}
		changed()
		return c.ToView(), nil
	})

	srv.Register("db.connections.delete", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if in.ID == "" {
			return nil, ipc.NewError(ipc.ErrInvalidParams, "id wajib diisi")
		}
		if err := m.store.Delete(in.ID); err != nil {
			return nil, toIPCError(err)
		}
		m.Forget(in.ID)
		changed()
		return map[string]any{"ok": true}, nil
	})

	srv.Register("db.connections.test", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in Input
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		return m.Test(ctx, in), nil
	})

	srv.Register("db.browse", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ConnectionID string `json:"connectionId"`
			BrowseReq
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if in.ConnectionID == "" {
			return nil, ipc.NewError(ipc.ErrInvalidParams, "connectionId wajib diisi")
		}
		res, err := m.Browse(ctx, in.ConnectionID, in.BrowseReq)
		if err != nil {
			return nil, toIPCError(err)
		}
		return res, nil
	})

	// Pemecah skrip memakai aturan guard yang sama dengan eksekusi (satu sumber kebenaran).
	srv.Register("db.split", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ConnectionID string `json:"connectionId"`
			Text         string `json:"text"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		c, err := m.store.Get(in.ConnectionID)
		if err != nil {
			return nil, toIPCError(err)
		}
		if !isSQLKind(c.Kind) {
			return nil, ipc.NewError(ipc.ErrInvalid, "jenis koneksi ini tidak memakai SQL")
		}
		st := SplitStatements(c.Kind, in.Text)
		if st == nil {
			st = []string{}
		}
		return map[string]any{"statements": st}, nil
	})

	srv.Register("db.query", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in QueryReq
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if in.ConnectionID == "" {
			return nil, ipc.NewError(ipc.ErrInvalidParams, "connectionId wajib diisi")
		}
		res, err := m.Query(ctx, in)
		if err != nil {
			return nil, toIPCError(err)
		}
		return res, nil
	})

	srv.Register("db.query.cancel", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			QueryID string `json:"queryId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		return map[string]any{"cancelled": m.Cancel(in.QueryID)}, nil
	})

	srv.Register("db.history.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ConnectionID string `json:"connectionId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		return map[string]any{"entries": m.hist.List(in.ConnectionID)}, nil
	})

	srv.Register("db.history.clear", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ConnectionID string `json:"connectionId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if err := m.hist.Clear(in.ConnectionID); err != nil {
			return nil, toIPCError(err)
		}
		return map[string]any{"ok": true}, nil
	})
}

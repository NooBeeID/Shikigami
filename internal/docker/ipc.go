package docker

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

// toIPC mengubah galat menjadi galat IPC berformat "[kode] pesan" (sama dengan modul git).
func toIPC(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*ipc.Error); ok {
		return err
	}
	e, ok := AsError(classify(err))
	if !ok {
		return ipc.NewError(ipc.ErrInternal, err.Error())
	}
	code := ipc.ErrInternal
	switch e.Code {
	case CodeNotFound:
		code = ipc.ErrNotFound
	case CodeInvalid:
		code = ipc.ErrInvalid
	}
	return ipc.NewError(code, "["+string(e.Code)+"] "+e.Message)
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

type refParams struct {
	ID string `json:"id"`
}

// RegisterIPC mendaftarkan method docker.*:
//
//	docker.list                       -> {containers: [...]}
//	docker.inspect {id}               -> Detail
//	docker.stats {id}                 -> Stats
//	docker.logs {id, tail}            -> {lines: [...]}
//	docker.logs.follow {streamId,id,tail} -> {} lalu event docker.log.<streamId>
//	docker.logs.keepalive {streamId}  -> {alive}
//	docker.logs.stop {streamId}       -> {}
//	docker.start|stop|restart {id}    -> {}
func RegisterIPC(srv *ipc.Server, svc *Service) *Streams {
	streams := NewStreams(svc, srv)

	srv.Register("docker.list", func(ctx context.Context, p json.RawMessage) (any, error) {
		l, err := svc.List(ctx)
		if err != nil {
			return nil, toIPC(err)
		}
		return map[string]any{"containers": l}, nil
	})
	srv.Register("docker.inspect", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in refParams
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		d, err := svc.Inspect(ctx, in.ID)
		return d, toIPC(err)
	})
	srv.Register("docker.stats", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in refParams
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		s, err := svc.Stats(ctx, in.ID)
		return s, toIPC(err)
	})
	srv.Register("docker.logs", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			ID   string `json:"id"`
			Tail int    `json:"tail"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		l, err := svc.Logs(ctx, in.ID, in.Tail)
		if err != nil {
			return nil, toIPC(err)
		}
		return map[string]any{"lines": l}, nil
	})
	srv.Register("docker.logs.follow", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			StreamID string `json:"streamId"`
			ID       string `json:"id"`
			Tail     int    `json:"tail"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		if err := streams.Start(ctx, in.StreamID, in.ID, in.Tail); err != nil {
			return nil, toIPC(err)
		}
		return map[string]any{}, nil
	})
	srv.Register("docker.logs.keepalive", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			StreamID string `json:"streamId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		return map[string]any{"alive": streams.Touch(in.StreamID)}, nil
	})
	srv.Register("docker.logs.stop", func(ctx context.Context, p json.RawMessage) (any, error) {
		var in struct {
			StreamID string `json:"streamId"`
		}
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		streams.Stop(in.StreamID)
		return map[string]any{}, nil
	})
	for _, action := range []string{"start", "stop", "restart"} {
		action := action
		srv.Register("docker."+action, func(ctx context.Context, p json.RawMessage) (any, error) {
			var in refParams
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			if err := svc.Action(ctx, action, in.ID); err != nil {
				return nil, toIPC(err)
			}
			return map[string]any{}, nil
		})
	}
	return streams
}

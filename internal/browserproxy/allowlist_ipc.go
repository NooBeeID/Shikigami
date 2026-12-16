package browserproxy

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

type allowlistGetResult struct {
	Hosts []string `json:"hosts"`
}

type allowlistSetParams struct {
	Hosts *[]string `json:"hosts"`
}

// RegisterAllowlistIPC mendaftarkan browser.allowlist.get dan browser.allowlist.set.
func RegisterAllowlistIPC(srv *ipc.Server, store *AllowlistStore) {
	srv.Register("browser.allowlist.get", func(ctx context.Context, params json.RawMessage) (any, error) {
		return allowlistGetResult{Hosts: store.Hosts()}, nil
	})

	srv.Register("browser.allowlist.set", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p allowlistSetParams
		if len(params) == 0 || json.Unmarshal(params, &p) != nil || p.Hosts == nil {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"hosts\": string[]}")
		}
		if err := store.SetUserHosts(*p.Hosts); err != nil {
			var ih *invalidHostError
			if errors.As(err, &ih) {
				return nil, ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())
			}
			return nil, ipc.Errorf(ipc.ErrInternal, "%s", err.Error())
		}
		return struct{}{}, nil
	})
}

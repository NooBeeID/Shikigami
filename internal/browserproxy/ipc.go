package browserproxy

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

type openParams struct {
	URL string `json:"url"`
}

type openResult struct {
	SessionID string `json:"sessionId"`
	ProxyURL  string `json:"proxyUrl"`
}

type closeParams struct {
	SessionID string `json:"sessionId"`
}

// RegisterIPC mendaftarkan method RPC browser.open dan browser.close
// di atas Server proxy. Galat validasi dipetakan ke ipc.ErrInvalidParams.
func RegisterIPC(srv *ipc.Server, s *Server) {
	srv.Register("browser.open", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p openParams
		if len(params) == 0 || json.Unmarshal(params, &p) != nil {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"url\": string}")
		}
		if strings.TrimSpace(p.URL) == "" {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "url wajib diisi")
		}
		sess, proxyURL, err := s.Open(p.URL)
		if err != nil {
			if errors.Is(err, ErrInvalidURL) {
				return nil, ipc.Errorf(ipc.ErrInvalidParams, "%s", err.Error())
			}
			return nil, ipc.Errorf(ipc.ErrInternal, "gagal membuka sesi browser: %v", err)
		}
		return openResult{SessionID: sess.ID, ProxyURL: proxyURL}, nil
	})

	srv.Register("browser.close", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p closeParams
		if len(params) == 0 || json.Unmarshal(params, &p) != nil {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "params tidak valid: butuh {\"sessionId\": string}")
		}
		if p.SessionID == "" {
			return nil, ipc.Errorf(ipc.ErrInvalidParams, "sessionId wajib diisi")
		}
		s.Close(p.SessionID)
		return struct{}{}, nil
	})
}

package main

import (
	"github.com/NooBeeID/shikigami/internal/browserproxy"
	"github.com/NooBeeID/shikigami/internal/ipc"
)

func init() {
	RegisterModule("browser", func(srv *ipc.Server, d *Deps) {
		browserproxy.RegisterIPC(srv, browserproxy.NewServer(browserproxy.DefaultAllowlist{}))
	})
}

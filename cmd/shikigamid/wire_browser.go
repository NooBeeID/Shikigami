package main

import (
	"github.com/NooBeeID/shikigami/internal/browserproxy"
	"github.com/NooBeeID/shikigami/internal/ipc"
)

func init() {
	RegisterModule("browser", func(srv *ipc.Server, d *Deps) {
		server := browserproxy.NewServer(browserproxy.DefaultAllowlist{})
		d.Provide("browser.server", server)
		browserproxy.RegisterIPC(srv, server)
		browserproxy.RegisterEmulationIPC(srv, server)
	})
}

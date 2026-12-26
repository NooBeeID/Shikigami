package main

import (
	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/paths"
	"github.com/NooBeeID/shikigami/internal/screenchat"
)

func init() {
	RegisterModule("screenchat", func(srv *ipc.Server, d *Deps) {
		dataDir := d.DataDir
		if dataDir == "" {
			dd, err := paths.DataDir()
			if err != nil {
				if d.Logger != nil {
					d.Logger.Warn("modul screenchat dilewati", "err", err)
				}
				return
			}
			dataDir = dd
		}
		publish := func(a screenchat.Answer) { srv.Publish("screenchat.answer", a) }
		screenchat.RegisterIPC(srv, screenchat.NewService(dataDir, publish, screenchat.RunClaude))
	})
}

package main

import (
	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/vault"
)

func init() {
	RegisterModule("vault", func(srv *ipc.Server, d *Deps) {
		sealer, err := vault.NewPlatformSealer(d.DataDir)
		if err != nil {
			d.Logger.Error("vault: enkripsi tidak tersedia, modul dinonaktifkan", "err", err)
			return
		}
		m := vault.NewManager(d.DataDir, sealer, srv.Publish)
		d.Provide("vault.manager", m)
		vault.RegisterIPC(srv, m)
		d.Logger.Info("vault aktif", "encryption", sealer.Name(), "strong", sealer.Strong())
	})
}

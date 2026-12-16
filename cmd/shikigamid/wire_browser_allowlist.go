package main

import (
	"github.com/NooBeeID/shikigami/internal/browserproxy"
	"github.com/NooBeeID/shikigami/internal/ipc"
)

func init() {
	RegisterModule("browser-allowlist", func(srv *ipc.Server, d *Deps) {
		store, err := browserproxy.OpenAllowlistStore(browserproxy.AllowlistPath(d.DataDir))
		if err != nil && d.Logger != nil {
			d.Logger.Warn("browser-allowlist: gagal membuka allowlist, memakai daftar kosong", "err", err)
		}
		browserproxy.RegisterAllowlistIPC(srv, store)
		d.Provide("browser.allowlist", store)
		d.OnReady(func() {
			v, ok := d.Lookup("browser.server")
			server, ok2 := v.(*browserproxy.Server)
			if !ok || !ok2 {
				if d.Logger != nil {
					d.Logger.Warn("browser-allowlist: browser.server tidak tersedia; allowlist tidak terpasang ke proxy")
				}
				return
			}
			server.SetAllowlist(store)
		})
	})
}

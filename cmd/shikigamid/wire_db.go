package main

import (
	"github.com/NooBeeID/shikigami/internal/dbclient"
	"github.com/NooBeeID/shikigami/internal/ipc"
)

func init() {
	RegisterModule("db", func(srv *ipc.Server, d *Deps) {
		store := dbclient.Open(dbclient.DefaultPath(d.DataDir))
		hist := dbclient.OpenHistory(dbclient.HistoryPath(d.DataDir))
		m := dbclient.NewManager(store, hist)
		d.Provide("db.manager", m)
		dbclient.RegisterIPC(srv, m)
	})
}

package main

import (
	"github.com/NooBeeID/shikigami/internal/docker"
	"github.com/NooBeeID/shikigami/internal/ipc"
)

func init() {
	RegisterModule("docker", func(srv *ipc.Server, d *Deps) {
		docker.RegisterIPC(srv, docker.NewService(nil))
	})
}

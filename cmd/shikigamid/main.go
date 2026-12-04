package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/paths"
	"github.com/NooBeeID/shikigami/internal/webui"
)

// version di-override lewat -ldflags "-X main.version=<v>".
var version = "dev"

func main() {
	if code, ok := runSubcommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	fl := flag.NewFlagSet("shikigamid", flag.ContinueOnError)
	webAddr := fl.String("web", os.Getenv("SHIKIGAMI_WEB"), "alamat UI web, mis. 127.0.0.1:8787 (kosong = mati; env SHIKIGAMI_WEB)")
	webDir := fl.String("web-dir", os.Getenv("SHIKIGAMI_WEB_DIR"), "sajikan UI dari folder ini, bukan yang di-embed")
	webAny := fl.Bool("web-allow-nonloopback", false, "izinkan --web di alamat selain loopback (berisiko)")
	webNoAuth := fl.Bool("web-no-auth", os.Getenv("SHIKIGAMI_WEB_NO_AUTH") == "1", "UI web tanpa token (hanya loopback di belakang tailscale serve; env SHIKIGAMI_WEB_NO_AUTH=1)")
	webHosts := fl.String("web-allow-host", os.Getenv("SHIKIGAMI_WEB_ALLOW_HOST"), "batasi --web-no-auth ke host ini saja (selain localhost), pisahkan dengan koma; kosong = *.ts.net")
	if err := fl.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	dataDir, err := paths.DataDir()
	if err != nil {
		logger.Error("gagal menentukan data dir", "err", err)
		return 1
	}
	socketPath, err := paths.SocketPath()
	if err != nil {
		logger.Error("gagal menentukan path socket", "err", err)
		return 1
	}

	deps := &Deps{
		DataDir:    dataDir,
		SocketPath: socketPath,
		Logger:     logger,
		Version:    version,
		Started:    time.Now(),
	}
	srv := ipc.NewServer(socketPath, logger)
	srv.SetInfo(func() map[string]any {
		return map[string]any{
			"version":   deps.Version,
			"pid":       os.Getpid(),
			"startedAt": deps.Started.Format(time.RFC3339),
			"dataDir":   deps.DataDir,
			"socket":    deps.SocketPath,
			"modules":   moduleNames(),
		}
	})
	wireAll(srv, deps)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *webAddr != "" {
		var static fs.FS
		if *webDir != "" {
			static = os.DirFS(*webDir)
		}
		ws, werr := webui.New(webui.Options{
			Addr: *webAddr, DataDir: dataDir, IPC: srv, Static: static,
			Logger: logger, AllowNonLoopback: *webAny,
			NoAuth: *webNoAuth, AllowHosts: strings.Split(*webHosts, ","),
		})
		if werr != nil {
			fmt.Fprintln(os.Stderr, "shikigamid:", werr)
			return 1
		}
		go func() {
			err := ws.Run(ctx, func(addr string) {
				logger.Info("UI web aktif", "addr", addr, "token", webui.TokenPath(dataDir),
					"petunjuk", "ambil token: shikigamictl web token", "tanpa_token", *webNoAuth)
			})
			if err != nil {
				logger.Error("UI web berhenti dengan galat", "err", err)
			}
		}()
	}

	logger.Info("shikigamid mulai", "version", version, "pid", os.Getpid(), "socket", socketPath, "modules", moduleNames())

	if err := srv.Serve(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("daemon berhenti dengan galat", "err", err)
		return 1
	}
	logger.Info("shikigamid berhenti")
	return 0
}

package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/paths"
	"github.com/NooBeeID/shikigami/internal/webui"
)

func init() {
	RegisterCommand(Command{
		Name:     "web",
		Summary:  "Token untuk UI web (token|rotate|status)",
		NoDaemon: true,
		Run: func(_ context.Context, _ *ipc.Client, args []string) error {
			return runWeb(args, os.Stdout)
		},
	})
}

const webUsage = `Penggunaan: shikigamictl web <perintah>

  token    Cetak token login UI web (dibuat bila belum ada)
  rotate   Ganti token; semua sesi browser yang sedang login diputus
  status   Lokasi berkas token dan apakah sudah ada

UI web dinyalakan dengan: shikigamid --web 127.0.0.1:8787
Token setara kunci shell di mesin ini: jangan dibagikan.
`

func runWeb(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, webUsage)
		return nil
	}
	dir, err := paths.DataDir()
	if err != nil {
		return err
	}
	switch args[0] {
	case "token":
		tok, err := webui.LoadOrCreateToken(dir)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, tok)
	case "rotate":
		tok, err := webui.RotateToken(dir)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, tok)
	case "status":
		_, ok, err := webui.ReadToken(dir)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "berkas token: %s\nada: %v\n", webui.TokenPath(dir), ok)
	default:
		return fmt.Errorf("perintah tidak dikenal: %s (lihat: shikigamictl web help)", args[0])
	}
	return nil
}

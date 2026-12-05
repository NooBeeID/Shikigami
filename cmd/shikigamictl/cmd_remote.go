package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/remote"
)

func init() {
	RegisterCommand(Command{
		Name:     "remote",
		Summary:  "Kelola server remote via SSH (add|install|list|test|restart|rm)",
		NoDaemon: true,
		Run: func(ctx context.Context, _ *ipc.Client, args []string) error {
			return runRemote(ctx, args, os.Stdout, os.Stderr)
		},
	})
}

const remoteUsage = `Penggunaan: shikigamictl remote <perintah>

  add <nama> <user@host> [-p port] [-i key] [--bin-dir dir] [--no-install]
        Daftarkan server, pasang shikigamid di sana, dan simpan.
  install <nama> [--bin-dir dir] [--force]   Pasang/perbarui daemon di server
  list                                       Daftar server
  test <nama>                                Uji SSH + daemon di server
  restart <nama>                             Hentikan daemon di server (sesi ikut berhenti)
  rm <nama>                                  Hapus dari daftar (server tidak diubah)

Otentikasi memakai SSH key (BatchMode): daftarkan public key Anda di server lebih dulu.
`

func runRemote(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, remoteUsage)
		return nil
	}
	store, err := remote.DefaultStore()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	sub, rest := args[0], args[1:]

	progress := func(s string) { fmt.Fprintln(stdout, "  "+s) }

	switch sub {
	case "add":
		fs := flag.NewFlagSet("remote add", flag.ContinueOnError)
		fs.SetOutput(stderr)
		port := fs.Int("p", 0, "port ssh")
		key := fs.String("i", "", "path private key")
		binDir := fs.String("bin-dir", "", "folder biner untuk OS server")
		noInstall := fs.Bool("no-install", false, "hanya simpan, jangan pasang daemon")
		pos, err := parseInterspersed(fs, rest)
		if err != nil {
			return err
		}
		if len(pos) != 2 {
			return errors.New("pakai: shikigamictl remote add <nama> <user@host> [-p port] [-i key]")
		}
		h := remote.Host{Name: pos[0], Target: pos[1], Port: *port, Identity: *key}
		if err := h.Validate(); err != nil {
			return err
		}
		if *noInstall {
			return savePrint(store, h, stdout)
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		h, _, err = remote.Install(cctx, h, remote.InstallOptions{BinDir: *binDir}, progress)
		if err != nil {
			return err
		}
		return savePrint(store, h, stdout)

	case "install":
		fs := flag.NewFlagSet("remote install", flag.ContinueOnError)
		fs.SetOutput(stderr)
		binDir := fs.String("bin-dir", "", "folder biner untuk OS server")
		force := fs.Bool("force", false, "pasang ulang walau sama")
		pos, err := parseInterspersed(fs, rest)
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return errors.New("pakai: shikigamictl remote install <nama>")
		}
		h, err := store.Get(pos[0])
		if err != nil {
			return err
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		h, _, err = remote.Install(cctx, h, remote.InstallOptions{BinDir: *binDir, Force: *force}, progress)
		if err != nil {
			return err
		}
		return savePrint(store, h, stdout)

	case "list", "ls":
		hosts, err := store.List()
		if err != nil {
			return err
		}
		if len(hosts) == 0 {
			fmt.Fprintln(stdout, "Belum ada server. Tambah dengan: shikigamictl remote add <nama> <user@host>")
			return nil
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "NAMA\tTARGET\tPORT\tOS")
		for _, h := range hosts {
			p := "-"
			if h.Port > 0 {
				p = fmt.Sprint(h.Port)
			}
			osArch := "-"
			if h.OS != "" {
				osArch = h.OS + "/" + h.Arch
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", h.Name, h.Target, p, osArch)
		}
		return tw.Flush()

	case "test":
		if len(rest) != 1 {
			return errors.New("pakai: shikigamictl remote test <nama>")
		}
		h, err := store.Get(rest[0])
		if err != nil {
			return err
		}
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		info, err := remote.Test(cctx, h)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "OK: daemon versi %v, pid %v, data %v\n", info["version"], info["pid"], info["dataDir"])
		return nil

	case "restart":
		if len(rest) != 1 {
			return errors.New("pakai: shikigamictl remote restart <nama>")
		}
		h, err := store.Get(rest[0])
		if err != nil {
			return err
		}
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		if err := remote.RestartDaemon(cctx, h); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Daemon dihentikan; akan dinyalakan ulang pada koneksi berikutnya.")
		return nil

	case "rm", "remove":
		if len(rest) != 1 {
			return errors.New("pakai: shikigamictl remote rm <nama>")
		}
		if err := store.Remove(rest[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Dihapus dari daftar (server tidak diubah).")
		return nil
	}
	fmt.Fprint(stderr, remoteUsage)
	return fmt.Errorf("perintah tidak dikenal: %q", sub)
}

func savePrint(store *remote.Store, h remote.Host, w io.Writer) error {
	if err := store.Put(h); err != nil {
		return err
	}
	fmt.Fprintf(w, "Tersimpan: %s (%s)\n", h.Name, h.Target)
	return nil
}

// parseInterspersed mengurai flag yang boleh berada sebelum/sesudah argumen posisional.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	return pos, nil
}

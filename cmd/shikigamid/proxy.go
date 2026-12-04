package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/paths"
	"github.com/NooBeeID/shikigami/internal/platform"
)

const (
	proxyWaitTimeout  = 8 * time.Second
	proxyWaitInterval = 100 * time.Millisecond
)

// runSubcommand menangani "shikigamid proxy|stop|version"; ok=false bila bukan subcommand.
func runSubcommand(args []string) (code int, ok bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "proxy":
		return runProxy(os.Stdin, os.Stdout), true
	case "stop":
		return runStop(), true
	case "version", "--version":
		fmt.Println(version)
		return 0, true
	}
	return 0, false
}

// runProxy menyambungkan stdin/stdout ke socket daemon lokal (menyalakannya bila
// belum hidup). Dipanggil lewat SSH oleh klien remote: stdout hanya berisi
// protokol IPC, semua pesan diagnostik ke stderr.
func runProxy(in io.Reader, out io.Writer) int {
	sock, err := paths.SocketPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shikigamid proxy:", err)
		return 1
	}
	nc, err := dialOrSpawn(sock)
	if err != nil {
		fmt.Fprintln(os.Stderr, "shikigamid proxy:", err)
		return 1
	}
	defer nc.Close()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // daemon -> klien
		defer wg.Done()
		_, _ = io.Copy(out, nc)
	}()
	_, _ = io.Copy(nc, in) // klien -> daemon; selesai saat stdin ditutup
	if uc, ok := nc.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	wg.Wait()
	return 0
}

func dialOrSpawn(sock string) (net.Conn, error) {
	if nc, err := net.Dial("unix", sock); err == nil {
		return nc, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("tidak bisa menemukan biner daemon: %w", err)
	}
	cmd := exec.Command(exe)
	logf := openLog()
	if logf != nil {
		cmd.Stdout = logf
		cmd.Stderr = logf
	}
	platform.Detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("gagal menjalankan daemon: %w", err)
	}
	_ = cmd.Process.Release()
	if logf != nil {
		logf.Close()
	}
	deadline := time.Now().Add(proxyWaitTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(proxyWaitInterval)
		if nc, err := net.Dial("unix", sock); err == nil {
			return nc, nil
		}
	}
	return nil, fmt.Errorf("daemon tidak siap dalam %s (socket %s)", proxyWaitTimeout, sock)
}

func openLog() *os.File {
	dir, err := paths.DataDir()
	if err != nil {
		return nil
	}
	f, err := os.OpenFile(dir+string(os.PathSeparator)+"shikigamid.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil
	}
	return f
}

// runStop menghentikan daemon lokal yang sedang berjalan (dipakai saat update remote).
func runStop() int {
	sock, err := paths.SocketPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shikigamid stop:", err)
		return 1
	}
	c, err := ipc.Dial(sock)
	if err != nil {
		fmt.Println("daemon tidak berjalan")
		return 0
	}
	var info struct {
		PID int `json:"pid"`
	}
	err = c.Call("daemon.info", nil, &info)
	c.Close()
	if err != nil || info.PID <= 0 {
		fmt.Fprintln(os.Stderr, "shikigamid stop: gagal membaca pid daemon")
		return 1
	}
	platform.Terminate(info.PID)
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, derr := net.Dial("unix", sock); derr != nil {
			fmt.Println("daemon dihentikan")
			return 0
		}
	}
	fmt.Fprintln(os.Stderr, "shikigamid stop: daemon belum berhenti")
	return 1
}

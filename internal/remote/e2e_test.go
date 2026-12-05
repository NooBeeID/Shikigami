package remote

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/NooBeeID/shikigami/internal/remote/sshtest"
)

type pidInfo struct {
	PID int `json:"pid"`
}

func daemonPID(t *testing.T, ctx context.Context, h Host) int {
	t.Helper()
	c, err := Dial(ctx, h)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	var d pidInfo
	if err := c.Call("daemon.info", nil, &d); err != nil {
		t.Fatalf("daemon.info: %v", err)
	}
	return d.PID
}

// TestEndToEnd menjalankan alur nyata: ssh (biner sistem) -> server SSH uji ->
// `shikigamid proxy` -> daemon. Memverifikasi install, dial, panggilan IPC, reconnect, restart.
func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("lewati e2e pada -short")
	}
	if _, err := SSHBinary(); err != nil {
		t.Skip("ssh tidak tersedia")
	}

	base, err := os.MkdirTemp(shortTmp(), "shk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	binDir := filepath.Join(base, "bin")
	home := filepath.Join(base, "home")
	data := filepath.Join(base, "data")
	for _, d := range []string{binDir, home, data} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, n := range []string{"shikigamid", "shikigamictl"} {
		out, err := exec.Command("go", "build", "-o", filepath.Join(binDir, n+suffix), "../../cmd/"+n).CombinedOutput()
		if err != nil {
			t.Fatalf("build %s: %v\n%s", n, err, out)
		}
	}

	priv, authorized, err := sshtest.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(base, "id_ed25519")
	if err := os.WriteFile(keyFile, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	restrictKey(t, keyFile)

	srv, err := sshtest.Start(0, authorized, []string{"HOME=" + home, "USERPROFILE=" + home, "SHIKIGAMI_DATA_DIR=" + data})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)

	t.Setenv(EnvSSHOpts, "-o UserKnownHostsFile="+filepath.Join(base, "known_hosts")+" -o LogLevel=ERROR")
	h := Host{Name: "uji", Target: "tester@127.0.0.1", Port: srv.Port, Identity: keyFile}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Sebelum install: Dial harus gagal dengan petunjuk install.
	pre := h
	pre.OS = runtime.GOOS
	if _, err := Dial(ctx, pre); err == nil {
		t.Fatal("Dial sebelum install seharusnya gagal")
	} else if !strings.Contains(err.Error(), "remote install") {
		t.Errorf("galat harus menyarankan install: %v", err)
	}

	var log []string
	h2, info, err := Install(ctx, h, InstallOptions{BinDir: binDir}, func(s string) { log = append(log, s) })
	if err != nil {
		t.Fatalf("Install: %v\nlog: %v", err, log)
	}
	if h2.OS == "" || h2.Arch == "" || info.Version == "" {
		t.Fatalf("info tak lengkap: %+v %+v", h2, info)
	}
	t.Logf("install log: %v", log)

	// Panggilan IPC melalui terowongan: pemilih folder melihat isi disk server.
	if err := os.MkdirAll(filepath.Join(home, "proyek-a"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := Dial(ctx, h2)
	if err != nil {
		t.Fatal(err)
	}
	var br struct {
		Path    string `json:"path"`
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := c.Call("fs.browse", map[string]any{"path": home}, &br); err != nil {
		t.Fatalf("fs.browse: %v", err)
	}
	found := false
	for _, e := range br.Entries {
		if e.Name == "proyek-a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("proyek-a tidak terlihat lewat tunnel: %+v", br)
	}
	_ = c.Close()

	// Install ulang tanpa perubahan: kedua biner dilewati.
	log = nil
	if _, _, err := Install(ctx, h2, InstallOptions{BinDir: binDir}, func(s string) { log = append(log, s) }); err != nil {
		t.Fatalf("install ulang: %v", err)
	}
	skipped := 0
	for _, l := range log {
		if strings.HasSuffix(l, "dilewati") {
			skipped++
		}
	}
	if skipped != 2 {
		t.Errorf("install ulang harus melewati 2 biner, dapat %d: %v", skipped, log)
	}

	// Daemon bertahan saat klien putus; reconnect menyambung ke daemon yang sama.
	p1 := daemonPID(t, ctx, h2)
	p2 := daemonPID(t, ctx, h2)
	if p1 == 0 || p1 != p2 {
		t.Fatalf("daemon harus sama setelah reconnect: %d vs %d", p1, p2)
	}

	// Restart menghentikan daemon; koneksi berikutnya menyalakan yang baru.
	if err := RestartDaemon(ctx, h2); err != nil {
		t.Fatalf("restart: %v", err)
	}
	p3 := daemonPID(t, ctx, h2)
	if p3 == 0 || p3 == p1 {
		t.Fatalf("daemon harus baru setelah restart: %d vs %d", p1, p3)
	}
	_ = RestartDaemon(ctx, h2)
}

func shortTmp() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	return "/tmp" // path socket unix punya batas panjang di macOS
}

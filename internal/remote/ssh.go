package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/platform"
)

const (
	// EnvSSH meng-override biner ssh (uji/diagnostik); default: ssh di PATH.
	EnvSSH = "SHIKIGAMI_SSH"
	// EnvSSHOpts menambah opsi ssh (dipisah spasi), mis. "-o UserKnownHostsFile=/dev/null".
	EnvSSHOpts = "SHIKIGAMI_SSH_OPTS"

	handshakeTimeout = 25 * time.Second
	closeGrace       = 2 * time.Second
	stderrKeep       = 4096
	scpTimeout       = 5 * time.Minute
)

// SSHBinary mengembalikan path biner ssh.
func SSHBinary() (string, error) {
	if v := os.Getenv(EnvSSH); v != "" {
		return v, nil
	}
	p, err := exec.LookPath("ssh")
	if err != nil {
		return "", errors.New("biner ssh tidak ditemukan di PATH (pasang OpenSSH client)")
	}
	return p, nil
}

// sshArgs menyusun argumen ssh non-interaktif untuk host (tanpa command).
func (h Host) sshArgs() []string {
	return append(append([]string{"-T"}, h.connOpts("-p")...), h.Target)
}

// connOpts adalah opsi koneksi yang dipakai bersama ssh dan scp. portFlag: "-p" (ssh) / "-P" (scp).
func (h Host) connOpts(portFlag string) []string {
	a := []string{
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
	}
	if extra := strings.Fields(os.Getenv(EnvSSHOpts)); len(extra) > 0 {
		a = append(a, extra...)
	}
	if h.Port > 0 {
		a = append(a, portFlag, strconv.Itoa(h.Port))
	}
	if h.Identity != "" {
		a = append(a, "-i", h.Identity, "-o", "IdentitiesOnly=yes")
	}
	return a
}

// SCPBinary mencari scp: di folder yang sama dengan ssh, lalu di PATH.
func SCPBinary() (string, error) {
	if ssh, err := SSHBinary(); err == nil {
		name := "scp"
		if strings.HasSuffix(strings.ToLower(ssh), ".exe") {
			name = "scp.exe"
		}
		sib := filepath.Join(filepath.Dir(ssh), name)
		if st, err := os.Stat(sib); err == nil && !st.IsDir() {
			return sib, nil
		}
	}
	p, err := exec.LookPath("scp")
	if err != nil {
		return "", errors.New("biner scp tidak ditemukan")
	}
	return p, nil
}

// scpTo menyalin file lokal ke path remote (relatif terhadap home) lewat scp.
func scpTo(ctx context.Context, h Host, local, remotePath string) (string, error) {
	scp, err := SCPBinary()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, scpTimeout)
	defer cancel()
	args := append(h.connOpts("-P"), "-q", local, h.Target+":"+remotePath)
	cmd := exec.CommandContext(ctx, scp, args...)
	platform.HideWindow(cmd)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return strings.TrimSpace(errb.String()), fmt.Errorf("scp melewati batas waktu %s", scpTimeout)
		}
		return strings.TrimSpace(errb.String()), err
	}
	return "", nil
}

// posixQuote membungkus s dengan kutip tunggal untuk shell POSIX.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// binDirUnix / binDirWin adalah lokasi default biner di server.
const (
	binDirUnix = `$HOME/.shikigami/bin`
	binDirWin  = `%USERPROFILE%\.shikigami\bin`
)

// binaryName menambah ".exe" untuk server Windows.
func (h Host) binaryName(base string) string {
	if h.IsWindows() {
		return base + ".exe"
	}
	return base
}

// RemoteCommand menyusun command yang dijalankan di server untuk subcommand shikigamid
// (proxy|stop|version). Server unix: exec lewat shell login; Windows: lewat cmd /c
// dengan `cd /d` agar aman terhadap spasi pada path profil dan tak tergantung shell default.
func (h Host) RemoteCommand(sub string) string {
	if h.IsWindows() {
		dir, file := binDirWin, h.binaryName("shikigamid")
		if h.BinPath != "" {
			if i := strings.LastIndexAny(h.BinPath, `\/`); i >= 0 {
				dir, file = h.BinPath[:i], h.BinPath[i+1:]
			}
		}
		// ".\\" agar tak bergantung pada pencarian direktori kerja di PATH (NoDefaultCurrentDirectoryInExePath).
		return fmt.Sprintf(`cmd /c "cd /d %s && .\%s %s"`, dir, file, sub)
	}
	if h.BinPath != "" {
		return fmt.Sprintf("exec %s %s", posixQuote(h.BinPath), sub)
	}
	return fmt.Sprintf(`exec "%s/shikigamid" %s`, binDirUnix, sub)
}

// Conn adalah transport dua arah di atas stdio proses ssh.
type Conn struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	errBuf *tailBuffer
	once   sync.Once
}

func (c *Conn) Read(p []byte) (int, error)  { return c.stdout.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return c.stdin.Write(p) }

// Close menutup stdin (EOF ke proxy) lalu menghentikan ssh bila belum selesai.
func (c *Conn) Close() error {
	c.once.Do(func() {
		_ = c.stdin.Close()
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(closeGrace):
			if c.cmd.Process != nil {
				_ = c.cmd.Process.Kill()
			}
			<-done
		}
	})
	return nil
}

// Stderr mengembalikan ekor stderr ssh (untuk pesan galat).
func (c *Conn) Stderr() string { return c.errBuf.String() }

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > stderrKeep {
		t.buf = t.buf[len(t.buf)-stderrKeep:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(bytes.ToValidUTF8(t.buf, nil)))
}

// openConn menjalankan `ssh <opts> target <command>` dengan stdio terpipa.
func openConn(ctx context.Context, h Host, command string) (*Conn, error) {
	ssh, err := SSHBinary()
	if err != nil {
		return nil, err
	}
	args := append(h.sshArgs(), command)
	cmd := exec.CommandContext(ctx, ssh, args...)
	platform.HideWindow(cmd)
	errBuf := &tailBuffer{}
	cmd.Stderr = errBuf
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("gagal menjalankan ssh: %w", err)
	}
	return &Conn{cmd: cmd, stdin: in, stdout: out, errBuf: errBuf}, nil
}

// Dial membuka koneksi ke daemon di host dan memverifikasinya dengan ping.
// Client yang dikembalikan memiliki transport; Close() menutup ssh.
func Dial(ctx context.Context, h Host) (*ipc.Client, error) {
	if err := h.Validate(); err != nil {
		return nil, err
	}
	// Konteks hanya untuk proses ssh selama hidup koneksi: jangan batalkan saat
	// handshake selesai, jadi pakai konteks latar dan hormati ctx hanya di handshake.
	conn, err := openConn(context.Background(), h, h.RemoteCommand("proxy"))
	if err != nil {
		return nil, err
	}
	c := ipc.NewClient(conn)

	res := make(chan error, 1)
	go func() { res <- c.Call("ping", nil, nil) }()
	select {
	case err = <-res:
	case <-time.After(handshakeTimeout):
		err = errors.New("waktu habis menunggu daemon di server")
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		_ = c.Close()
		return nil, explain(h, err, conn.Stderr())
	}
	return c, nil
}

// explain mengubah galat ssh mentah menjadi pesan yang bisa ditindaklanjuti.
func explain(h Host, err error, stderr string) error {
	low := strings.ToLower(stderr)
	switch {
	case strings.Contains(low, "permission denied"):
		return fmt.Errorf("ssh ditolak (public key belum terdaftar di server, atau key bersandi tanpa ssh-agent): %s", lastLine(stderr))
	case strings.Contains(low, "could not resolve") || strings.Contains(low, "name or service not known"):
		return fmt.Errorf("host %q tidak ditemukan: %s", h.Target, lastLine(stderr))
	case strings.Contains(low, "connection timed out") || strings.Contains(low, "connection refused") ||
		strings.Contains(low, "no route to host") || strings.Contains(low, "network is unreachable"):
		return fmt.Errorf("server tidak terjangkau (periksa jaringan/Tailscale dan sshd): %s", lastLine(stderr))
	case strings.Contains(low, "host key verification failed") || strings.Contains(low, "remote host identification has changed"):
		return fmt.Errorf("kunci host server berubah atau tidak cocok: %s", lastLine(stderr))
	case strings.Contains(low, "not found") || strings.Contains(low, "no such file") || strings.Contains(low, "not recognized") ||
		strings.Contains(low, "cannot find the path") || strings.Contains(low, "cannot find the file"):
		return fmt.Errorf("shikigamid belum terpasang di server; jalankan: shikigamictl remote install %s", h.Name)
	}
	if stderr != "" {
		return fmt.Errorf("%w: %s", err, lastLine(stderr))
	}
	return err
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return s
}

// run menjalankan command satu kali di server dan mengumpulkan stdout/stderr.
func run(ctx context.Context, h Host, command string, stdin io.Reader) (string, string, error) {
	ssh, err := SSHBinary()
	if err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(ctx, ssh, append(h.sshArgs(), command)...)
	platform.HideWindow(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	cmd.Stdin = stdin
	err = cmd.Run()
	return strings.TrimSpace(out.String()), strings.TrimSpace(errb.String()), err
}

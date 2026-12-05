package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/NooBeeID/shikigami/internal/platform"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

// DefaultPort adalah port bawaan server web.
const DefaultPort = 8787

const configFile = "web.json"

// Config adalah pengaturan server web yang disimpan di <DataDir>/web.json.
type Config struct {
	Enabled        bool     `json:"enabled"`
	Port           int      `json:"port"`
	NoAuth         bool     `json:"noAuth"`
	AllowHosts     []string `json:"allowHosts"`
	TailscaleServe bool     `json:"tailscaleServe"`
}

// TSInfo adalah keadaan Tailscale di mesin ini.
type TSInfo struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	DNSName   string `json:"dnsName"`
	Serving   bool   `json:"serving"`
	Error     string `json:"error,omitempty"`
}

// Status adalah keadaan server web untuk UI.
type Status struct {
	Config    Config `json:"config"`
	Running   bool   `json:"running"`
	Forced    bool   `json:"forced"` // dijalankan dari flag --web; pengaturan tidak bisa diubah dari UI
	Addr      string `json:"addr"`
	URL       string `json:"url,omitempty"`
	Error     string `json:"error,omitempty"`
	HasToken  bool   `json:"hasToken"`
	Tailscale TSInfo `json:"tailscale"`
}

// tsRunner menjalankan perintah tailscale (diganti di tes).
type tsRunner func(ctx context.Context, args ...string) ([]byte, error)

// Manager menyalakan, mematikan, dan menyimpan pengaturan server web saat daemon berjalan.
type Manager struct {
	dataDir string
	ipc     *ipc.Server
	static  fs.FS
	logger  *slog.Logger
	ts      tsRunner

	mu      sync.Mutex
	cfg     Config
	forced  bool
	cancel  context.CancelFunc
	done    chan struct{}
	addr    string
	lastErr string
	tsCache TSInfo
	tsAt    time.Time
}

// NewManager membaca pengaturan tersimpan. static nil = UI yang di-embed.
func NewManager(dataDir string, is *ipc.Server, static fs.FS, lg *slog.Logger) *Manager {
	if lg == nil {
		lg = slog.Default()
	}
	m := &Manager{dataDir: dataDir, ipc: is, static: static, logger: lg, ts: runTailscale}
	m.cfg = m.load()
	return m
}

func (m *Manager) load() Config {
	c := Config{Port: DefaultPort, AllowHosts: []string{}}
	b, err := os.ReadFile(filepath.Join(m.dataDir, configFile))
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return normalize(c)
}

func (m *Manager) save() error {
	b, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(m.dataDir, configFile)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func normalize(c Config) Config {
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	seen := map[string]bool{}
	hosts := []string{}
	for _, h := range c.AllowHosts {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
		h = strings.TrimSuffix(strings.SplitN(h, "/", 2)[0], ".")
		if i := strings.LastIndex(h, ":"); i > 0 && !strings.Contains(h[i:], "]") {
			h = h[:i]
		}
		if h != "" && !seen[h] {
			seen[h] = true
			hosts = append(hosts, h)
		}
	}
	c.AllowHosts = hosts
	return c
}

func validate(c Config) error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port %d tidak valid (1-65535)", c.Port)
	}
	for _, h := range c.AllowHosts {
		if strings.ContainsAny(h, " /\\@?#") {
			return fmt.Errorf("host %q tidak valid", h)
		}
	}
	return nil
}

// AutoStart menyalakan server bila pengaturan tersimpan mengaktifkannya.
func (m *Manager) AutoStart() {
	m.mu.Lock()
	on := m.cfg.Enabled && !m.forced
	m.mu.Unlock()
	if !on {
		return
	}
	if err := m.Start(); err != nil {
		m.logger.Error("UI web gagal dinyalakan otomatis", "err", err)
	}
}

// StartForced menyalakan server dari flag baris perintah. Pengaturan tidak disimpan
// dan tidak bisa diubah dari UI sampai daemon dijalankan ulang.
func (m *Manager) StartForced(o Options) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return errors.New("server web sudah berjalan")
	}
	m.forced = true
	o.DataDir, o.IPC, o.Logger = m.dataDir, m.ipc, m.logger
	if o.Static == nil {
		o.Static = m.static
	}
	return m.runLocked(o)
}

func (m *Manager) options() Options {
	return Options{
		Addr: fmt.Sprintf("127.0.0.1:%d", m.cfg.Port), DataDir: m.dataDir, IPC: m.ipc,
		Static: m.static, Logger: m.logger, NoAuth: m.cfg.NoAuth, AllowHosts: m.cfg.AllowHosts,
	}
}

func (m *Manager) runLocked(o Options) error {
	srv, err := New(o)
	if err != nil {
		m.lastErr = err.Error()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan struct{})
	errc := make(chan error, 1)
	go func() {
		defer close(done)
		err := srv.Run(ctx, func(a string) { ready <- a })
		if err != nil {
			errc <- err
		}
	}()
	select {
	case a := <-ready:
		m.addr, m.cancel, m.done, m.lastErr = a, cancel, done, ""
		m.logger.Info("UI web aktif", "addr", a, "tanpa_token", o.NoAuth)
		return nil
	case err := <-errc:
		cancel()
		m.lastErr = err.Error()
		return err
	case <-time.After(5 * time.Second):
		cancel()
		m.lastErr = "server web tidak siap dalam 5 detik"
		return errors.New(m.lastErr)
	}
}

func (m *Manager) stopLocked() {
	if m.cancel == nil {
		return
	}
	m.cancel()
	<-m.done
	m.cancel, m.done, m.addr = nil, nil, ""
}

// Start menyalakan server dari pengaturan tersimpan dan menandainya aktif.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forced {
		return errors.New("server web dijalankan dari flag --web; ubah lewat daemon")
	}
	if err := validate(m.cfg); err != nil {
		return err
	}
	if m.cancel == nil {
		if err := m.runLocked(m.options()); err != nil {
			m.cfg.Enabled = false
			_ = m.save()
			return err
		}
	}
	m.cfg.Enabled = true
	if err := m.save(); err != nil {
		return err
	}
	if m.cfg.TailscaleServe {
		if err := m.tsServe(m.cfg.Port); err != nil {
			m.lastErr = "Tailscale serve gagal: " + err.Error()
		}
	}
	return nil
}

// Stop mematikan server dan tailscale serve yang dipasang oleh Shikigami.
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forced {
		return errors.New("server web dijalankan dari flag --web; hentikan daemon")
	}
	if m.cfg.TailscaleServe {
		_ = m.tsOff()
	}
	m.stopLocked()
	m.cfg.Enabled = false
	m.lastErr = ""
	return m.save()
}

// Configure menyimpan pengaturan baru dan memulai ulang server bila sedang berjalan.
func (m *Manager) Configure(c Config) error {
	c = normalize(c)
	if err := validate(c); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forced {
		return errors.New("server web dijalankan dari flag --web; pengaturan tidak bisa diubah dari UI")
	}
	old := m.cfg
	running := m.cancel != nil
	m.tsAt = time.Time{} // port bisa berubah: jangan pakai cache status Tailscale lama
	c.Enabled = old.Enabled
	m.cfg = c
	if err := m.save(); err != nil {
		m.cfg = old
		return err
	}
	if !running {
		return nil
	}
	if old.TailscaleServe {
		_ = m.tsOff()
	}
	m.stopLocked()
	if err := m.runLocked(m.options()); err != nil {
		m.cfg.Enabled = false
		_ = m.save()
		return err
	}
	if c.TailscaleServe {
		if err := m.tsServe(c.Port); err != nil {
			m.lastErr = "Tailscale serve gagal: " + err.Error()
		}
	}
	return nil
}

// Close mematikan server saat daemon berhenti (pengaturan Enabled tidak diubah).
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil && m.cfg.TailscaleServe && !m.forced {
		_ = m.tsOff()
	}
	m.stopLocked()
}

// Status mengembalikan keadaan terkini, termasuk Tailscale.
func (m *Manager) Status(ctx context.Context) Status {
	m.mu.Lock()
	st := Status{Config: m.cfg, Running: m.cancel != nil, Forced: m.forced, Addr: m.addr, Error: m.lastErr}
	port := m.cfg.Port
	m.mu.Unlock()
	_, st.HasToken, _ = ReadToken(m.dataDir)
	st.Tailscale = m.tailscaleInfo(ctx, port)
	if st.Running && st.Tailscale.Serving && st.Tailscale.DNSName != "" {
		st.URL = "https://" + st.Tailscale.DNSName
	}
	if st.Running && st.URL == "" {
		st.URL = "http://" + st.Addr
	}
	return st
}

// Token mengembalikan token login (dibuat bila belum ada).
func (m *Manager) Token() (string, error) { return LoadOrCreateToken(m.dataDir) }

// Rotate mengganti token dan memutus sesi browser yang sedang login.
func (m *Manager) Rotate() (string, error) { return RotateToken(m.dataDir) }

// ---- Tailscale ----

func tailscaleBinary() (string, error) {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p, nil
	}
	var cands []string
	switch runtime.GOOS {
	case "windows":
		cands = []string{`C:\Program Files\Tailscale\tailscale.exe`, `C:\Program Files (x86)\Tailscale\tailscale.exe`}
	case "darwin":
		cands = []string{"/Applications/Tailscale.app/Contents/MacOS/Tailscale"}
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("tailscale tidak ditemukan")
}

func runTailscale(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := tailscaleBinary()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	platform.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func (m *Manager) tsServe(port int) error {
	_, err := m.ts(context.Background(), "serve", "--bg", fmt.Sprint(port))
	m.tsAt = time.Time{}
	return err
}

func (m *Manager) tsOff() error {
	_, err := m.ts(context.Background(), "serve", "--https=443", "off")
	m.tsAt = time.Time{}
	return err
}

// tailscaleInfo memakai cache 5 detik agar polling UI tidak membanjiri CLI.
func (m *Manager) tailscaleInfo(ctx context.Context, port int) TSInfo {
	m.mu.Lock()
	if time.Since(m.tsAt) < 5*time.Second {
		c := m.tsCache
		m.mu.Unlock()
		return c
	}
	m.mu.Unlock()

	info := TSInfo{}
	out, err := m.ts(ctx, "status", "--json")
	switch {
	case err != nil && out == nil:
		info.Error = err.Error()
	default:
		info.Installed = true
		var js struct {
			BackendState string
			Self         struct{ DNSName string }
		}
		if json.Unmarshal(out, &js) == nil {
			info.Running = js.BackendState == "Running"
			info.DNSName = strings.TrimSuffix(js.Self.DNSName, ".")
		} else if err != nil {
			info.Error = err.Error()
		}
		if info.Running {
			if so, serr := m.ts(ctx, "serve", "status", "--json"); serr == nil {
				info.Serving = strings.Contains(string(so), fmt.Sprintf("127.0.0.1:%d", port)) ||
					strings.Contains(string(so), fmt.Sprintf("localhost:%d", port))
			}
		}
	}
	m.mu.Lock()
	m.tsCache, m.tsAt = info, time.Now()
	m.mu.Unlock()
	return info
}

// ---- IPC ----

// RegisterIPC mendaftarkan method web.* untuk aplikasi desktop.
func (m *Manager) RegisterIPC(srv *ipc.Server) {
	srv.Register("web.status", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return m.Status(ctx), nil
	})
	srv.Register("web.start", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := m.Start(); err != nil {
			return nil, err
		}
		return m.Status(ctx), nil
	})
	srv.Register("web.stop", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := m.Stop(); err != nil {
			return nil, err
		}
		return m.Status(ctx), nil
	})
	srv.Register("web.configure", func(ctx context.Context, p json.RawMessage) (any, error) {
		var c Config
		if err := json.Unmarshal(p, &c); err != nil {
			return nil, fmt.Errorf("parameter tidak valid: %w", err)
		}
		if err := m.Configure(c); err != nil {
			return nil, err
		}
		return m.Status(ctx), nil
	})
	srv.Register("web.token", func(context.Context, json.RawMessage) (any, error) {
		t, err := m.Token()
		return map[string]string{"token": t}, err
	})
	srv.Register("web.rotate", func(context.Context, json.RawMessage) (any, error) {
		t, err := m.Rotate()
		return map[string]string{"token": t}, err
	})
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/NooBeeID/shikigami/internal/appconfig"
	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/paths"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	EventMenuZoom                   = "menu:zoom"
	EventMenuOpenFolder             = "menu:open-folder"
	EventMenuNewWorkspaceFromFolder = "menu:new-workspace-from-folder"
	EventMenuToggleSidebarLeft      = "menu:toggle-sidebar-left"
	EventMenuToggleSidebarRight     = "menu:toggle-sidebar-right"
	EventFilesDropped               = "files:dropped"
)

// startupHooks dijalankan di SetContext; hanya diisi dari init().
var startupHooks []func(ctx context.Context, b *Bridge)

func registerStartupHook(fn func(ctx context.Context, b *Bridge)) {
	startupHooks = append(startupHooks, fn)
}

// Bridge menghubungkan frontend Wails ke daemon lewat IPC.
type Bridge struct {
	mu     sync.Mutex
	ctxMu  sync.RWMutex
	ctx    context.Context
	client *ipc.Client
	unsub  func()

	cfgOnce sync.Once
	cfg     *appconfig.Store
	cfgErr  error

	hosts hostState

	coOnce sync.Once
	co     *outputCoalescer
}

func NewBridge() *Bridge { return &Bridge{} }

func (b *Bridge) SetContext(ctx context.Context) {
	b.ctxMu.Lock()
	b.ctx = ctx
	b.ctxMu.Unlock()
	for _, fn := range startupHooks {
		fn(ctx, b)
	}
}

// emit mengirim event Wails; no-op bila ctx belum ada. Tidak mengambil b.mu.
func (b *Bridge) emit(name string, data ...any) {
	b.ctxMu.RLock()
	ctx := b.ctx
	b.ctxMu.RUnlock()
	if ctx == nil {
		return
	}
	runtime.EventsEmit(ctx, name, data...)
}

func (b *Bridge) configStore() (*appconfig.Store, error) {
	b.cfgOnce.Do(func() {
		p, err := appconfig.DefaultPath()
		if err != nil {
			b.cfgErr = fmt.Errorf("gagal menentukan lokasi config: %w", err)
			return
		}
		b.cfg = appconfig.Open(p)
	})
	return b.cfg, b.cfgErr
}

// OpenDirectoryDialog membuka dialog pilih folder; "" bila dibatalkan.
func (b *Bridge) OpenDirectoryDialog() (string, error) {
	b.ctxMu.RLock()
	ctx := b.ctx
	b.ctxMu.RUnlock()
	if ctx == nil {
		return "", errors.New("aplikasi belum siap")
	}
	return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
		Title:                "Pilih folder project",
		CanCreateDirectories: true,
	})
}

func (b *Bridge) AppConfigGet() (appconfig.Config, error) {
	s, err := b.configStore()
	if err != nil {
		return appconfig.Default(), err
	}
	return s.Get()
}

func (b *Bridge) AppConfigSet(patch map[string]any) (appconfig.Config, error) {
	s, err := b.configStore()
	if err != nil {
		return appconfig.Default(), err
	}
	return s.Patch(patch)
}

// connect harus dipanggil dengan b.mu terkunci.
func (b *Bridge) connect() (*ipc.Client, error) {
	if b.client != nil {
		return b.client, nil
	}
	var (
		c   *ipc.Client
		err error
	)
	if b.hosts.active != "" {
		c, err = b.dialRemote()
	} else {
		c, err = b.dialLocal()
	}
	if err != nil {
		return nil, err
	}
	unsub, err := c.Subscribe("", b.relay)
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("gagal berlangganan event daemon: %w", err)
	}
	b.client = c
	b.unsub = unsub
	b.watchClient(c)
	return c, nil
}

func (b *Bridge) dialLocal() (*ipc.Client, error) {
	sock, err := paths.SocketPath()
	if err != nil {
		return nil, fmt.Errorf("gagal menentukan path socket: %w", err)
	}
	c, err := ipc.Dial(sock)
	if err != nil {
		// Daemon mungkin masih dijalankan oleh auto-start (cold start): tunggu
		// lalu coba lagi. Bila daemon mati belakangan, EnsureDaemon menyalakannya.
		c, err = b.redialAfterStartup(sock)
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}

// redialAfterStartup dipanggil saat Dial pertama gagal.
func (b *Bridge) redialAfterStartup(sock string) (*ipc.Client, error) {
	waitDaemonStartup(daemonStartupDone, 2*daemonWaitTimeout)
	if c, err := ipc.Dial(sock); err == nil {
		return c, nil
	}
	if err := EnsureDaemon(context.Background()); err != nil {
		return nil, fmt.Errorf("daemon tidak berjalan di %s: %w", sock, err)
	}
	c, err := ipc.Dial(sock)
	if err != nil {
		return nil, fmt.Errorf("daemon tidak berjalan di %s", sock)
	}
	return c, nil
}

// relay tidak boleh mengambil b.mu (dipanggil dari goroutine client).
// Output terminal digabung per jendela waktu agar webview tidak kebanjiran event.
func (b *Bridge) relay(topic string, payload json.RawMessage) {
	b.coOnce.Do(func() { b.co = newOutputCoalescer(b.emit) })
	b.co.relay(topic, payload)
}

func (b *Bridge) drop(c *ipc.Client) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client != c {
		return
	}
	if b.unsub != nil {
		b.unsub()
	}
	_ = c.Close()
	b.client = nil
	b.unsub = nil
}

func (b *Bridge) Call(method string, params json.RawMessage) (json.RawMessage, error) {
	b.mu.Lock()
	c, err := b.connect()
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var p any
	if len(params) > 0 && string(params) != "null" {
		p = params
	}
	var out json.RawMessage
	if err := c.Call(method, p, &out); err != nil {
		var ie *ipc.Error
		if errors.As(err, &ie) {
			return nil, err
		}
		b.drop(c)
		return nil, fmt.Errorf("koneksi ke daemon terputus: %w", err)
	}
	if len(out) == 0 {
		return json.RawMessage("null"), nil
	}
	return out, nil
}

func (b *Bridge) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.hosts.gen++ // hentikan loop reconnect
	if b.unsub != nil {
		b.unsub()
		b.unsub = nil
	}
	if b.client != nil {
		err := b.client.Close()
		b.client = nil
		return err
	}
	return nil
}

// AppPID mengembalikan PID proses app, dipakai frontend sebagai appPid
// untuk resource.snapshot.
func (b *Bridge) AppPID() int {
	b.mu.Lock()
	remoteActive := b.hosts.active != ""
	b.mu.Unlock()
	if remoteActive {
		return 0 // PID aplikasi ini tidak bermakna bagi daemon di server
	}
	return os.Getpid()
}

// SetPageZoom mengatur zoom native webview; percent dibatasi 50-300.
func (b *Bridge) SetPageZoom(percent float64) {
	if percent < 50 {
		percent = 50
	}
	if percent > 300 {
		percent = 300
	}
	setNativePageZoom(percent / 100)
}

// quit menutup aplikasi lewat runtime Wails; no-op bila ctx belum ada.
func (b *Bridge) quit() {
	b.ctxMu.RLock()
	ctx := b.ctx
	b.ctxMu.RUnlock()
	if ctx != nil {
		runtime.Quit(ctx)
	}
}

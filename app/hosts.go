package main

import (
	"context"
	"fmt"
	"time"

	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/remote"
)

const (
	EventHostState   = "host:state"
	EventHostChanged = "host:changed"
	EventHostInstall = "host:install"

	remoteConnectTimeout = 35 * time.Second
	reconnectMin         = 2 * time.Second
	reconnectMax         = 30 * time.Second
)

// HostState menggambarkan koneksi GUI ke daemon. Active kosong = mesin ini.
type HostState struct {
	Active      string `json:"active"`
	State       string `json:"state"` // connected | connecting | disconnected
	Error       string `json:"error,omitempty"`
	Reconnected bool   `json:"reconnected,omitempty"`
}

// hostState dijaga oleh Bridge.mu.
type hostState struct {
	store   *remote.Store
	active  string
	gen     int // naik pada pergantian host/penutupan; membatalkan watcher & loop lama
	state   string
	err     string
	wasDown bool
	looping bool
}

func (b *Bridge) hostStore() (*remote.Store, error) {
	if b.hosts.store == nil {
		s, err := remote.DefaultStore()
		if err != nil {
			return nil, err
		}
		b.hosts.store = s
	}
	return b.hosts.store, nil
}

// snapshot harus dipanggil dengan b.mu terkunci.
func (b *Bridge) hostSnapshot() HostState {
	st := b.hosts.state
	if b.hosts.active == "" {
		st = "connected" // daemon lokal: dinyalakan otomatis, tidak ada status putus
	} else if st == "" {
		st = "connecting"
		if b.client != nil {
			st = "connected"
		}
	}
	return HostState{Active: b.hosts.active, State: st, Error: b.hosts.err}
}

// dialRemote dipanggil dari connect() dengan b.mu terkunci.
func (b *Bridge) dialRemote() (*ipc.Client, error) {
	store, err := b.hostStore()
	if err != nil {
		return nil, err
	}
	h, err := store.Get(b.hosts.active)
	if err != nil {
		return nil, err
	}
	b.hosts.state, b.hosts.err = "connecting", ""
	b.emit(EventHostState, b.hostSnapshot())
	ctx, cancel := context.WithTimeout(context.Background(), remoteConnectTimeout)
	defer cancel()
	c, err := remote.Dial(ctx, h)
	if err != nil {
		b.hosts.state, b.hosts.err = "disconnected", err.Error()
		b.emit(EventHostState, b.hostSnapshot())
		return nil, fmt.Errorf("gagal menyambung ke %s: %w", h.Name, err)
	}
	return c, nil
}

// watchClient memantau putusnya koneksi remote (mis. jaringan hilang saat idle).
// Dipanggil dari connect() dengan b.mu terkunci.
func (b *Bridge) watchClient(c *ipc.Client) {
	gen := b.hosts.gen
	remoteActive := b.hosts.active != ""
	if remoteActive {
		re := b.hosts.wasDown
		b.hosts.wasDown = false
		b.hosts.state, b.hosts.err = "connected", ""
		st := b.hostSnapshot()
		st.Reconnected = re
		b.emit(EventHostState, st)
	} else {
		b.hosts.state, b.hosts.err = "connected", ""
	}
	go func() {
		<-c.Done()
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.hosts.gen != gen {
			return
		}
		if b.client == c {
			if b.unsub != nil {
				b.unsub()
				b.unsub = nil
			}
			b.client = nil
		}
		if b.hosts.active == "" {
			return
		}
		b.hosts.wasDown = true
		b.hosts.state, b.hosts.err = "disconnected", "koneksi terputus"
		b.emit(EventHostState, b.hostSnapshot())
		if !b.hosts.looping {
			b.hosts.looping = true
			go b.reconnectLoop(gen)
		}
	}()
}

func (b *Bridge) reconnectLoop(gen int) {
	delay := reconnectMin
	for {
		time.Sleep(delay)
		b.mu.Lock()
		if b.hosts.gen != gen || b.hosts.active == "" {
			b.hosts.looping = false
			b.mu.Unlock()
			return
		}
		if b.client != nil { // sudah tersambung lewat panggilan lain
			b.hosts.looping = false
			b.mu.Unlock()
			return
		}
		_, err := b.connect()
		if err == nil {
			b.hosts.looping = false
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		if delay *= 2; delay > reconnectMax {
			delay = reconnectMax
		}
	}
}

// ---- API untuk frontend ----

// HostList mengembalikan semua host tersimpan.
func (b *Bridge) HostList() ([]remote.Host, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, err := b.hostStore()
	if err != nil {
		return nil, err
	}
	return s.List()
}

// HostStatus mengembalikan host aktif dan status koneksi.
func (b *Bridge) HostStatus() HostState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hostSnapshot()
}

// HostConnect berpindah ke host (kosong atau "local" = mesin ini) dan menyambung
// secara eager; gagal => tetap di host sebelumnya.
func (b *Bridge) HostConnect(name string) (HostState, error) {
	if name == "local" {
		name = ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if name != "" {
		s, err := b.hostStore()
		if err != nil {
			return b.hostSnapshot(), err
		}
		if _, err := s.Get(name); err != nil {
			return b.hostSnapshot(), err
		}
	}
	if name == b.hosts.active && b.client != nil {
		return b.hostSnapshot(), nil
	}

	prev := b.hosts.active
	b.closeClientLocked()
	b.hosts.active = name
	b.hosts.wasDown = false
	if _, err := b.connect(); err != nil {
		b.hosts.active = prev
		b.hosts.gen++
		b.hosts.wasDown = false
		// Pulihkan koneksi ke host sebelumnya (best effort, tanpa menimpa galat).
		_, _ = b.connect()
		return b.hostSnapshot(), err
	}
	st := b.hostSnapshot()
	b.emit(EventHostChanged, st)
	return st, nil
}

// closeClientLocked menutup client aktif dan membatalkan watcher/loop lama.
func (b *Bridge) closeClientLocked() {
	b.hosts.gen++
	if b.unsub != nil {
		b.unsub()
		b.unsub = nil
	}
	if b.client != nil {
		_ = b.client.Close()
		b.client = nil
	}
	b.hosts.looping = false
}

// HostInstall memasang daemon di server (probe OS, unggah biner, verifikasi) lalu
// menyimpan host. Progres dikirim lewat event "host:install".
func (b *Bridge) HostInstall(h remote.Host, force bool) (remote.Host, error) {
	if err := h.Validate(); err != nil {
		return h, err
	}
	b.mu.Lock()
	s, err := b.hostStore()
	b.mu.Unlock()
	if err != nil {
		return h, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, _, err := remote.Install(ctx, h, remote.InstallOptions{Force: force}, func(line string) {
		b.emit(EventHostInstall, map[string]any{"name": h.Name, "line": line})
	})
	if err != nil {
		return h, err
	}
	if err := s.Put(out); err != nil {
		return out, err
	}
	return out, nil
}

// HostSave menyimpan host tanpa memasang apa pun (mis. server yang sudah terpasang).
func (b *Bridge) HostSave(h remote.Host) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, err := b.hostStore()
	if err != nil {
		return err
	}
	return s.Put(h)
}

// HostRemove menghapus host dari daftar; ditolak bila sedang aktif.
func (b *Bridge) HostRemove(name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if name == b.hosts.active && name != "" {
		return fmt.Errorf("host %q sedang aktif; pindah ke Local dulu", name)
	}
	s, err := b.hostStore()
	if err != nil {
		return err
	}
	return s.Remove(name)
}

// HostTest menguji SSH + daemon pada host dan mengembalikan info daemon.
func (b *Bridge) HostTest(name string) (map[string]any, error) {
	b.mu.Lock()
	s, err := b.hostStore()
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	h, err := s.Get(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteConnectTimeout)
	defer cancel()
	return remote.Test(ctx, h)
}

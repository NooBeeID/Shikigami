package dbclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// IdleTimeout: driver (pool koneksi) yang tidak dipakai selama ini ditutup.
const IdleTimeout = 5 * time.Minute

type entry struct {
	drv  Driver
	fp   string
	last time.Time
	busy int
}

// Manager mengelola driver per koneksi (pool dibuat malas, ditutup saat koneksi
// dihapus/diubah atau idle) dan query yang sedang berjalan.
type Manager struct {
	store *Store
	hist  *History

	mu      sync.Mutex
	drivers map[string]*entry
	running map[string]context.CancelFunc
	stop    chan struct{}
	once    sync.Once
}

// NewManager membuat manager dan memulai penutup idle.
func NewManager(store *Store, hist *History) *Manager {
	m := &Manager{store: store, hist: hist, drivers: map[string]*entry{}, running: map[string]context.CancelFunc{}, stop: make(chan struct{})}
	go m.reaper()
	return m
}

func (m *Manager) reaper() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			m.mu.Lock()
			for id, e := range m.drivers {
				if e.busy == 0 && time.Since(e.last) > IdleTimeout {
					delete(m.drivers, id)
					go e.drv.Close()
				}
			}
			m.mu.Unlock()
		}
	}
}

// Close menutup semua driver.
func (m *Manager) Close() {
	m.once.Do(func() { close(m.stop) })
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.drivers {
		delete(m.drivers, id)
		e.drv.Close()
	}
}

func fingerprint(c Connection) string {
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func newDriver(c Connection) (Driver, error) {
	f, ok := factories[c.Kind]
	if !ok {
		return nil, fmt.Errorf("jenis %q belum didukung build ini", c.Kind)
	}
	d, err := f(c)
	if err != nil {
		return nil, scrubErr(err, c)
	}
	return d, nil
}

// acquire memberi driver koneksi tersimpan; release wajib dipanggil.
func (m *Manager) acquire(id string) (Driver, Connection, func(), error) {
	c, err := m.store.Get(id)
	if err != nil {
		return nil, c, nil, err
	}
	fp := fingerprint(c)
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.drivers[id]
	if e != nil && e.fp != fp {
		delete(m.drivers, id)
		go e.drv.Close()
		e = nil
	}
	if e == nil {
		d, err := newDriver(c)
		if err != nil {
			return nil, c, nil, err
		}
		e = &entry{drv: d, fp: fp}
		m.drivers[id] = e
	}
	e.busy++
	e.last = time.Now()
	return e.drv, c, func() {
		m.mu.Lock()
		e.busy--
		e.last = time.Now()
		m.mu.Unlock()
	}, nil
}

// Forget menutup driver koneksi (setelah dihapus/diubah).
func (m *Manager) Forget(id string) {
	m.mu.Lock()
	e := m.drivers[id]
	delete(m.drivers, id)
	m.mu.Unlock()
	if e != nil {
		go e.drv.Close()
	}
	if m.hist != nil {
		_ = m.hist.Clear(id)
	}
}

// TestResult adalah hasil uji koneksi; kegagalan bukan galat IPC melainkan OK=false.
type TestResult struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	Info      string `json:"info,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
}

// Test menguji koneksi dari masukan (tanpa menyimpan). Bila ID diisi, password/URI
// kosong memakai yang tersimpan.
func (m *Manager) Test(ctx context.Context, in Input) TestResult {
	c := in.Connection
	if in.ID != "" && in.Name == "" && in.Kind == "" {
		// Hanya id: uji koneksi tersimpan apa adanya.
		old, err := m.store.Get(in.ID)
		if err != nil {
			return TestResult{Message: err.Error()}
		}
		c = old
		in = Input{Connection: old}
	} else if in.ID != "" {
		if old, err := m.store.Get(in.ID); err == nil {
			if c.Password == "" && !in.ClearPassword {
				c.Password = old.Password
			}
			if c.URI == "" && !in.ClearURI {
				c.URI = old.URI
			}
		}
	}
	if in.ClearPassword {
		c.Password = ""
	}
	if in.ClearURI {
		c.URI = ""
	}
	c, err := Normalize(c)
	if err != nil {
		return TestResult{Message: err.Error()}
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	d, err := newDriver(c)
	if err != nil {
		return TestResult{Message: err.Error()}
	}
	defer d.Close()
	info, err := d.Ping(ctx)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return TestResult{Message: m.explain(ctx, c, err, 15), LatencyMs: lat}
	}
	return TestResult{OK: true, Message: "Koneksi berhasil", Info: info, LatencyMs: lat}
}

// explain menerjemahkan galat driver menjadi pesan jelas tanpa rahasia.
func (m *Manager) explain(ctx context.Context, c Connection, err error, timeoutSec int) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("melewati batas waktu %d detik", timeoutSec)
	case errors.Is(ctx.Err(), context.Canceled):
		return "dibatalkan"
	}
	return Scrub(err.Error(), c)
}

// Browse menjelajah objek pada koneksi tersimpan.
func (m *Manager) Browse(ctx context.Context, id string, req BrowseReq) (*BrowseResult, error) {
	d, c, release, err := m.acquire(id)
	if err != nil {
		return nil, err
	}
	defer release()
	ts := c.timeoutSec()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(ts)*time.Second)
	defer cancel()
	res, err := d.Browse(ctx, req)
	if err != nil {
		return nil, errors.New(m.explain(ctx, c, err, ts))
	}
	if res.Items == nil {
		res.Items = []Item{}
	}
	return res, nil
}

// Query menjalankan query dengan guard; QueryID memungkinkan Cancel.
func (m *Manager) Query(ctx context.Context, req QueryReq) (*Result, error) {
	d, c, release, err := m.acquire(req.ConnectionID)
	if err != nil {
		return nil, err
	}
	defer release()

	req.readOnly = !c.AllowWrite
	ts := c.timeoutSec()
	req.timeout = time.Duration(ts) * time.Second
	limit := c.rowLimit()
	if req.Limit > 0 {
		limit = req.Limit
		if limit > MaxRowLimit {
			limit = MaxRowLimit
		}
	}
	if c.Kind == KindPostgres || c.Kind == KindMySQL {
		text, err := PrepareSQL(c.Kind, req.Text, req.readOnly)
		if err != nil {
			return nil, err
		}
		req.Text = text
	}

	qctx, cancel := context.WithTimeout(ctx, req.timeout)
	defer cancel()
	if req.QueryID != "" {
		m.mu.Lock()
		m.running[req.QueryID] = cancel
		m.mu.Unlock()
		defer func() {
			m.mu.Lock()
			delete(m.running, req.QueryID)
			m.mu.Unlock()
		}()
	}

	start := time.Now()
	res, err := d.Query(qctx, req, limit)
	dur := time.Since(start)
	if m.hist != nil {
		_ = m.hist.Add(c.ID, HistoryEntry{Text: historyText(req), OK: err == nil, DurationMs: dur.Milliseconds(), Database: req.Database})
	}
	if err != nil {
		if errors.Is(qctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("query melewati batas waktu %d detik dan dibatalkan di server", ts)
		}
		if errors.Is(qctx.Err(), context.Canceled) {
			return nil, errors.New("query dibatalkan")
		}
		return nil, errors.New(Scrub(err.Error(), c))
	}
	res.DurationMs = dur.Milliseconds()
	return res, nil
}

func historyText(req QueryReq) string {
	if req.Mongo != nil {
		b, _ := json.Marshal(req.Mongo)
		return string(b)
	}
	return strings.TrimSpace(req.Text)
}

// Cancel membatalkan query yang sedang berjalan; mengembalikan apakah ditemukan.
func (m *Manager) Cancel(queryID string) bool {
	m.mu.Lock()
	cancel := m.running[queryID]
	m.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

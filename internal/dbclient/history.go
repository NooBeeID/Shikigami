package dbclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxHistory adalah jumlah entri riwayat per koneksi.
const MaxHistory = 100

// HistoryEntry adalah satu entri riwayat query.
type HistoryEntry struct {
	At         int64  `json:"at"` // unix milidetik
	Text       string `json:"text"`
	OK         bool   `json:"ok"`
	DurationMs int64  `json:"durationMs"`
	Database   string `json:"database,omitempty"`
}

type historyFile struct {
	Version int                       `json:"version"`
	Items   map[string][]HistoryEntry `json:"items"`
}

// History menyimpan riwayat query per koneksi (dbhistory.json, 0600).
type History struct {
	mu   sync.Mutex
	path string
}

// HistoryPath mengembalikan lokasi dbhistory.json.
func HistoryPath(dataDir string) string { return filepath.Join(dataDir, "dbhistory.json") }

// OpenHistory membuat History tanpa I/O.
func OpenHistory(path string) *History { return &History{path: path} }

func (h *History) load() historyFile {
	f := historyFile{Version: 1, Items: map[string][]HistoryEntry{}}
	raw, err := os.ReadFile(h.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return f
	}
	if err == nil && len(bytes.TrimSpace(raw)) > 0 {
		var g historyFile
		if json.Unmarshal(raw, &g) == nil && g.Items != nil {
			f = g
		}
	}
	return f
}

func (h *History) save(f historyFile) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return atomicWrite(h.path, ".dbhist-", data)
}

// Add menambah entri (terbaru di depan); entri beruntun yang sama digabung.
func (h *History) Add(connID string, e HistoryEntry) error {
	if e.At == 0 {
		e.At = time.Now().UnixMilli()
	}
	if len(e.Text) > 8<<10 {
		e.Text = e.Text[:8<<10]
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.load()
	l := f.Items[connID]
	if len(l) > 0 && l[0].Text == e.Text && l[0].Database == e.Database {
		l = l[1:]
	}
	l = append([]HistoryEntry{e}, l...)
	if len(l) > MaxHistory {
		l = l[:MaxHistory]
	}
	f.Items[connID] = l
	return h.save(f)
}

// List mengembalikan riwayat satu koneksi (terbaru dulu).
func (h *History) List(connID string) []HistoryEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.load().Items[connID]
	if l == nil {
		return []HistoryEntry{}
	}
	return l
}

// Clear menghapus riwayat satu koneksi.
func (h *History) Clear(connID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.load()
	if _, ok := f.Items[connID]; !ok {
		return nil
	}
	delete(f.Items, connID)
	return h.save(f)
}

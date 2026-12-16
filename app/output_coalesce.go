package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

const (
	outputTopicPrefix = "session.output."
	// coalesceInterval adalah jendela penggabungan output per sesi sebelum dikirim ke webview.
	coalesceInterval = 16 * time.Millisecond
	// maxPendingOutput membatasi byte output yang menunggu per sesi. Program TUI yang
	// menggambar ulang layar penuh bisa menyemburkan jutaan byte per detik; bila webview
	// tak sanggup mengejar, hanya ekor terbaru yang dipertahankan (layar berikutnya
	// menimpa sisanya) alih-alih menumpuk di memori tanpa batas.
	maxPendingOutput = 4 << 20
)

type outputChunk struct {
	data   []byte
	offset uint64
}

// outputCoalescer menggabungkan event session.output.* berturut-turut milik satu
// sesi menjadi satu event per jendela waktu, sehingga biaya EventsEmit (JSON + IPC
// webview) tidak sebanding dengan jumlah chunk PTY. Urutan terhadap event lain
// (mis. session.exit) tetap terjaga: sebelum event non-output dikirim, semua output
// yang menunggu dikirim dulu.
type outputCoalescer struct {
	emit func(name string, data ...any)

	mu      sync.Mutex
	pending map[string]*outputChunk
	order   []string
	timer   *time.Timer

	flushMu sync.Mutex // menjaga urutan emit; tidak pernah diambil oleh jalur output
}

func newOutputCoalescer(emit func(name string, data ...any)) *outputCoalescer {
	return &outputCoalescer{emit: emit, pending: map[string]*outputChunk{}}
}

// relay dipanggil dari goroutine dispatch client untuk setiap event daemon.
func (c *outputCoalescer) relay(topic string, payload json.RawMessage) {
	if strings.HasPrefix(topic, outputTopicPrefix) {
		var p struct {
			Data   string `json:"data"`
			Offset uint64 `json:"offset"`
		}
		if json.Unmarshal(payload, &p) == nil {
			if raw, err := base64.StdEncoding.DecodeString(p.Data); err == nil {
				c.add(topic, raw, p.Offset)
				return
			}
		}
	}
	// Event lain: kosongkan output yang menunggu lebih dulu agar urutan terjaga.
	c.flushMu.Lock()
	defer c.flushMu.Unlock()
	c.emitPending()
	c.emit("daemon:event", map[string]any{"topic": topic, "payload": payload})
}

func (c *outputCoalescer) add(topic string, raw []byte, offset uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.pending[topic]
	if ch == nil {
		ch = &outputChunk{}
		c.pending[topic] = ch
		c.order = append(c.order, topic)
	}
	ch.data = append(ch.data, raw...)
	if over := len(ch.data) - maxPendingOutput; over > 0 {
		ch.data = append(ch.data[:0], ch.data[over:]...)
	}
	ch.offset = offset
	if c.timer == nil {
		c.timer = time.AfterFunc(coalesceInterval, c.flush)
	}
}

func (c *outputCoalescer) flush() {
	c.flushMu.Lock()
	defer c.flushMu.Unlock()
	c.emitPending()
}

// emitPending harus dipanggil dengan flushMu terpegang.
func (c *outputCoalescer) emitPending() {
	c.mu.Lock()
	pending, order := c.pending, c.order
	c.pending, c.order, c.timer = map[string]*outputChunk{}, nil, nil
	c.mu.Unlock()
	for _, topic := range order {
		ch := pending[topic]
		if ch == nil || len(ch.data) == 0 {
			continue
		}
		payload, err := json.Marshal(map[string]any{
			"data":   base64.StdEncoding.EncodeToString(ch.data),
			"offset": ch.offset,
		})
		if err != nil {
			continue
		}
		c.emit("daemon:event", map[string]any{"topic": topic, "payload": json.RawMessage(payload)})
	}
}

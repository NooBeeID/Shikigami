package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"sync"
	"time"
)

// lockedAppend melindungi append dari dua goroutine pembaca (stdout/stderr).
type lockedAppend struct{ mu sync.Mutex }

func (l *lockedAppend) add(dst []string, s string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append(dst, s)
}

// Publisher dipenuhi *ipc.Server.
type Publisher interface {
	Publish(topic string, payload any)
}

const (
	// MaxStreams membatasi stream log aktif bersamaan.
	MaxStreams = 16
	// StreamIdleTimeout: stream dihentikan bila tak ada keepalive/stop selama ini
	// (pengaman bila UI hilang tanpa memutus koneksi).
	StreamIdleTimeout = 3 * time.Minute

	flushInterval = 100 * time.Millisecond
	flushLines    = 200
)

// LogTopic adalah topik event untuk satu stream.
func LogTopic(streamID string) string { return "docker.log." + streamID }

// LogEvent adalah payload event stream log. Lines berisi baris baru; End menandai
// stream selesai (Err terisi bila berakhir karena galat).
type LogEvent struct {
	Lines []string `json:"lines,omitempty"`
	End   bool     `json:"end,omitempty"`
	Err   *Error   `json:"error,omitempty"`
}

var streamIDPattern = regexp.MustCompile(`^[a-z0-9]{6,32}$`)

type logStream struct {
	cancel context.CancelFunc
	idle   *time.Timer
}

// Streams mengelola stream `docker logs -f`.
type Streams struct {
	svc *Service
	pub Publisher

	mu      sync.Mutex
	streams map[string]*logStream
}

// NewStreams membuat pengelola stream.
func NewStreams(svc *Service, pub Publisher) *Streams {
	return &Streams{svc: svc, pub: pub, streams: map[string]*logStream{}}
}

// NewStreamID membuat id acak untuk stream (bantu uji/klien).
func NewStreamID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Active mengembalikan jumlah stream aktif.
func (m *Streams) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.streams)
}

// Start memulai stream. streamID dipilih klien (agar bisa berlangganan topik lebih dulu).
// Stream berhenti saat Stop dipanggil, ctx (koneksi pemanggil) berakhir, idle terlalu lama,
// atau proses docker selesai.
func (m *Streams) Start(ctx context.Context, streamID, ref string, tail int) error {
	if !streamIDPattern.MatchString(streamID) {
		return &Error{CodeInvalid, "streamId tidak valid."}
	}
	if err := ValidateRef(ref); err != nil {
		return err
	}
	sctx, cancel := context.WithCancel(context.Background())
	st := &logStream{cancel: cancel}
	m.mu.Lock()
	if _, dup := m.streams[streamID]; dup {
		m.mu.Unlock()
		cancel()
		return &Error{CodeInvalid, "streamId sudah dipakai."}
	}
	if len(m.streams) >= MaxStreams {
		m.mu.Unlock()
		cancel()
		return &Error{CodeTooManyLogs, "Terlalu banyak stream log aktif. Tutup sebagian lalu coba lagi."}
	}
	st.idle = time.AfterFunc(StreamIdleTimeout, cancel)
	m.streams[streamID] = st
	m.mu.Unlock()

	stopLink := context.AfterFunc(ctx, cancel)
	go func() {
		defer func() {
			stopLink()
			st.idle.Stop()
			cancel()
			m.mu.Lock()
			delete(m.streams, streamID)
			m.mu.Unlock()
		}()
		m.pump(sctx, streamID, ref, tail)
	}()
	return nil
}

func (m *Streams) pump(ctx context.Context, streamID, ref string, tail int) {
	topic := LogTopic(streamID)
	lines := make(chan string, 1024)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var batch []string
		flush := func() {
			if len(batch) > 0 {
				m.pub.Publish(topic, LogEvent{Lines: batch})
				batch = nil
			}
		}
		tick := time.NewTicker(flushInterval)
		defer tick.Stop()
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					flush()
					return
				}
				batch = append(batch, l)
				if len(batch) >= flushLines {
					flush()
				}
			case <-tick.C:
				flush()
			}
		}
	}()
	err := m.svc.run.Stream(ctx, logArgs(ref, tail, true), func(l string) {
		select {
		case lines <- l:
		case <-ctx.Done():
		}
	})
	close(lines)
	<-done
	ev := LogEvent{End: true}
	if err != nil && ctx.Err() == nil {
		if e, ok := AsError(classify(err)); ok {
			ev.Err = e
		}
	}
	m.pub.Publish(topic, ev)
}

// Touch memperpanjang umur stream (keepalive). Mengembalikan false bila tidak ada.
func (m *Streams) Touch(streamID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.streams[streamID]
	if ok {
		st.idle.Reset(StreamIdleTimeout)
	}
	return ok
}

// Stop menghentikan stream; aman dipanggil untuk id yang sudah selesai.
func (m *Streams) Stop(streamID string) {
	m.mu.Lock()
	st := m.streams[streamID]
	m.mu.Unlock()
	if st != nil {
		st.cancel()
	}
}

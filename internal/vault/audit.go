package vault

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const auditMaxBytes = 1 << 20

// AuditEvent TIDAK PERNAH memuat nilai secret.
type AuditEvent struct {
	TS     time.Time `json:"ts"`
	Entry  string    `json:"entry"`
	Actor  string    `json:"actor"`  // "user" | "agent:<sessionId>"
	Action string    `json:"action"` // create|update|delete|get|run|list
	Result string    `json:"result"` // ok|denied|error
}

type auditLog struct {
	mu  sync.Mutex
	dir string
}

func (a *auditLog) path(ws string) string { return filepath.Join(a.dir, ws+".audit.jsonl") }

func (a *auditLog) add(ws string, ev AuditEvent) {
	if !validWorkspaceID(ws) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.path(ws)
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return
	}
	if st, err := os.Stat(p); err == nil && st.Size() > auditMaxBytes {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(ev)
	_, _ = f.Write(append(b, '\n'))
}

func (a *auditLog) tail(ws string, n int) []AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []AuditEvent{}
	if !validWorkspaceID(ws) {
		return out
	}
	f, err := os.Open(a.path(ws))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var ev AuditEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil {
			out = append(out, ev)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

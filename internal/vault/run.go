package vault

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/NooBeeID/shikigami/internal/platform"
)

const (
	defaultRunTimeout = 60 * time.Second
	maxRunTimeout     = 5 * time.Minute
	maxCapture        = 1 << 20  // tangkap maks 1MB sebelum scrub
	maxOutput         = 64 << 10 // kembalikan maks 64KB setelah scrub
)

// RunRequest: Env memetakan NAMA_ENV -> "entry[.field]".
type RunRequest struct {
	Command string
	Env     map[string]string
	Cwd     string
	Timeout time.Duration
}

// RunResult: Output sudah di-scrub (stdout+stderr digabung).
type RunResult struct {
	ExitCode  int    `json:"exitCode"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated,omitempty"`
	TimedOut  bool   `json:"timedOut,omitempty"`
}

type capBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (c *capBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := maxCapture - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
		} else {
			c.b.Write(p)
		}
	}
	return len(p), nil // selalu "sukses" agar proses anak tidak macet
}

func splitRef(ref string) (name, field string) {
	ref = strings.TrimSpace(ref)
	if i := strings.LastIndex(ref, "."); i > 0 {
		// "entry.field" hanya bila bagian depan adalah entry yang valid; Run
		// mencoba nama utuh dulu, lalu pemisahan ini.
		return ref[:i], ref[i+1:]
	}
	return ref, ""
}

// Run menjalankan command dengan secret sebagai env (hanya di proses anak) lalu
// men-scrub output. Nilai tidak pernah ada di argumen/command yang diaudit.
func (m *Manager) Run(ctx context.Context, ws, sessionID string, req RunRequest) (RunResult, error) {
	actor := "agent:" + sessionID
	if strings.TrimSpace(req.Command) == "" {
		return RunResult{}, fmt.Errorf("%w: command wajib diisi", ErrInvalid)
	}
	records, err := m.store.List(ws)
	if err != nil {
		return RunResult{}, err
	}
	byName := map[string]record{}
	for _, r := range records {
		byName[r.Name] = r
	}
	env := os.Environ()
	secrets := map[string]string{}
	var used []record
	for _, k := range sortedKeys(req.Env) {
		if !envNameRe.MatchString(k) {
			return RunResult{}, fmt.Errorf("%w: nama env %q tidak valid", ErrInvalid, k)
		}
		ref := NormalizeName(req.Env[k])
		r, field, ok := resolveRef(byName, ref)
		if !ok {
			m.audit.add(ws, AuditEvent{TS: now(), Entry: ref, Actor: actor, Action: "run", Result: "error"})
			return RunResult{}, unknownRef(ref)
		}
		v, err := m.store.reveal(ws, r, field)
		if err != nil {
			m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: actor, Action: "run", Result: "error"})
			return RunResult{}, err
		}
		env = append(env, k+"="+v)
		secrets[scrubLabel(r, field)] = v
		used = append(used, r)
	}
	// Scrub juga semua field entry yang dipakai (bukan hanya yang di-env).
	for _, r := range used {
		for f := range r.Fields {
			if v, err := m.store.reveal(ws, r, f); err == nil {
				secrets[scrubLabel(r, f)] = v
			}
		}
	}
	asked := map[string]bool{}
	for _, r := range used {
		if r.ConfirmRun && !asked[r.ID] {
			asked[r.ID] = true
			if err := m.Approver.Request(ctx, ApprovalRequest{WorkspaceID: ws, Entry: r.Name, Action: "run", SessionID: sessionID}); err != nil {
				m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: actor, Action: "run", Result: "denied"})
				return RunResult{}, err
			}
		}
	}
	scr := NewScrubber(secrets)
	res, runErr := execShell(ctx, req, env)
	res.Output = scr.Scrub(res.Output)
	if len(res.Output) > maxOutput {
		res.Output, res.Truncated = res.Output[:maxOutput], true
	}
	for _, r := range dedupe(used) {
		result := "ok"
		if runErr != nil {
			result = "error"
		}
		m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: actor, Action: "run", Result: result})
	}
	if len(used) == 0 {
		m.audit.add(ws, AuditEvent{TS: now(), Entry: "-", Actor: actor, Action: "run", Result: "ok"})
	}
	if runErr != nil {
		return res, errors.New(scr.Scrub(runErr.Error()))
	}
	return res, nil
}

func dedupe(rs []record) []record {
	seen := map[string]bool{}
	out := rs[:0:0]
	for _, r := range rs {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
		}
	}
	return out
}

// scrubLabel: label tampil di <<vault:LABEL>>.
func scrubLabel(r record, field string) string {
	if field == "" || field == DefaultField {
		return r.Name
	}
	return r.Name + "." + field
}

func resolveRef(byName map[string]record, ref string) (record, string, bool) {
	if r, ok := byName[ref]; ok {
		return r, "", true
	}
	name, field := splitRef(ref)
	if r, ok := byName[name]; ok && field != "" {
		return r, field, true
	}
	return record{}, "", false
}

func shellInvocation(command string) (string, []string) {
	if runtime.GOOS == "windows" {
		sh := platform.DefaultShell()
		switch strings.ToLower(baseName(sh)) {
		case "pwsh.exe", "powershell.exe":
			return sh, []string{"-NoProfile", "-NonInteractive", "-Command", command}
		}
		return sh, []string{"/d", "/s", "/c", command}
	}
	return "/bin/sh", []string{"-c", command}
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func execShell(ctx context.Context, req RunRequest, env []string) (RunResult, error) {
	to := req.Timeout
	if to <= 0 {
		to = defaultRunTimeout
	}
	if to > maxRunTimeout {
		to = maxRunTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	bin, args := shellInvocation(req.Command)
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = env
	cmd.Dir = req.Cwd
	cmd.WaitDelay = 2 * time.Second
	platform.HideWindow(cmd)
	var out capBuf
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	res := RunResult{Output: strings.ToValidUTF8(out.b.String(), "")}
	if cctx.Err() == context.DeadlineExceeded {
		res.TimedOut, res.ExitCode = true, -1
		return res, nil
	}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
	default:
		return res, fmt.Errorf("gagal menjalankan perintah: %v", err)
	}
	return res, nil
}

func now() time.Time { return time.Now().UTC() }

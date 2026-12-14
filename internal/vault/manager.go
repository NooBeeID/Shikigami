package vault

import (
	"context"
	"fmt"
)

// Manager adalah fasad vault: store terenkripsi + audit + persetujuan + runner.
type Manager struct {
	store    *Store
	audit    *auditLog
	Approver *Approver
	sealer   Sealer
}

// NewManager membuat Manager. publish dipakai Approver (boleh nil).
func NewManager(dataDir string, sealer Sealer, publish func(string, any)) *Manager {
	st := NewStore(dataDir, sealer)
	return &Manager{store: st, audit: &auditLog{dir: st.dir}, Approver: NewApprover(publish), sealer: sealer}
}

// Status menjelaskan mekanisme enkripsi untuk UI.
type Status struct {
	Name       string   `json:"name"`     // tampilan tematik
	Subtitle   string   `json:"subtitle"` // "Vault"
	Aliases    []string `json:"aliases"`
	Encryption string   `json:"encryption"`
	Strong     bool     `json:"strong"`
}

func (m *Manager) Status() Status {
	return Status{Name: DisplayName, Subtitle: Subtitle, Aliases: Aliases, Encryption: m.sealer.Name(), Strong: m.sealer.Strong()}
}

// List mengembalikan entry tanpa nilai (untuk UI).
func (m *Manager) List(ws string) ([]View, error) {
	l, err := m.store.List(ws)
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(l))
	for _, r := range l {
		out = append(out, r.view())
	}
	return out, nil
}

// ListForAgent mengembalikan nama+deskripsi+field (tanpa nilai).
func (m *Manager) ListForAgent(ws, actor string) ([]AgentEntry, error) {
	l, err := m.store.List(ws)
	if err != nil {
		return nil, err
	}
	out := make([]AgentEntry, 0, len(l))
	for _, r := range l {
		out = append(out, r.agentEntry())
	}
	m.audit.add(ws, AuditEvent{TS: now(), Entry: "*", Actor: actor, Action: "list", Result: "ok"})
	return out, nil
}

// PromptEntries seperti ListForAgent tetapi tanpa audit (dipakai saat launch sesi).
func (m *Manager) PromptEntries(ws string) ([]AgentEntry, error) {
	l, err := m.store.List(ws)
	if err != nil {
		return nil, err
	}
	out := make([]AgentEntry, 0, len(l))
	for _, r := range l {
		out = append(out, r.agentEntry())
	}
	return out, nil
}

// Upsert membuat/mengubah entry; actor "user".
func (m *Manager) Upsert(ws string, in Input) (View, error) {
	r, created, err := m.store.Upsert(ws, in)
	act := "update"
	if created {
		act = "create"
	}
	name := NormalizeName(in.Name)
	if err != nil {
		m.audit.add(ws, AuditEvent{TS: now(), Entry: name, Actor: "user", Action: act, Result: "error"})
		return View{}, err
	}
	m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: "user", Action: act, Result: "ok"})
	return r.view(), nil
}

// Delete menghapus entry.
func (m *Manager) Delete(ws, id string) error {
	r, err := m.store.Delete(ws, id)
	res, name := "ok", r.Name
	if err != nil {
		res, name = "error", id
	}
	m.audit.add(ws, AuditEvent{TS: now(), Entry: name, Actor: "user", Action: "delete", Result: res})
	return err
}

// Audit mengembalikan n kejadian terakhir.
func (m *Manager) Audit(ws string, n int) []AuditEvent {
	if n <= 0 || n > 500 {
		n = 100
	}
	return m.audit.tail(ws, n)
}

// DeleteWorkspace menghapus vault + audit sebuah workspace.
func (m *Manager) DeleteWorkspace(ws string) error { return m.store.DeleteWorkspace(ws) }

// Get mengembalikan nilai mentah untuk agent. Bila entry RequireConfirm, menunggu
// persetujuan user. Selalu diaudit (tanpa nilai).
func (m *Manager) Get(ctx context.Context, ws, sessionID, name, field string) (string, error) {
	actor := "agent:" + sessionID
	r, err := m.store.Find(ws, name)
	if err != nil {
		m.audit.add(ws, AuditEvent{TS: now(), Entry: NormalizeName(name), Actor: actor, Action: "get", Result: "error"})
		return "", err
	}
	if r.RequireConfirm {
		if err := m.Approver.Request(ctx, ApprovalRequest{WorkspaceID: ws, Entry: r.Name, Action: "get", SessionID: sessionID}); err != nil {
			m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: actor, Action: "get", Result: "denied"})
			return "", err
		}
	}
	v, err := m.store.reveal(ws, r, field)
	res := "ok"
	if err != nil {
		res = "error"
	}
	m.audit.add(ws, AuditEvent{TS: now(), Entry: r.Name, Actor: actor, Action: "get", Result: res})
	return v, err
}

// ErrUnknownEntry dipakai Run untuk rujukan env yang tak dikenal.
func unknownRef(ref string) error { return fmt.Errorf("%w: %s", ErrNotFound, ref) }

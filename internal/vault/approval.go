package vault

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ApprovalRequest adalah permintaan persetujuan akses dari agent.
type ApprovalRequest struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Entry       string    `json:"entry"`
	Action      string    `json:"action"` // get | run
	SessionID   string    `json:"sessionId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type pendingApproval struct {
	req  ApprovalRequest
	done chan bool
}

// Approver meminta persetujuan user (lewat UI) per akses. Tanpa respons dalam
// Timeout, akses ditolak.
type Approver struct {
	mu      sync.Mutex
	pending map[string]*pendingApproval
	publish func(topic string, payload any)
	Timeout time.Duration
}

// NewApprover: publish boleh nil (tanpa UI = selalu timeout/tolak).
func NewApprover(publish func(topic string, payload any)) *Approver {
	return &Approver{pending: map[string]*pendingApproval{}, publish: publish, Timeout: 90 * time.Second}
}

// Request memblokir sampai user menjawab, ctx batal, atau timeout.
func (a *Approver) Request(ctx context.Context, req ApprovalRequest) error {
	req.ID, req.CreatedAt = newID(), time.Now().UTC()
	p := &pendingApproval{req: req, done: make(chan bool, 1)}
	a.mu.Lock()
	a.pending[req.ID] = p
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.pending, req.ID); a.mu.Unlock() }()
	if a.publish != nil {
		a.publish("vault.approval.requested", req)
	}
	t := time.NewTimer(a.Timeout)
	defer t.Stop()
	var ok bool
	select {
	case ok = <-p.done:
	case <-t.C:
		a.resolved(req.ID, false)
		return fmt.Errorf("%w: persetujuan tidak diberikan (timeout)", ErrDenied)
	case <-ctx.Done():
		a.resolved(req.ID, false)
		return ctx.Err()
	}
	if !ok {
		return fmt.Errorf("%w: ditolak pengguna", ErrDenied)
	}
	return nil
}

func (a *Approver) resolved(id string, allow bool) {
	if a.publish != nil {
		a.publish("vault.approval.resolved", map[string]any{"id": id, "allow": allow})
	}
}

// Pending mengembalikan permintaan yang menunggu.
func (a *Approver) Pending() []ApprovalRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]ApprovalRequest, 0, len(a.pending))
	for _, p := range a.pending {
		out = append(out, p.req)
	}
	return out
}

// Respond menjawab satu permintaan.
func (a *Approver) Respond(id string, allow bool) error {
	a.mu.Lock()
	p, ok := a.pending[id]
	a.mu.Unlock()
	if !ok {
		return ErrNotFound
	}
	select {
	case p.done <- allow:
	default:
	}
	a.resolved(id, allow)
	return nil
}

package docker

import (
	"context"
	"regexp"
	"strconv"
	"sync"
	"time"
)

const (
	// QueryTimeout membatasi list/inspect/stats/logs snapshot.
	QueryTimeout = 20 * time.Second
	// ActionTimeout membatasi start/stop/restart (stop menunggu grace period container).
	ActionTimeout = 60 * time.Second
	// MaxConcurrent membatasi pemanggilan CLI non-stream yang berjalan bersamaan.
	MaxConcurrent = 4

	DefaultTail = 500
	MaxTail     = 20000
)

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// ValidateRef menolak id/nama container yang bisa dibaca sebagai flag CLI atau
// mengandung karakter di luar yang diizinkan Docker.
func ValidateRef(ref string) error {
	if !idPattern.MatchString(ref) {
		return &Error{CodeInvalid, "Id/nama container tidak valid."}
	}
	return nil
}

// Service membungkus Runner dengan validasi, batas waktu, dan klasifikasi galat.
type Service struct {
	run  Runner
	slot chan struct{}
}

// NewService membuat Service; run nil memakai CLIRunner sungguhan.
func NewService(run Runner) *Service {
	if run == nil {
		run = CLIRunner{}
	}
	return &Service{run: run, slot: make(chan struct{}, MaxConcurrent)}
}

func (s *Service) do(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return nil, classify(ctx.Err())
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := s.run.Run(cctx, args...)
	if err != nil {
		return nil, classify(err)
	}
	return out, nil
}

// List mengembalikan semua container (berjalan maupun berhenti).
func (s *Service) List(ctx context.Context) ([]Container, error) {
	out, err := s.do(ctx, QueryTimeout, "ps", "-a", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return parsePS(out)
}

// Inspect mengembalikan detail satu container.
func (s *Service) Inspect(ctx context.Context, ref string) (*Detail, error) {
	if err := ValidateRef(ref); err != nil {
		return nil, err
	}
	out, err := s.do(ctx, QueryTimeout, "inspect", "--type", "container", ref)
	if err != nil {
		return nil, err
	}
	return parseInspect(out)
}

// Stats mengambil satu cuplikan pemakaian resource (hanya bermakna untuk container berjalan).
func (s *Service) Stats(ctx context.Context, ref string) (*Stats, error) {
	if err := ValidateRef(ref); err != nil {
		return nil, err
	}
	out, err := s.do(ctx, QueryTimeout, "stats", "--no-stream", "--format", "{{json .}}", ref)
	if err != nil {
		return nil, err
	}
	return parseStats(out)
}

// Action menjalankan "start", "stop", atau "restart". Sengaja tidak ada remove/prune/exec.
func (s *Service) Action(ctx context.Context, action, ref string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return &Error{CodeInvalid, "Aksi tidak didukung: " + action}
	}
	if err := ValidateRef(ref); err != nil {
		return err
	}
	_, err := s.do(ctx, ActionTimeout, action, ref)
	return err
}

func normTail(n int) int {
	switch {
	case n <= 0:
		return DefaultTail
	case n > MaxTail:
		return MaxTail
	}
	return n
}

func logArgs(ref string, tail int, follow bool) []string {
	a := []string{"logs", "--tail", strconv.Itoa(normTail(tail)), "--timestamps"}
	if follow {
		a = append(a, "-f")
	}
	return append(a, ref)
}

// Logs mengambil N baris terakhir (stdout+stderr container, berawalan timestamp).
func (s *Service) Logs(ctx context.Context, ref string, tail int) ([]string, error) {
	if err := ValidateRef(ref); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	lines := []string{}
	var mu sync.Mutex // onLine dipanggil serentak dari goroutine stdout dan stderr
	err := s.run.Stream(cctx, logArgs(ref, tail, false), func(l string) {
		mu.Lock()
		lines = append(lines, l)
		mu.Unlock()
	})
	if err != nil {
		return nil, classify(err)
	}
	return lines, nil
}

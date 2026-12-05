package docker

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

// ErrorCode adalah kode galat terklasifikasi yang dikirim ke UI.
type ErrorCode string

const (
	CodeCLIMissing  ErrorCode = "cli_missing" // docker tidak terpasang / tidak ada di PATH
	CodeDaemonDown  ErrorCode = "daemon_down" // daemon Docker tidak berjalan / tidak terjangkau
	CodePermission  ErrorCode = "permission"  // izin ke socket/pipe Docker ditolak
	CodeNotFound    ErrorCode = "not_found"   // container tidak ada
	CodeTimeout     ErrorCode = "timeout"     // perintah melebihi batas waktu
	CodeInvalid     ErrorCode = "invalid"     // parameter tidak valid
	CodeCLI         ErrorCode = "cli_error"   // galat CLI lain
	CodeTooManyLogs ErrorCode = "too_many"    // terlalu banyak stream log aktif
)

// Error adalah galat terklasifikasi dengan pesan berbahasa Indonesia.
type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// AsError mengekstrak *Error dari err bila ada.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// runError membawa keluaran stderr CLI untuk diklasifikasi.
type runError struct {
	stderr string
	err    error
}

func (r *runError) Error() string {
	if s := strings.TrimSpace(r.stderr); s != "" {
		return s
	}
	return r.err.Error()
}
func (r *runError) Unwrap() error { return r.err }

var (
	permissionPatterns = []string{"permission denied", "access is denied", "got permission denied"}
	daemonPatterns     = []string{
		"cannot connect to the docker daemon",
		"is the docker daemon running",
		"error during connect",
		"failed to connect to the docker api",
		"error response from daemon: dial",
		"docker daemon is not running",
		"connection refused",
		"the system cannot find the file specified",
		"no such file or directory", // socket unix hilang
	}
	notFoundPatterns = []string{"no such container", "no such object", "no such file or directory in container"}
	// Baris "Error response from daemon: ..." / "Error: ..." dipakai sebagai pesan bila tak dikenali.
	firstErrLine = regexp.MustCompile(`(?im)^(?:error(?: response from daemon)?:?)\s*(.+)$`)
)

func containsAny(s string, patterns []string) bool {
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// classify mengubah galat eksekusi menjadi *Error ramah pengguna.
func classify(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := AsError(err); ok {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{CodeTimeout, "Docker tidak merespons dalam batas waktu. Coba lagi."}
	}
	if errors.Is(err, exec.ErrNotFound) {
		return &Error{CodeCLIMissing, "Docker CLI tidak ditemukan. Pasang Docker (Docker Desktop atau docker engine) dan pastikan perintah 'docker' ada di PATH."}
	}
	var re *runError
	stderr := ""
	if errors.As(err, &re) {
		stderr = re.stderr
		if errors.Is(re.err, context.DeadlineExceeded) {
			return &Error{CodeTimeout, "Docker tidak merespons dalam batas waktu. Coba lagi."}
		}
		if errors.Is(re.err, exec.ErrNotFound) {
			return &Error{CodeCLIMissing, "Docker CLI tidak ditemukan. Pasang Docker (Docker Desktop atau docker engine) dan pastikan perintah 'docker' ada di PATH."}
		}
	}
	low := strings.ToLower(stderr + " " + err.Error())
	switch {
	case containsAny(low, notFoundPatterns):
		return &Error{CodeNotFound, "Container tidak ditemukan (mungkin sudah dihapus)."}
	case containsAny(low, permissionPatterns):
		return &Error{CodePermission, "Izin ke Docker ditolak. Pastikan pengguna ini boleh mengakses Docker (di Linux tambahkan ke grup 'docker')."}
	case containsAny(low, daemonPatterns):
		return &Error{CodeDaemonDown, "Daemon Docker tidak berjalan atau tidak terjangkau. Jalankan Docker Desktop / layanan docker lalu segarkan."}
	}
	msg := strings.TrimSpace(stderr)
	if m := firstErrLine.FindStringSubmatch(msg); m != nil {
		msg = strings.TrimSpace(m[1])
	}
	if msg == "" {
		msg = err.Error()
	}
	if len(msg) > 400 {
		msg = msg[:400] + "..."
	}
	return &Error{CodeCLI, "Docker gagal: " + msg}
}

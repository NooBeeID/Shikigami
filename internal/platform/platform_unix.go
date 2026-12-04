//go:build unix

// Paket platform memuat perilaku yang berbeda antar OS: shell default,
// penghentian pohon proses, dan proses terlepas.
package platform

import (
	"os"
	"os/exec"
	"syscall"
)

// DefaultShell mengembalikan login shell pengguna ($SHELL, fallback /bin/zsh).
func DefaultShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/zsh"
}

// ShellArgs adalah argumen agar shell berjalan sebagai login shell.
func ShellArgs() []string { return []string{"-l"} }

// KillTree mengirim SIGKILL ke process group pid dan ke pid itu sendiri.
func KillTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

// Detach membuat cmd berjalan terlepas dari proses induk (setsid).
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// HideWindow tidak berpengaruh di unix (tidak ada jendela konsol).
func HideWindow(cmd *exec.Cmd) {}

// Terminate meminta proses pid berhenti baik-baik (SIGTERM).
func Terminate(pid int) {
	if pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}

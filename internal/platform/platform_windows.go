//go:build windows

// Paket platform memuat perilaku yang berbeda antar OS: shell default,
// penghentian pohon proses, dan proses terlepas.
package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
	createNoWindow        = 0x08000000
)

// DefaultShell mengembalikan shell default: pwsh, lalu powershell, lalu %COMSPEC%.
func DefaultShell() string {
	for _, n := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	if s := os.Getenv("COMSPEC"); s != "" {
		return s
	}
	return "cmd.exe"
}

// ShellArgs adalah argumen awal shell interaktif (PowerShell: tanpa banner).
func ShellArgs() []string {
	switch lowerBase(DefaultShell()) {
	case "pwsh.exe", "powershell.exe":
		return []string{"-NoLogo"}
	}
	return nil
}

// KillTree menghentikan pid beserta seluruh proses turunannya.
func KillTree(pid int) {
	if pid <= 0 {
		return
	}
	c := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = c.Run()
}

// Detach membuat cmd berjalan terlepas dari konsol induk tanpa jendela.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess,
	}
}

// HideWindow mencegah jendela konsol muncul saat cmd dijalankan dari aplikasi GUI.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// Terminate menghentikan proses pid (Windows tidak punya sinyal lunak lintas proses).
func Terminate(pid int) { KillTree(pid) }

func lowerBase(p string) string { return strings.ToLower(filepath.Base(p)) }

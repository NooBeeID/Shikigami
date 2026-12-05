//go:build windows

package sshtest

import (
	"os"
	"os/exec"
	"syscall"
)

// shellCommand meniru sshd Windows: command line mentah lewat cmd /c.
// Bila SSHTEST_WSL=<distro> diset, perintah dijalankan di distro WSL lewat sh -c
// (meniru server Linux untuk menguji jalur unix dari mesin Windows).
func shellCommand(command string) *exec.Cmd {
	if distro := os.Getenv("SSHTEST_WSL"); distro != "" {
		return exec.Command("wsl.exe", "-d", distro, "--", "sh", "-c", command)
	}
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd.exe /c " + command, HideWindow: true}
	return cmd
}

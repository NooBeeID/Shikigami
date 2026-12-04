//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// watchResize mengirim ke ch setiap kali ukuran terminal berubah (SIGWINCH).
func watchResize(ch chan os.Signal) (stop func()) {
	signal.Notify(ch, syscall.SIGWINCH)
	return func() { signal.Stop(ch) }
}

// enableOutputVT tidak diperlukan di Unix.
func enableOutputVT() (restore func()) { return func() {} }

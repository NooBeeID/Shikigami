//go:build windows

package main

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// watchResize memeriksa ukuran konsol secara berkala (Windows tidak punya
// SIGWINCH) dan mengirim ke ch saat berubah.
func watchResize(ch chan os.Signal) (stop func()) {
	done := make(chan struct{})
	go func() {
		lc, lr, _ := sessionTermSize()
		t := time.NewTicker(300 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if c, r, ok := sessionTermSize(); ok && (c != lc || r != lr) {
					lc, lr = c, r
					select {
					case ch <- os.Interrupt:
					default:
					}
				}
			}
		}
	}()
	return func() { close(done) }
}

// enableOutputVT mengaktifkan pemrosesan escape ANSI pada stdout konsol.
func enableOutputVT() (restore func()) {
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return func() {}
	}
	if windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return func() {}
	}
	return func() { _ = windows.SetConsoleMode(h, mode) }
}

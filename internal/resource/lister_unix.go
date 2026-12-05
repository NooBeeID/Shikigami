//go:build !windows

package resource

import (
	"os/exec"
	"strings"
)

// PSLister menjalankan ps dan mem-parse tabel proses. Baris tak valid dilewati.
func PSLister() ([]RawProc, error) {
	cmd := exec.Command("ps", "-axo", "pid=,ppid=,rss=,time=,etime=,command=")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var procs []RawProc
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := parsePSLine(line); ok {
			procs = append(procs, p)
		}
	}
	// ps adalah anak daemon; jangan hitung dirinya sendiri.
	if cmd.Process != nil {
		procs = dropPID(procs, cmd.Process.Pid)
	}
	return procs, nil
}

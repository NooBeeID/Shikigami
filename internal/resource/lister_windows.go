//go:build windows

package resource

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32           = windows.NewLazySystemDLL("kernel32.dll")
	procGetProcessMemInfo = modKernel32.NewProc("K32GetProcessMemoryInfo")
)

// processMemoryCounters adalah PROCESS_MEMORY_COUNTERS (psapi).
type processMemoryCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// PSLister membaca tabel proses lewat Toolhelp32 + GetProcessTimes/GetProcessMemoryInfo.
// Proses yang tidak bisa dibuka (mis. sistem) tetap dicantumkan dengan metrik nol.
func PSLister() ([]RawProc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return nil, err
	}
	now := time.Now()
	var procs []RawProc
	for {
		p := RawProc{
			PID:     int(e.ProcessID),
			PPID:    int(e.ParentProcessID),
			Command: windows.UTF16ToString(e.ExeFile[:]),
		}
		fillMetrics(&p, now)
		procs = append(procs, p)
		if err := windows.Process32Next(snap, &e); err != nil {
			break
		}
	}
	return procs, nil
}

func fillMetrics(p *RawProc, now time.Time) {
	if p.PID == 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(p.PID))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)

	var create, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &create, &exit, &kernel, &user) == nil {
		ft := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
		p.CPUSeconds = float64(ft(kernel)+ft(user)) / 1e7 // satuan 100 ns
		if el := now.Sub(time.Unix(0, create.Nanoseconds())).Seconds(); el > 0 {
			p.ElapsedSeconds = el
		}
	}
	var mc processMemoryCounters
	mc.cb = uint32(unsafe.Sizeof(mc))
	if r, _, _ := procGetProcessMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&mc)), uintptr(mc.cb)); r != 0 {
		p.RSSKB = uint64(mc.WorkingSetSize) / 1024
	}
}

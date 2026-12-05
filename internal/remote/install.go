package remote

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

// Binaries yang dipasang di server. shikigamictl dibutuhkan hook status Claude di server.
var installNames = []string{"shikigamid", "shikigamictl"}

// InstallOptions mengatur Install.
type InstallOptions struct {
	// BinDir adalah folder berisi biner untuk OS/arsitektur server (shikigamid[.exe],
	// shikigamictl[.exe]). Kosong: dicari otomatis (lihat LocateBinaries).
	BinDir string
	// Force memasang ulang walau hash biner sama.
	Force bool
}

// Info adalah hasil Probe/Install.
type Info struct {
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Version string `json:"version,omitempty"`
}

// parseUname memetakan keluaran `uname -sm` ke GOOS/GOARCH.
func parseUname(s string) (goos, goarch string, ok bool) {
	f := strings.Fields(strings.ToLower(s))
	if len(f) < 2 {
		return "", "", false
	}
	switch {
	case f[0] == "linux":
		goos = "linux"
	case f[0] == "darwin":
		goos = "darwin"
	case strings.HasPrefix(f[0], "mingw"), strings.HasPrefix(f[0], "msys"), strings.HasPrefix(f[0], "cygwin"):
		goos = "windows"
	default:
		return "", "", false
	}
	goarch, ok = mapArch(f[1])
	if !ok {
		return "", "", false
	}
	return goos, goarch, true
}

func mapArch(a string) (string, bool) {
	// OpenSSH Windows membungkus perintah dengan quote, sehingga echo di cmd bisa
	// menghasilkan `AMD64"`. Buang quote dan spasi di sekitar nilai.
	a = strings.Trim(strings.TrimSpace(a), "\"' \t\r\n")
	switch strings.ToLower(a) {
	case "x86_64", "amd64":
		return "amd64", true
	case "aarch64", "arm64":
		return "arm64", true
	}
	return "", false
}

// ProbeOS mendeteksi OS dan arsitektur server lewat SSH (uname, lalu cmd untuk Windows).
func ProbeOS(ctx context.Context, h Host) (Info, error) {
	out, errs, err := run(ctx, h, "uname -sm", nil)
	if err == nil {
		if goos, goarch, ok := parseUname(out); ok {
			return Info{OS: goos, Arch: goarch}, nil
		}
	}
	// Windows: cmd /c dipakai agar sama di cmd maupun PowerShell sebagai shell default.
	wout, werrs, werr := run(ctx, h, `cmd /c echo %PROCESSOR_ARCHITECTURE%`, nil)
	if werr == nil {
		if arch, ok := mapArch(strings.TrimSpace(wout)); ok {
			return Info{OS: "windows", Arch: arch}, nil
		}
	}
	msg := errs
	if msg == "" {
		msg = werrs
	}
	if err != nil && werr != nil {
		return Info{}, explain(h, fmt.Errorf("tidak bisa terhubung/mendeteksi OS server"), msg)
	}
	return Info{}, fmt.Errorf("OS/arsitektur server tidak dikenali (uname: %q, windows: %q)", out, wout)
}

// LocateBinaries mencari shikigamid dan shikigamictl untuk OS/arsitektur target.
// Urutan: binDir eksplisit; <folder aplikasi>/remote/<os>-<arch>/; folder aplikasi bila
// target = mesin ini. Mengembalikan path berurutan sesuai installNames.
func LocateBinaries(goos, goarch, binDir string) ([]string, error) {
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	var dirs []string
	if binDir != "" {
		dirs = append(dirs, binDir)
	}
	if exe, err := os.Executable(); err == nil {
		if r, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = r
		}
		d := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(d, "remote", goos+"-"+goarch))
		dirs = append(dirs, filepath.Join(d, "..", "Resources", "remote", goos+"-"+goarch))
		if goos == runtime.GOOS && goarch == runtime.GOARCH {
			dirs = append(dirs, d)
		}
	}
	for _, d := range dirs {
		var found []string
		for _, n := range installNames {
			p := filepath.Join(d, n+suffix)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				found = append(found, p)
			}
		}
		if len(found) == len(installNames) {
			return found, nil
		}
	}
	return nil, fmt.Errorf("biner shikigamid/shikigamictl untuk %s/%s tidak ditemukan; "+
		"unduh paket remote dari halaman release atau beri --bin-dir <folder>", goos, goarch)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// psCommand membungkus skrip PowerShell sebagai -EncodedCommand (aman dari kutip/escape).
func psCommand(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return "powershell -NoProfile -NonInteractive -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}

// remoteHash mengembalikan sha256 biner di server ("" bila belum ada).
func remoteHash(ctx context.Context, h Host, name string) string {
	var cmd string
	if h.IsWindows() {
		cmd = psCommand(fmt.Sprintf(
			`$p=Join-Path $env:USERPROFILE '.shikigami\bin\%s'; if(Test-Path $p){(Get-FileHash -Algorithm SHA256 $p).Hash.ToLower()}`,
			h.binaryName(name)))
	} else {
		p := binDirUnix + "/" + name
		cmd = fmt.Sprintf(`(sha256sum "%[1]s" 2>/dev/null || shasum -a 256 "%[1]s" 2>/dev/null) | cut -d" " -f1`, p)
	}
	out, _, err := run(ctx, h, cmd, nil)
	if err != nil {
		return ""
	}
	out = strings.TrimSpace(out)
	if len(out) != 64 {
		return ""
	}
	return strings.ToLower(out)
}

// upload menyalin satu berkas lokal ke ~/.shikigami/bin di server (Windows: scp; lainnya: stdin ssh).
func upload(ctx context.Context, h Host, local, name string) error {
	if h.IsWindows() {
		return uploadWindows(ctx, h, local, name)
	}
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	d := binDirUnix
	cmd := fmt.Sprintf(`mkdir -p "%[1]s" && cat > "%[1]s/%[2]s.new" && chmod 755 "%[1]s/%[2]s.new" && mv -f "%[1]s/%[2]s.new" "%[1]s/%[2]s"`, d, name)
	_, errs, err := run(ctx, h, cmd, f)
	if err != nil {
		return explain(h, fmt.Errorf("unggah %s gagal: %w", name, err), errs)
	}
	return nil
}

// uploadWindows mengunggah lewat scp: pipe stdin ke PowerShell di OpenSSH Windows bisa
// macet di ratusan KB dan meninggalkan berkas .new terkunci. Bila scp tidak ada,
// jatuh kembali ke pipe stdin.
func uploadWindows(ctx context.Context, h Host, local, name string) error {
	bn := h.binaryName(name)
	if _, err := SCPBinary(); err != nil {
		return uploadWindowsStdin(ctx, h, local, bn)
	}
	// Siapkan folder dan buang sisa unggahan lama (nama .new beda-beda tiap percobaan).
	prep := psCommand(`$d=Join-Path $env:USERPROFILE '.shikigami\bin'; New-Item -ItemType Directory -Force $d | Out-Null; ` +
		fmt.Sprintf(`Remove-Item (Join-Path $d '%s.*.new') -Force -ErrorAction SilentlyContinue`, bn))
	if _, errs, err := run(ctx, h, prep, nil); err != nil {
		return explain(h, fmt.Errorf("siapkan folder unggah gagal: %w", err), errs)
	}
	tmp := fmt.Sprintf("%s.%d.new", bn, time.Now().UnixNano())
	if errs, err := scpTo(ctx, h, local, ".shikigami/bin/"+tmp); err != nil {
		return explain(h, fmt.Errorf("unggah %s gagal: %w", name, err), errs)
	}
	mv := psCommand(fmt.Sprintf(`$d=Join-Path $env:USERPROFILE '.shikigami\bin'; Move-Item -Force (Join-Path $d '%s') (Join-Path $d '%s')`, tmp, bn))
	if _, errs, err := run(ctx, h, mv, nil); err != nil {
		return explain(h, fmt.Errorf("pasang %s gagal: %w", name, err), errs)
	}
	return nil
}

func uploadWindowsStdin(ctx context.Context, h Host, local, bn string) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := psCommand(fmt.Sprintf(
		`$d=Join-Path $env:USERPROFILE '.shikigami\bin'; New-Item -ItemType Directory -Force $d | Out-Null; `+
			`$t=Join-Path $d '%[1]s.new'; $in=[Console]::OpenStandardInput(); $o=[IO.File]::Create($t); `+
			`$in.CopyTo($o); $o.Close(); Move-Item -Force $t (Join-Path $d '%[1]s')`, bn))
	_, errs, err := run(ctx, h, cmd, f)
	if err != nil {
		return explain(h, fmt.Errorf("unggah %s gagal: %w", bn, err), errs)
	}
	return nil
}

// Install memasang (atau memperbarui) shikigamid + shikigamictl di server lalu
// memverifikasi koneksi. Mengembalikan host dengan OS/Arch terisi dan Info daemon.
// logf menerima progres (boleh nil).
func Install(ctx context.Context, h Host, opt InstallOptions, logf func(string)) (Host, Info, error) {
	if logf == nil {
		logf = func(string) {}
	}
	if err := h.Validate(); err != nil {
		return h, Info{}, err
	}
	logf("Memeriksa koneksi SSH dan OS server...")
	pi, err := ProbeOS(ctx, h)
	if err != nil {
		return h, Info{}, err
	}
	h.OS, h.Arch = pi.OS, pi.Arch
	logf(fmt.Sprintf("Server: %s/%s", h.OS, h.Arch))

	bins, err := LocateBinaries(h.OS, h.Arch, opt.BinDir)
	if err != nil {
		return h, Info{}, err
	}

	stopped := false
	for i, name := range installNames {
		sum, err := fileSHA256(bins[i])
		if err != nil {
			return h, Info{}, err
		}
		if !opt.Force && remoteHash(ctx, h, name) == sum {
			logf(name + ": sudah terbaru, dilewati")
			continue
		}
		if h.IsWindows() && !stopped {
			// Windows mengunci exe yang berjalan: hentikan daemon lama dulu.
			logf("Menghentikan daemon lama di server (Windows mengunci berkas yang berjalan)...")
			_, _, _ = run(ctx, h, h.RemoteCommand("stop"), nil)
			stopped = true
		}
		logf("Mengunggah " + name + "...")
		if err := upload(ctx, h, bins[i], name); err != nil {
			return h, Info{}, err
		}
		if name == "shikigamid" && !h.IsWindows() {
			logf("Catatan: daemon lama (bila sedang jalan) tetap memakai versi lama sampai di-restart.")
		}
	}

	logf("Memverifikasi daemon di server...")
	ver, verr, err := run(ctx, h, h.RemoteCommand("version"), nil)
	if err != nil {
		return h, Info{}, fmt.Errorf("shikigamid terpasang tapi tidak bisa dijalankan di server: %w: %s", err, verr)
	}
	c, err := Dial(ctx, h)
	if err != nil {
		return h, Info{}, err
	}
	_ = c.Close()
	logf("Siap. Versi daemon: " + ver)
	return h, Info{OS: h.OS, Arch: h.Arch, Version: ver}, nil
}

// RestartDaemon menghentikan daemon di server (sesi di dalamnya ikut berhenti);
// daemon baru dinyalakan otomatis pada koneksi berikutnya.
func RestartDaemon(ctx context.Context, h Host) error {
	_, errs, err := run(ctx, h, h.RemoteCommand("stop"), nil)
	if err != nil {
		return explain(h, err, errs)
	}
	return nil
}

// Test memeriksa koneksi penuh (ssh + daemon) dan mengembalikan info daemon.
func Test(ctx context.Context, h Host) (map[string]any, error) {
	c, err := Dial(ctx, h)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var info map[string]any
	if err := c.Call("daemon.info", nil, &info); err != nil {
		return nil, err
	}
	delete(info, "methods")
	return info, nil
}

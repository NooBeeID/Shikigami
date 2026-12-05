# Installer Shikigami untuk Windows (per-user, tanpa admin).
# Menyalin biner ke %LOCALAPPDATA%\Programs\Shikigami, membuat shortcut Start Menu,
# menambahkan folder instalasi ke PATH pengguna (untuk shikigamictl), dan mendaftarkan
# entri uninstall di Settings > Apps. Data pengguna (%LOCALAPPDATA%\shikigami) tidak disentuh.
param(
    [string]$InstallDir = "$env:LOCALAPPDATA\Programs\Shikigami",
    [switch]$NoPath,
    [switch]$NoShortcut
)
$ErrorActionPreference = "Stop"
$src = $PSScriptRoot
$files = "shikigami.exe", "shikigamid.exe", "shikigamictl.exe"

foreach ($f in $files) {
    if (-not (Test-Path (Join-Path $src $f))) { throw "Berkas $f tidak ditemukan di $src" }
}

# WebView2 Runtime (sudah ada di Windows 11; Windows 10 mungkin perlu dipasang).
$wv2 = @(
    "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
    "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
    "HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
) | Where-Object { Test-Path $_ }
if (-not $wv2) {
    Write-Warning "WebView2 Runtime tidak terdeteksi. Pasang dari https://developer.microsoft.com/microsoft-edge/webview2/ bila aplikasi tidak mau terbuka."
}

# Hentikan Shikigami dan daemon dari instalasi lama agar berkas bisa ditimpa.
foreach ($n in "shikigami", "shikigamid") {
    Get-Process $n -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path.StartsWith($InstallDir, [StringComparison]::OrdinalIgnoreCase) } |
        Stop-Process -Force
}
Start-Sleep -Milliseconds 500

New-Item -ItemType Directory -Force $InstallDir | Out-Null
foreach ($f in $files + "uninstall.ps1", "uninstall.cmd") {
    $p = Join-Path $src $f
    if (Test-Path $p) {
        Copy-Item $p $InstallDir -Force
        Unblock-File (Join-Path $InstallDir $f) -ErrorAction SilentlyContinue
    }
}

# Biner server untuk fitur Remote (SSH), dipakai saat memasang daemon di server.
if (Test-Path (Join-Path $src "remote")) {
    Copy-Item (Join-Path $src "remote") $InstallDir -Recurse -Force
}

$exe = Join-Path $InstallDir "shikigami.exe"

if (-not $NoShortcut) {
    $programs = [Environment]::GetFolderPath("Programs")
    $lnk = Join-Path $programs "Shikigami.lnk"
    $ws = New-Object -ComObject WScript.Shell
    $s = $ws.CreateShortcut($lnk)
    $s.TargetPath = $exe
    $s.WorkingDirectory = $InstallDir
    $s.IconLocation = "$exe,0"
    $s.Description = "Shikigami"
    $s.Save()
}

if (-not $NoPath) {
    $cur = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = @($cur -split ";" | Where-Object { $_ })
    if ($parts -notcontains $InstallDir) {
        [Environment]::SetEnvironmentVariable("Path", (($parts + $InstallDir) -join ";"), "User")
    }
}

# Entri uninstall (Settings > Apps > Installed apps).
$ver = (Get-Item $exe).VersionInfo.ProductVersion
if (-not $ver) { $ver = "dev" }
$key = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Shikigami"
New-Item -Path $key -Force | Out-Null
Set-ItemProperty $key DisplayName "Shikigami"
Set-ItemProperty $key DisplayVersion $ver
Set-ItemProperty $key Publisher "NooBeeID"
Set-ItemProperty $key InstallLocation $InstallDir
Set-ItemProperty $key DisplayIcon $exe
Set-ItemProperty $key UninstallString "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$InstallDir\uninstall.ps1`""
Set-ItemProperty $key NoModify 1 -Type DWord
Set-ItemProperty $key NoRepair 1 -Type DWord

Write-Host ""
Write-Host "Shikigami terpasang di $InstallDir"
Write-Host "Buka dari Start Menu (Shikigami) atau jalankan: $exe"
if (-not $NoPath) { Write-Host "shikigamictl tersedia di terminal baru (PATH pengguna diperbarui)." }

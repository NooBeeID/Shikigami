# Uninstaller Shikigami (per-user). Data pengguna di %LOCALAPPDATA%\shikigami TIDAK dihapus.
param([string]$InstallDir = $PSScriptRoot)
$ErrorActionPreference = "Stop"

foreach ($n in "shikigami", "shikigamid") {
    Get-Process $n -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path.StartsWith($InstallDir, [StringComparison]::OrdinalIgnoreCase) } |
        Stop-Process -Force
}
Start-Sleep -Milliseconds 500

$lnk = Join-Path ([Environment]::GetFolderPath("Programs")) "Shikigami.lnk"
Remove-Item $lnk -Force -ErrorAction SilentlyContinue

$cur = [Environment]::GetEnvironmentVariable("Path", "User")
if ($cur) {
    $parts = @($cur -split ";" | Where-Object { $_ -and ($_ -ne $InstallDir) })
    [Environment]::SetEnvironmentVariable("Path", ($parts -join ";"), "User")
}

Remove-Item "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Shikigami" -Recurse -Force -ErrorAction SilentlyContinue

# Skrip ini berada di folder instalasi: hapus folder lewat proses terpisah setelah selesai.
$cmd = "Start-Sleep 1; Remove-Item -LiteralPath '$InstallDir' -Recurse -Force -ErrorAction SilentlyContinue"
Start-Process powershell.exe -WindowStyle Hidden -ArgumentList "-NoProfile", "-Command", $cmd
Write-Host "Shikigami dihapus. Data di $env:LOCALAPPDATA\shikigami tidak disentuh."

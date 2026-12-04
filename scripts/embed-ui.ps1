# Salin frontend\dist ke internal\webui\dist agar shikigamid bisa menyajikan UI web (--web).
# Tanpa frontend\dist, daemon tetap jalan tetapi --web hanya menampilkan petunjuk.
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$dest = "internal\webui\dist"
New-Item -ItemType Directory -Force $dest | Out-Null
if (-not (Test-Path frontend\dist\index.html)) {
    Write-Warning "frontend\dist belum ada; shikigamid dibangun tanpa UI web (jalankan npm run build di frontend)"
    return
}
Get-ChildItem $dest -Force | Where-Object Name -ne ".gitkeep" | Remove-Item -Recurse -Force
Copy-Item frontend\dist\* $dest -Recurse -Force

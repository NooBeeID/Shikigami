# Build Shikigami di Windows (setara `make build`).
# Prasyarat: Go, Node.js (npm), WebView2 Runtime (sudah ada di Windows 11).
# Hasil: build\bin\shikigami.exe, shikigamid.exe, shikigamictl.exe
param(
    [string]$Version = "dev",
    [switch]$SkipUI
)
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

foreach ($cmd in "go", "npm") {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
        throw "'$cmd' tidak ditemukan di PATH."
    }
}

if (-not $SkipUI) {
    Push-Location frontend
    npm install
    if ($LASTEXITCODE) { throw "npm install gagal" }
    $env:VERSION = $Version
    npm run build
    if ($LASTEXITCODE) { throw "npm run build gagal" }
    Pop-Location
}
if (-not (Test-Path frontend\dist)) { throw "frontend\dist belum ada; jalankan tanpa -SkipUI" }

New-Item -ItemType Directory -Force build\bin, app\dist | Out-Null
Get-ChildItem app\dist -Force | Where-Object Name -ne ".gitkeep" | Remove-Item -Recurse -Force
Copy-Item frontend\dist\* app\dist -Recurse -Force

& "$PSScriptRoot\embed-ui.ps1"

$ld = "-X main.version=$Version"
go build -ldflags $ld -o build\bin\shikigamid.exe .\cmd\shikigamid
if ($LASTEXITCODE) { throw "build shikigamid gagal" }
go build -ldflags $ld -o build\bin\shikigamictl.exe .\cmd\shikigamictl
if ($LASTEXITCODE) { throw "build shikigamictl gagal" }
# -H windowsgui: tanpa jendela konsol untuk aplikasi GUI.
go build -tags "desktop,production" -ldflags "$ld -H windowsgui" -o build\bin\shikigami.exe .\app
if ($LASTEXITCODE) { throw "build shikigami gagal" }

Write-Host "Selesai: build\bin\shikigami.exe"

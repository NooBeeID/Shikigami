# Membuat paket rilis Windows: build\release\Shikigami-<versi>-windows-x64.zip (+ .sha256).
# Isi zip: shikigami.exe, shikigamid.exe, shikigamictl.exe, install/uninstall, README.
param(
    [string]$Version = "dev",
    [switch]$SkipBuild
)
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

if (-not $SkipBuild) {
    & "$PSScriptRoot\build.ps1" -Version $Version
    if ($LASTEXITCODE) { throw "build gagal" }
}

$name = "Shikigami-$Version-windows-x64"
$stage = "build\release\$name"
$zip = "build\release\$name.zip"
Remove-Item $stage, $zip, "$zip.sha256" -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force $stage | Out-Null

foreach ($f in "shikigami.exe", "shikigamid.exe", "shikigamictl.exe") {
    if (-not (Test-Path "build\bin\$f")) { throw "build\bin\$f belum ada" }
    Copy-Item "build\bin\$f" $stage
}
Copy-Item scripts\windows\* $stage

# Biner server untuk fitur Remote (SSH): linux/mac. (windows-amd64 sudah ada di folder utama.)
& "$PSScriptRoot\build-remote.ps1" -Version $Version -Targets @("linux/amd64", "linux/arm64", "darwin/arm64", "darwin/amd64")
Copy-Item build\remote "$stage\remote" -Recurse
if (Test-Path LICENSE) { Copy-Item LICENSE $stage }

Compress-Archive -Path "$stage\*" -DestinationPath $zip -Force
$hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
"$hash  $name.zip" | Set-Content "$zip.sha256" -Encoding ascii
Write-Host "Paket: $zip"
Write-Host "SHA256: $hash"

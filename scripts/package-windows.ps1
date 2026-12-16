# Membuat paket rilis Windows: build\release\Shikigami-<versi>-windows-x64.zip (+ .sha256).
# Isi zip: shikigami.exe, shikigamid.exe, shikigamictl.exe, install/uninstall, README.
# Juga membuat installer Shikigami-<versi>-windows-x64-setup.exe bila Inno Setup (ISCC) tersedia
# (pakai -SkipInstaller untuk melewati).
param(
    [string]$Version = "dev",
    [switch]$SkipBuild,
    [switch]$SkipInstaller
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
# Installer (Setup.exe) lewat Inno Setup.
if (-not $SkipInstaller) {
    $iscc = (Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source
    if (-not $iscc) {
        $iscc = @("$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
                  "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
                  "$env:ProgramFiles\Inno Setup 6\ISCC.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    }
    if (-not $iscc) { throw "Inno Setup tidak ditemukan. Pasang: winget install JRSoftware.InnoSetup (atau pakai -SkipInstaller)" }
    $root = (Get-Location).Path
    & $iscc /Qp "/DAppVersion=$Version" "/DStageDir=$root\$stage" "/DOutDir=$root\build\release" "/DRepoRoot=$root" "$PSScriptRoot\shikigami.iss"
    if ($LASTEXITCODE) { throw "ISCC gagal" }
    $setup = "build\release\Shikigami-$Version-windows-x64-setup.exe"
    $h = (Get-FileHash $setup -Algorithm SHA256).Hash.ToLower()
    "$h  Shikigami-$Version-windows-x64-setup.exe" | Set-Content "$setup.sha256" -Encoding ascii
    Write-Host "Installer: $setup"
}
Write-Host "Paket: $zip"
Write-Host "SHA256: $hash"

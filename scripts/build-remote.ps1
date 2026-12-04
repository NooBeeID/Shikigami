# Cross-compile shikigamid + shikigamictl untuk server remote ke build\remote\<os>-<arch>\.
# Folder ini dipakai fitur Remote (SSH) untuk memasang daemon di server.
param(
    [string]$Version = "dev",
    [string[]]$Targets = @("linux/amd64", "linux/arm64", "darwin/arm64", "darwin/amd64", "windows/amd64")
)
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$out = "build\remote"
Remove-Item $out -Recurse -Force -ErrorAction SilentlyContinue
& "$PSScriptRoot\embed-ui.ps1"
$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
    foreach ($t in $Targets) {
        $os, $arch = $t.Split("/")
        $ext = if ($os -eq "windows") { ".exe" } else { "" }
        $dir = "$out\$os-$arch"
        New-Item -ItemType Directory -Force $dir | Out-Null
        $env:GOOS = $os; $env:GOARCH = $arch; $env:CGO_ENABLED = "0"
        foreach ($n in "shikigamid", "shikigamictl") {
            go build -trimpath -ldflags "-s -w -X main.version=$Version" -o "$dir\$n$ext" ".\cmd\$n"
            if ($LASTEXITCODE) { throw "build $n untuk $t gagal" }
        }
        Write-Host "ok: $dir"
    }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
}

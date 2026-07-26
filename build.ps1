<#
.SYNOPSIS
Cross-compiles exif-batch for windows/amd64, linux/amd64, darwin/amd64, and
darwin/arm64, injecting version/commit/build-time via -ldflags.

.EXAMPLE
./build.ps1
./build.ps1 -OutputDir dist
#>
[CmdletBinding()]
param(
    [string]$OutputDir = "dist"
)

$ErrorActionPreference = 'Stop'

$version = (git describe --tags --always 2>$null)
if (-not $version) { $version = "dev" }
$commit = (git rev-parse --short HEAD 2>$null)
if (-not $commit) { $commit = "none" }
$buildTime = (Get-Date -AsUTC -Format "yyyy-MM-ddTHH:mm:ssZ")

$ldflags = "-X main.version=$version -X main.commit=$commit -X main.buildTime=$buildTime"

$targets = @(
    @{ GOOS = "windows"; GOARCH = "amd64"; Ext = ".exe" },
    @{ GOOS = "linux";   GOARCH = "amd64"; Ext = "" },
    @{ GOOS = "darwin";  GOARCH = "amd64"; Ext = "" },
    @{ GOOS = "darwin";  GOARCH = "arm64"; Ext = "" }
)

if (-not (Test-Path -LiteralPath $OutputDir)) {
    New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
}

foreach ($t in $targets) {
    $outFile = Join-Path $OutputDir "exif-batch-$($t.GOOS)-$($t.GOARCH)$($t.Ext)"
    Write-Host "Building $outFile ..."
    $env:GOOS = $t.GOOS
    $env:GOARCH = $t.GOARCH
    go build -ldflags $ldflags -o $outFile .
    if ($LASTEXITCODE -ne 0) {
        throw "Build failed for $($t.GOOS)/$($t.GOARCH)"
    }
}

Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue

Write-Host "Done. Binaries in $OutputDir"

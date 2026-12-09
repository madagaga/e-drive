# Builds the front end (bun) then the server (go) and runs e-drive locally, without Docker.
#   ./scripts/dev.ps1            build + run
#   ./scripts/dev.ps1 -NoRun     build only
#   ./scripts/dev.ps1 -SkipWeb   do not rebuild the front end
param([switch]$NoRun, [switch]$SkipWeb, [string]$Listen = '127.0.0.1:8080')
# 'Continue': in PowerShell 5.1, stderr output from native tools (bun, go)
# must not abort the script; we rely on $LASTEXITCODE instead.
$ErrorActionPreference = 'Continue'
$root = Split-Path $PSScriptRoot -Parent

if (-not $SkipWeb) {
    Push-Location "$root/apps/web"
    try {
        bun install --frozen-lockfile; if ($LASTEXITCODE) { throw 'bun install failed' }
        bun run build;                 if ($LASTEXITCODE) { throw 'front end build failed' }
    } finally { Pop-Location }
}

$bin = "$root/bin"
New-Item -ItemType Directory -Force $bin | Out-Null
$version = (git -C $root describe --tags --always --dirty 2>$null)
if (-not $version) { $version = 'dev' }
Push-Location "$root/apps/server"
try {
    go build -trimpath -ldflags "-X main.version=$version" -o "$bin/edrive.exe" ./cmd/edrive
    if ($LASTEXITCODE) { throw 'Go build failed' }
} finally { Pop-Location }
Write-Host "Binary: $bin/edrive.exe ($version)"

if ($NoRun) { return }

# Local development data (ignored by git).
$dev = "$root/.dev"
New-Item -ItemType Directory -Force "$dev/state", "$dev/data/demo" | Out-Null
$env:EDRIVE_STATE_DIR = "$dev/state"
$env:EDRIVE_DATA_DIR  = "$dev/data"
$env:EDRIVE_LISTEN    = $Listen
$env:EDRIVE_INSECURE_COOKIES = 'true'   # plain http: the session cookie cannot be Secure
Write-Host "e-drive at http://$Listen (Ctrl+C to stop)"
& "$bin/edrive.exe" serve

$ErrorActionPreference = "Stop"
$Version = "0.1.0"
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$Commit = "dev"
if (Get-Command git -ErrorAction SilentlyContinue) {
    try { $Commit = (git rev-parse --short HEAD 2>$null) } catch {}
    if (-not $Commit) { $Commit = "dev" }
}

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
$ldflags = "-s -w -X github.com/probewire/probewire/internal/version.Version=$Version -X github.com/probewire/probewire/internal/version.Commit=$Commit -X github.com/probewire/probewire/internal/version.BuildDate=$BuildDate"

Write-Host "Building probewire.exe v$Version (Wails GUI)..." -ForegroundColor Cyan
wails build -clean -trimpath -ldflags "$ldflags"
Copy-Item -Force "build\bin\probewire.exe" "dist\probewire.exe"
Write-Host "Done: dist\probewire.exe" -ForegroundColor Green

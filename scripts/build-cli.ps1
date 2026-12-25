$ErrorActionPreference = "Stop"
$Version = "0.5.0"
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$Commit = "dev"
if (Get-Command git -ErrorAction SilentlyContinue) {
    try { $Commit = (git rev-parse --short HEAD 2>$null) } catch {}
    if (-not $Commit) { $Commit = "dev" }
}

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
$ldflags = "-s -w -X github.com/probewire/probewire/internal/version.Version=$Version -X github.com/probewire/probewire/internal/version.Commit=$Commit -X github.com/probewire/probewire/internal/version.BuildDate=$BuildDate"

Write-Host "Building probewire-cli.exe v$Version..." -ForegroundColor Cyan
go build -trimpath -ldflags "$ldflags" -o "dist\probewire-cli.exe" .\cmd\cli
if ($LASTEXITCODE -ne 0) {
    throw "go build failed with exit code $LASTEXITCODE"
}
Write-Host "Done: dist\probewire-cli.exe" -ForegroundColor Green

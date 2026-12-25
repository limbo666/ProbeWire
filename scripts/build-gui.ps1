$ErrorActionPreference = "Stop"
$Version = "0.7.0"
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$Commit = "dev"
if (Get-Command git -ErrorAction SilentlyContinue) {
    try { $Commit = (git rev-parse --short HEAD 2>$null) } catch {}
    if (-not $Commit) { $Commit = "dev" }
}

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
$ldflags = "-s -w -X github.com/probewire/probewire/internal/version.Version=$Version -X github.com/probewire/probewire/internal/version.Commit=$Commit -X github.com/probewire/probewire/internal/version.BuildDate=$BuildDate"

Write-Host "Building probewire.exe v$Version (Wails GUI)..." -ForegroundColor Cyan
wails build -trimpath -o "probewire-stage.exe" -ldflags "$ldflags"
if ($LASTEXITCODE -ne 0) {
    throw "wails build failed with exit code $LASTEXITCODE"
}
Copy-Item -Force "build\bin\probewire-stage.exe" "dist\probewire.exe"
Remove-Item -Force "build\bin\probewire-stage.exe","build\bin\probewire.exe" -ErrorAction SilentlyContinue
Write-Host "Done: dist\probewire.exe" -ForegroundColor Green

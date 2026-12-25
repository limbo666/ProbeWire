$ErrorActionPreference = "Stop"
& "$PSScriptRoot\build-cli.ps1"
& "$PSScriptRoot\build-gui.ps1"
Write-Host ""
Write-Host "Release artifacts ready in .\dist\" -ForegroundColor Green
Get-ChildItem "dist" | Select-Object Name, Length, LastWriteTime

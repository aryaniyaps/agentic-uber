#Requires -Version 5.1
<#
.SYNOPSIS
  Native Windows setup for agentic-uber (avoids WSL/WSLg browser rendering issues).

.USAGE
  powershell -ExecutionPolicy Bypass -File scripts\windows-setup.ps1
#>
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $Root
Write-Host "==> agentic-uber Windows setup in $Root"

function Ensure-Command([string]$Name, [string]$WingetId) {
    if (Get-Command $Name -ErrorAction SilentlyContinue) {
        Write-Host "  OK $Name -> $((Get-Command $Name).Source)"
        return
    }
    if (-not $WingetId) {
        throw "Missing $Name on PATH. Install it manually and re-run this script."
    }
    Write-Host "  Installing $Name via winget ($WingetId)..."
    winget install --id $WingetId -e --accept-source-agreements --accept-package-agreements
    $env:Path = [System.Environment]::GetEnvironmentVariable("Path", "Machine") + ";" +
        [System.Environment]::GetEnvironmentVariable("Path", "User")
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "Installed $Name but it is still not on PATH. Open a new terminal and re-run."
    }
}

Ensure-Command go "GoLang.Go"
Ensure-Command node "OpenJS.NodeJS.LTS"
Ensure-Command npm $null

if (-not (Test-Path ".env")) {
    Copy-Item ".env.example" ".env"
    Write-Host "  Created .env from .env.example - edit API keys before running."
}

Write-Host "==> Building Uber Playwright MCP server"
Push-Location "mcp\uber-server"
npm ci
npx patchright install chromium
npm run build
$cloak = node -e 'const { chromium } = require("patchright"); console.log(chromium.executablePath());'
Pop-Location

Write-Host "==> CloakBrowser executable: $cloak"

# Patch .env PLAYWRIGHT_MCP_EXECUTABLE_PATH on Windows
$envPath = Join-Path $Root ".env"
$lines = Get-Content $envPath -ErrorAction SilentlyContinue
if (-not $lines) { $lines = @() }
$cloakLine = "PLAYWRIGHT_MCP_EXECUTABLE_PATH=$cloak"
$found = $false
$out = foreach ($line in $lines) {
    if ($line -match '^\s*PLAYWRIGHT_MCP_EXECUTABLE_PATH=') {
        $found = $true
        $cloakLine
    } else {
        $line
    }
}
if (-not $found) { $out += $cloakLine }
$out | Set-Content $envPath -Encoding utf8

Write-Host "==> Building Go binary"
go build -o bin\agentic-uber.exe .\cmd\agentic-uber

Write-Host ""
Write-Host "Done. Run the web UI with:"
Write-Host "  powershell -ExecutionPolicy Bypass -File scripts\windows-run-web.ps1"
Write-Host "Or open this folder in Cursor (Windows workspace):"
Write-Host $Root

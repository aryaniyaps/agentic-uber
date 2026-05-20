#Requires -Version 5.1
<#
.SYNOPSIS
  Start ADK web UI + API on Windows with Playwright MCP + CloakBrowser.
#>
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $Root

if (-not (Test-Path ".env")) {
    throw "Missing .env. Run scripts\windows-setup.ps1 first."
}

# Load .env (simple KEY=VALUE parser)
Get-Content ".env" | ForEach-Object {
    $line = $_.Trim()
    if ($line -eq "" -or $line.StartsWith("#")) { return }
    $i = $line.IndexOf("=")
    if ($i -lt 1) { return }
    $key = $line.Substring(0, $i).Trim()
    $val = $line.Substring($i + 1).Trim()
    if ($val.StartsWith('"') -and $val.EndsWith('"')) { $val = $val.Substring(1, $val.Length - 2) }
    [Environment]::SetEnvironmentVariable($key, $val, "Process")
}

$defaults = @{
    MARKETPLACE = "uber-browser"
    UBER_BROWSER_RUNTIME = "playwright-mcp"
    PLAYWRIGHT_MCP_COMMAND = "node"
    PLAYWRIGHT_MCP_ARGS = ".\mcp\uber-server\dist\index.js"
    UBER_BROWSER_TIMEOUT_MS = "90000"
    UBER_BROWSER_BOOKING_TIMEOUT_MS = "300000"
    UBER_BROWSER_LOGIN_TIMEOUT_MS = "240000"
    UBER_BROWSER_LOGIN_WAIT_SECONDS = "180"
}
foreach ($kv in $defaults.GetEnumerator()) {
    if (-not [Environment]::GetEnvironmentVariable($kv.Key, "Process")) {
        [Environment]::SetEnvironmentVariable($kv.Key, $kv.Value, "Process")
    }
}

if (-not (Test-Path "mcp\uber-server\dist\index.js")) {
    throw "MCP server not built. Run scripts\windows-setup.ps1"
}

$exe = "bin\agentic-uber.exe"
if (-not (Test-Path $exe)) {
    Write-Host "Building $exe ..."
    go build -o $exe .\cmd\agentic-uber
}

# SSE/write timeouts must cover long request_ride / get_ride_options browser runs (up to 5 min).
$sseTimeout = "5m"
$bookingMs = [Environment]::GetEnvironmentVariable("UBER_BROWSER_BOOKING_TIMEOUT_MS")
if (-not $bookingMs) { $bookingMs = "300000" }
$loginMs = [Environment]::GetEnvironmentVariable("UBER_BROWSER_LOGIN_TIMEOUT_MS")
$maxMs = [int]$bookingMs
if ($loginMs) {
    $maxMs = [math]::Max($maxMs, [int]$loginMs)
}
if ($maxMs -gt 0) {
    $sec = [math]::Max(300, [int]([math]::Ceiling([double]$maxMs / 1000) + 90))
    $sseTimeout = "${sec}s"
}

Write-Host "Starting ADK web on http://localhost:8080/ui/ (sse-timeout=$sseTimeout)"
& ".\$exe" web --port 8080 --write-timeout $sseTimeout --read-timeout $sseTimeout --idle-timeout 10m api --sse-write-timeout $sseTimeout webui

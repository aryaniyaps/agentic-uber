# Running on native Windows (not WSL)

Use this when WSLg gives blank/broken Chromium windows. The Playwright MCP server runs **Windows Node + Patchright CloakBrowser** directly — no X11/WSLg forwarding.

## 1. Copy or open the project on Windows

Recommended path:

```text
C:\Users\<you>\ai-projects\agentic-uber
```

If the repo still lives in WSL, sync once from WSL:

```bash
rsync -a --exclude node_modules --exclude bin \
  ~/ai-projects/agentic-uber/ \
  /mnt/c/Users/<you>/ai-projects/agentic-uber/
```

Then in **Cursor**: **File → Open Folder** → `C:\Users\<you>\ai-projects\agentic-uber` (not the `\\wsl$\` path).

## 2. One-time setup (PowerShell)

From the project root in **Windows Terminal / PowerShell** (not WSL):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows-setup.ps1
```

This installs Go and Node (via `winget` if missing), builds `mcp/uber-server`, installs Patchright Chromium, writes `PLAYWRIGHT_MCP_EXECUTABLE_PATH` into `.env`, and builds `bin\agentic-uber.exe`.

Edit `.env` with your API keys and:

```env
MARKETPLACE=uber-browser
UBER_BROWSER_SESSION_KEY=<base64 aes key from: openssl rand -base64 32>
```

(On Windows you can use Git Bash or `py -c` for the key; or copy from your WSL `.env`.)

## 3. Run the web ADK UI

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows-run-web.ps1
```

Open [http://localhost:8080/ui/](http://localhost:8080/ui/) in your normal Windows browser. Use the agent **login** tool — CloakBrowser opens as a **native Windows** window.

## 4. Stop using WSL for this repo

- Close the WSL workspace in Cursor.
- Do not run `go run` or `npm` from WSL for this project after migrating.
- Optional: remove WSL copy or keep it as backup only.

## Troubleshooting

| Issue | Fix |
|-------|-----|
| `go` / `node` not found after setup | Open a **new** PowerShell window (PATH refresh). |
| CloakBrowser path wrong | Re-run `windows-setup.ps1`; it updates `PLAYWRIGHT_MCP_EXECUTABLE_PATH` in `.env`. |
| Port 8080 in use | `Get-NetTCPConnection -LocalPort 8080` then stop the process, or change `--port` in `windows-run-web.ps1`. |
| Still opens WSL browser | Confirm Cursor workspace is the `C:\...` folder, not `\\wsl$\...`. |

## Why this works

WSL-specific flags (`--disable-gpu`, Wayland ozone, etc.) are only applied when Linux detects WSL via `/proc/version`. Native Windows Node does not hit that path; Chromium uses the normal Windows GPU stack.

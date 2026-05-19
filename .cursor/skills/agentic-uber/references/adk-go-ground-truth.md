# ADK Go ground truth (pinned)

Use this file before implementing ADK features. Registry skills may lag or show Python by default.

## Module pin

| Item | Value |
|------|--------|
| Module | `google.golang.org/adk` |
| Target release | **v1.2.0** (`go get google.golang.org/adk@v1.2.0`; latest git tag may be `v.1.3.0`) |
| Go toolchain | **1.25+** (match `go.mod` in repo when added) |

After `go get google.golang.org/adk@v1.2.0`, verify with `go list -m google.golang.org/adk`.

## Canonical examples (read in repo browser or after `go mod download`)

| Topic | Path in [google/adk-go](https://github.com/google/adk-go) |
|-------|-----------------------------------------------------------|
| Quickstart / launcher | `examples/quickstart/main.go` |
| Tool confirmation (advanced) | `examples/toolconfirmation/main.go` |
| MCP tools | `examples/mcp/` |
| Function tools | `tool/functiontool/` |

## Tool confirmation (Go API)

Prefer `functiontool.Config` helpers:

- `RequireConfirmation: true` — boolean HITL
- `RequireConfirmationProvider` — dynamic (e.g. surge threshold)

Advanced flow uses `toolconfirmation` and `ctx.RequestConfirmation` / `ctx.ToolConfirmation()` — see `examples/toolconfirmation/main.go`.

**Do not** implement Python patterns:

```python
# WRONG for this project
FunctionTool(reimburse, require_confirmation=True)
```

## Console launcher

Pattern from quickstart:

```go
cfg := &launcher.Config{AgentLoader: agent.NewSingleLoader(rideAgent)}
if err := full.NewLauncher().Execute(ctx, cfg, os.Args[1:]); err != nil {
    log.Fatal(err)
}
```

Subcommands: `console`, plus project-specific `auth`, `doctor`.

## Documentation URLs

- Go quickstart: https://adk.dev/docs/get-started/go
- Tool confirmation: https://adk.dev/tools-custom/confirmation/
- Command-line runtime: https://adk.dev/runtime/command-line/
- MCP tools: https://adk.dev/tools/mcp-tools/
- LLM index: https://adk.dev/llms.txt

## Known Go gaps (MVP workarounds)

| Feature | Status | MVP approach |
|---------|--------|----------------|
| `request_credential` / tool OAuth framework | [adk-go#574](https://github.com/google/adk-go/issues/574) incomplete | Self-managed Uber OAuth file store |
| Database session + confirmation | Avoid for MVP | `session.InMemoryService` |

## LLM providers (this repo)

Use `internal/model.NewFromEnv` — not provider-specific code in `internal/agent`:

| `LLM_PROVIDER` | Package |
|----------------|---------|
| `opencode`, `openai` | `github.com/huytd/adk-openai-go` |
| `gemini` | `google.golang.org/adk/model/gemini` |

## Smoke check

From repo root:

```bash
go test ./internal/model/...
go build -o /dev/null ./scripts/verify-adk-stub/...
```

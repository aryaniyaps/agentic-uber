# Dev-only scripts

These Node scripts probe m.uber.com DOM flows during development. They are **not** required to build or run the agent:

```bash
cd mcp/uber-server && npm ci && npm run build
```

The Go agent loads `dist/index.js` via Playwright MCP (`PLAYWRIGHT_MCP_ARGS` in `.env`).

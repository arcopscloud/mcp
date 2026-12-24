# arcops-mcp

Lean, stateless **Model Context Protocol (MCP)** server for **ArcOps** (works identically with both `Arcops_1.0_mt` and `Arcops_1.0` single-tenant deployments).

## Connect from Cursor / Antigravity / Windsurf / Codex

```json
{
  "mcpServers": {
    "arcops": {
      "url": "https://mcp.arcopscloud.in/mcp",
      "headers": {
        "X-API-Key": "<your_sbx_or_admin_key>"
      }
    }
  }
}
```

## Tools (11)
- **Health & Docs:** `arcops_health`, `arcops_get_docs` (`llms`, `docs`, `arcauth`, `dbmux`, `buckstream`, `frontedge`, `paperplane`, `ts`, `python`, `go`, `java`)
- **Database & KV (DBMux):** `arcops_db_query`, `arcops_db_exec`, `arcops_kv_get`, `arcops_kv_set`
- **Object Storage (BuckStream):** `arcops_storage_list`, `arcops_storage_upload_intent`, `arcops_storage_delete`
- **Edge Hosting (Frontedge):** `arcops_projects_list`, `arcops_deploy_zip`

## Environment Variables
| Variable | Default | Description |
|---|---|---|
| `PORT` | `8084` | HTTP listen port (`/mcp` and `/healthz`) |
| `API_BASE_URL` | `http://gateway:8000` | Upstream ArcOps gateway URL |
| `DOCS_BASE_URL` | `https://arcopscloud.in` | Base URL for live `*.md` docs |
| `MCP_RATE_LIMIT_RPS` | `60` | Ingress anti-spam sustained rate per key/IP |
| `MCP_RATE_LIMIT_BURST` | `120` | Ingress anti-spam burst capacity |


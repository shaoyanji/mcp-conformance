# Fleet MCP endpoints

| Service | Public URL | Health | Auth forms | Tools |
| --- | --- | --- | --- | --- |
| fleet-mcp | `https://fleet.bountystash.com/` | `GET /healthz` or `GET /` | `Bearer`, `X-Fleet-Token`, `?token=`; tailnet bypass on `:8470` | fleet_*, nixconfig_*, sandbox_*, agent_turns_*, appflow_*, mail_* |
| kiro-mcp | `https://mcp-kiro.bountystash.com/` | `GET /healthz` | `Bearer`, `X-Kiro-Token`, `?token=` | kiro_run, kiro_resume, kiro_status, kiro_result, kiro_cancel, kiro_list |
| resume-mcp | tailnet-only per nixconfig | `/healthz` | bearer | resume tools |
| manifest hub | `https://mcp.bountystash.com/` | `GET /` | none | server directory (`servers[]`) |

All speak stateless Streamable HTTP JSON-RPC 2.0 at `POST /`
(`initialize`, `ping`, `tools/list`, `tools/call`, notifications -> 202).
This suite never mutates state: it uses only read-only calls.

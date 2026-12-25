# Architecture

- `main.go`: CLI (`check`, `endpoints`, `version`). `run()` returns the exit code.
- `conformance/runner.go`: `Run(ctx, Config) (Report, error)` issues the HTTP requests and records one `Check` per result.
- `conformance/jsonrpc.go`: pure validators (`ValidateTools`, `ValidateInitialize`, `ParseEnvelope`, `CallIsError`). JSON and SSE (`text/event-stream`) responses are both accepted.
- `conformance/bagua.go`: trigram table, tag formatting, oracle byte, `SelectBagua`.
- `conformance/report.go`: text table, JSON, self-contained HTML, endpoint table.

## Checks

| Name | Pass condition |
| --- | --- |
| `anonymous-401` | Anonymous `GET /healthz` (falls back to `/` on 404) returns 401. Skipped for tailnet URLs (port 8470, `*.ts.net`, 100.64.0.0/10), or when no token was given and the endpoint returns 200. |
| `health-json` | Authenticated health returns 200 with a JSON object containing `status`. |
| `token-bearer`, `token-x-kiro-token` (`token-x-fleet-token` for `--profile fleet`), `token-query` | Each token form returns 200. Skipped without a token. |
| `wrong-token-401` | A wrong bearer token returns 401. |
| `initialize`, `ping`, `tools-list` | JSON-RPC results; `tools-list` needs a non-empty array where each tool has `name`, `description` and an `inputSchema` of type `object`. |
| `unknown-method` | Error code -32601. |
| `malformed-json` | HTTP 400, or a JSON-RPC error -32700. |
| `tools-call` | Only with `--tool`; result must not have `isError: true`. Otherwise skipped and not counted as blocked. |

JSON-RPC requests go to the `--url` as given; health requests go to the same origin.

## Bagua selection

Any failure gives `xun`. Otherwise any skipped check other than the default `tools-call` skip gives `kan`. Otherwise `li`.
The object's `byte` follows `code + evidence_rank*8 + parity*64 + holds*128`, so a passing report (`li`, parity and holds true, rank 0) has byte 197, not the 5 shown in SPEC.md's example.

## Safety

Only read-only calls are made (`GET`, `initialize`, `ping`, `tools/list`, an unknown method, malformed JSON, and the optional named tool). The token is redacted from all output.

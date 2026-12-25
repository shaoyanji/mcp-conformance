# mcp-conformance


**Prove every fleet MCP endpoint speaks the same protocol.**

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go)](https://go.dev/)
[![CI](https://github.com/shaoyanji/mcp-conformance/actions/workflows/ci.yml/badge.svg)](https://github.com/shaoyanji/mcp-conformance/actions/workflows/ci.yml)
[![Pages](https://github.com/shaoyanji/mcp-conformance/actions/workflows/pages.yml/badge.svg)](https://github.com/shaoyanji/mcp-conformance/actions/workflows/pages.yml)
[![demo](https://img.shields.io/badge/demo-GitHub%20Pages-58a6ff)](https://shaoyanji.github.io/mcp-conformance/)
[![spec](https://img.shields.io/badge/spec-SPEC.md-blue)](SPEC.md)

MCP endpoint conformance suite (auth, JSON-RPC 2.0, tools, healthz, Bagua tags)

## Quick start

```bash
go build -o mcp-conformance .
export MCP_TOKEN=...            # never pass secrets on shared shells if avoidable
./mcp-conformance check --url https://HOST/ --token-env MCP_TOKEN --profile kiro
./mcp-conformance check --url https://HOST/ --token-env MCP_TOKEN --json --html report.html
./mcp-conformance endpoints     # known fleet endpoints, no network
go test ./...
```

Flags: `--url`, `--token`, `--token-env`, `--header 'Name: value'` (repeatable),
`--profile generic|fleet|kiro`, `--timeout`, `--tool NAME` (optional read-only
`tools/call`), `--json`, `--bagua` (print the canonical object in text mode),
`--html PATH`. Exit codes: `0` all checks passed or skipped, `1` a check
failed, `2` usage or transport error. The report is tagged `li` when every
check passes, `kan` when a check could not run (for example, no token was
given), and `xun` when any check fails. See
[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

See [`docs/`](docs/) for endpoints and architecture, [`SPEC.md`](SPEC.md) for the
reviewed build spec, and the [live demo](https://shaoyanji.github.io/mcp-conformance/).

## Bagua epistemics

Every record/report this project emits can carry the canonical tag
`[bagua:<trigram>:<bits>:<code>:<meaning>:<act>]` and JSON `bagua` object.
The oracle byte follows nixconfig `flake/bagua.nix`:
`byte = code + evidence_rank*8 + pareto_parity*64 + holds*128`.
See [`docs/TAGS.md`](docs/TAGS.md) or `bagua-grep legend` in the fleet.

| Glyph | Name | Bits | Meaning | Act |
| --- | --- | --- | --- | --- |
| ☰ | qian | 111 | full-triad-oracle | synthesize |
| ☱ | dui | 110 | structural-policy | validate |
| ☲ | li | 101 | evidenced-policy | ground |
| ☳ | zhen | 100 | policy-boundary | act |
| ☴ | xun | 011 | typed-claim | tension |
| ☵ | kan | 010 | ontology-only | uncertainty |
| ☶ | gen | 001 | epistemic-only | halt |
| ☷ | kun | 000 | ungrounded-prose | eof |

## License

MIT

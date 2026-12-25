# mcp-conformance — build spec (v3, reviewed 3x)

Status: reviewed v1 (scope), v2 (endpoints/guards/acceptance tightened), v3
(acceptance vs non-goals verified against the repo-readiness contract).
Build target: autonomous Kiro cloud session on `shaoyanji/mcp-conformance`.

## Goal
A dependency-free Go CLI + library that runs conformance checks against an MCP
Streamable-HTTP JSON-RPC 2.0 endpoint and prints a Bagua-tagged report.

## CLI contract
    mcp-conformance check --url URL [--token TOKEN] [--token-env VAR]
        [--header 'Name: value'] [--profile generic|fleet|kiro]
        [--timeout 20s] [--json] [--html PATH]
    mcp-conformance endpoints  # print the known fleet endpoint table (no network)

Checks (each returns pass/fail/skip with evidence):
1. anonymous GET `/healthz` (or `/`) returns 401 when a token is required
   (skipped with a note when the endpoint is a tailnet-bypass URL).
2. authenticated health/info returns 200 and parseable JSON containing `status`.
3. token accepted as `Authorization: Bearer`, `X-Kiro-Token` (or `X-Fleet-Token`
   when profile=fleet), and `?token=`; wrong token returns 401.
4. `POST /` `initialize` returns a JSON-RPC result with `serverInfo` or protocol
   info; `ping` returns result; `tools/list` returns a non-empty `tools` array
   where every tool has `name`, `description`, `inputSchema` (object type).
5. unknown method returns JSON-RPC error `-32601`; malformed JSON returns 400/parse error.
6. optional `tools/call` for a read-only tool named by `--tool` must not return
   `isError: true`; default skip when not provided.
7. Bagua: the report itself is annotated with `[bagua:li:101:5:evidenced-policy:ground]`
   when all required checks pass, `[bagua:kan:010:2:ontology-only:uncertainty]`
   when any check cannot run, `[bagua:xun:011:3:typed-claim:tension]` when any check fails.
   Support `--bagua` in JSON output as the canonical object.

## Output
- Human table: NAME STATUS EVIDENCE.
- `--json`: {url,checks:[{name,status,evidence}],bagua,summary:{pass,fail,skip},ok}.
- `--html PATH`: self-contained report page with trigram badges and inline CSS.
- Exit 0 all required checks pass; 1 a required check failed; 2 usage/transport error.

## Tests
Table-driven tests over `httptest.Server`: 401 vs 200, all three token forms,
tools/list shape validation, malformed JSON, wrong token, Bagua selection.


## Shared conventions (must be honored)

### Bagua epistemic annotation (bagua-greppable)
Every record, report, frame metadata and doc section MUST be taggable with the
canonical Bagua tag:

    [bagua:<trigram>:<bits>:<code>:<meaning>:<act>]

Examples: `[bagua:li:101:5:evidenced-policy:ground]`,
`[bagua:kan:010:2:ontology-only:uncertainty]`.
The JSON form is an object under key `bagua`:

    {"v":1,"trigram":"li","bits":"101","code":5,"meaning":"evidenced-policy",
     "act":"ground","evidence_tier":"eval","evidence_rank":0,
     "pareto_parity":true,"holds":true,"byte":5}

Trigram table (code = bit0 epistemics + bit1 ontology + bit2 policy):
| glyph | name | bits | code | meaning | act |
| --- | --- | --- | --- | --- | --- |
| ☰ | qian | 111 | 7 | full-triad-oracle | synthesize |
| ☱ | dui | 110 | 6 | structural-policy | validate |
| ☲ | li | 101 | 5 | evidenced-policy | ground |
| ☳ | zhen | 100 | 4 | policy-boundary | act |
| ☴ | xun | 011 | 3 | typed-claim | tension |
| ☵ | kan | 010 | 2 | ontology-only | uncertainty |
| ☶ | gen | 001 | 1 | epistemic-only | halt |
| ☷ | kun | 000 | 0 | ungrounded-prose | eof |

Oracle byte (from nixconfig flake/bagua.nix):
`byte = code + evidence_rank*8 + (pareto_parity ? 64 : 0) + (holds ? 128 : 0)`.

Guard rules used by any validator:
- qian (☰ synthesize) requires prior li or dui, and NO active kan or xun.
- xun (☴ tension) requires a typed blocker and blocks qian until cleared.
- kan (☵ uncertainty) requires an explicit gap, blocks qian and zhen (act)
  until cleared by li with proof or gen (halt).
- zhen (☳ act) requires li or a recorded dry-run, and is blocked by kan.
- gen (☶ halt) requires a stop reason.
- dui (☱ validate) requires a target reference.
- li (☲ ground) requires provenance (exact output, diff, sha or file:line).
- kun (☷ eof) is out-of-band transport only and is never a semantic claim.
- Fan-in precedence (defensive beats forward): gen > xun > kan > dui > zhen > li > qian > kun.
- A stale ref/HEAD downgrades the current posture to kan and forces dui.

### xs (cross.stream) endpoint contract (cablehead/xs)
The store HTTP API is exposed on a Unix socket (`./store/sock`) or TCP/iroh:
- `GET /` — cat stream. Query: `follow` (`true` or heartbeat ms), `new`, `after`,
  `from`, `limit`, `last`, `topic`, `with-timestamp`. NDJSON by default; SSE when
  `Accept: text/event-stream`. Topic globs: `prefix.*`, `*`, comma list.
- `POST /append/{topic}` — append frame body; optional `?ttl=forever|ephemeral|time:<ms>|last:<n>`;
  header `xs-meta: base64(JSON)`. Returns frame JSON.
- `POST /append-batch` — NDJSON lines `{topic,meta?,ttl?,hash?}`, max 1024 frames,
  all-or-nothing, commit together.
- `GET /{id}` — get one frame by SCRU128 id (404 when absent).
- `DELETE /{id}` — remove a frame (204); clients should refuse this in append-only modes.
- `GET /last[/{topic}]` — newest frame(s); `last=<n>` returns NDJSON.
- `POST /cas` — store content, returns content hash; `GET /cas/{hash}` — fetch raw content.
- `POST /gc`, `POST /import`, `POST /eval` (Nushell), `GET /version`.
Topics: `[A-Za-z_][A-Za-z0-9_.-]*`, max 255 bytes, no `..`, no trailing dot.
`xs.*` is runtime-owned (`xs.actor.*`, `xs.service.*`, `xs.action.*`, `xs.module.*`,
`xs.threshold`, `xs.pulse`, `xs.lagged`). Runtime-owned topics use the 9-event
lifecycle vocabulary (`create`, `active`, `term`, `fin.*`).
A follower that lags receives `xs.lagged` with `{skipped:N}`; resume with `after=<last id>`.

### Repo readiness contract
- README.md with badges, one-paragraph purpose, quickstart, docs links, demo link.
- docs/ with at least ARCHITECTURE.md and ENDPOINTS.md (or equivalent).
- site/index.html: self-contained static demo (no external JS/CDN), works on GitHub Pages.
- .github/workflows/ci.yml: language toolchain check (go vet ./... && go test ./... for Go).
- .github/workflows/pages.yml: deploy ./site to GitHub Pages.
- MIT LICENSE, .gitignore, Makefile is optional.
- No secrets, no personal hostnames hard-coded as required defaults.
- Do NOT run heavy builds locally on the fleet hosts; CI/cloud sandbox only.

## Build rules for Kiro
Implement the project completely against this SPEC.md. Keep the Go module
dependency-free (standard library only; YAML/JSON handled with JSON, or a tiny
hand parser — no external modules; `go.mod` with `go 1.23` is fine). Write unit
tests for all pure logic. Run `go vet ./...` and `go test ./...` inside the Kiro
cloud sandbox. Commit everything to `main` and push. Keep README/site accurate;
update them if implementation details differ. Do not add claims you did not test.
Report: files changed, commands run, test output summary.


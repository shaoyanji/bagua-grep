# bagua-grep — build spec (v3, reviewed 3x)

Status: reviewed v1 (scope), v2 (endpoints/guards/acceptance tightened), v3
(acceptance vs non-goals verified against the repo-readiness contract).
Build target: autonomous Kiro cloud session on `shaoyanji/bagua-grep`.

## Goal
A dependency-free Go CLI that makes Bagua epistemics greppable and auditable in
files, docs, JSON/NDJSON (xs frames) and stdin. It finds canonical tags,
glyphs, trigram names, bit patterns and JSON `bagua` objects, and validates
guard transitions in ordered traces.

## CLI
    bagua-grep scan PATH... [--pattern P] [--only valid|invalid|all]
                           [--format text|json|ndjson|toon] [--recursive]
                           [--include GLOB] [--stdin]
    bagua-grep validate [FILE] [--format text|json]   # ordered Bagua trace check
    bagua-grep annotate --trigram NAME [--byte N] [--holds=bool]
    bagua-grep legend [--json]
    bagua-grep xs FRAME.json|ndjson  # extract bagua from xs frame meta; same scan engine

## Recognition
Match any of:
- canonical tag `[bagua:<name|glyph>:<bits>:<code>:<meaning>:<act>]`
- glyph characters ☰☱☲☳☴☵☶☷
- `bagua:<name>` or `"trigram":"<name>"` or `trigram: <name>`
- JSON object `"bagua": { ... }` in NDJSON frames (including xs `meta.bagua`)
Each match normalizes to the trigger table. Validate conflicts: a tag whose
name/bits/code disagree is flagged `mismatch` (invalid).
`annotate` prints the canonical tag with oracle byte computed from
`--byte` or derived defaults (code + evidence_rank*8 + pareto_parity*64 + holds*128).

## Trace validation (`validate`)
Input lines each carrying one Bagua tag (or JSON `bagua` object), in order.
Maintain active uncertainty (kan) and tension (xun) state:
- qian allowed only if (li or dui seen since last reset) and no active kan/xun.
- xun opens tension and blocks qian until cleared by a resolution record
  (a later li or gen after the xun); requires non-empty blocker detail (`--strict`).
- kan opens uncertainty; blocks zhen and qian until cleared by li (with proof)
  or gen; kan during active kan is allowed (still uncertain).
- zhen requires li or a line containing `dry-run`; blocked by active kan.
- gen clears active kan/xun (halt) when a stop_reason is present.
- dui requires a target reference (word containing `:`, `http`, `/`, or path).
- kun/eof is out-of-band only: it never changes semantic state and is reported
  separately, not as a claim.
Fan-in precedence for a trace summary: gen > xun > kan > dui > zhen > li > qian > kun.
Exit codes: 0 no violations, 1 violations found, 2 usage.

## Library
Export `ParseTag`, `Scan`, `ValidateTrace`, `OracleByte`, `Legend` with unit
tests for every trigram, mismatch, each guard, fan-in order, and xs frame meta.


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


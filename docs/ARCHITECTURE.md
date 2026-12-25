# Architecture

bagua-grep is a Go CLI plus a library, standard library only, no network access.

    main.go            CLI: argument parsing, file walking, output formats
    bagua/legend.go    trigram table, Lookup, OracleByte, FanIn
    bagua/tag.go       Tag, NewTag, ParseTag (canonical tag parsing, mismatch checks)
    bagua/scan.go      Scan (text + JSON/NDJSON/xs frames), Filter
    bagua/trace.go     ValidateTrace (guard state machine)

## Recognition (`bagua.Scan`)

Each line is examined once. A line that is a JSON object with a `bagua` object
(top level or under `meta`) yields one `json` finding per object, and nothing
else from that line. Any other line is matched as text, in this order, with
overlapping matches dropped:

1. canonical tag `[bagua:<name|glyph>:<bits>:<code>:<meaning>:<act>]` (kind `tag`)
2. `bagua:<name>`, `"trigram":"<name>"`, `trigram: <name>` (kind `name`)
3. glyphs ☰☱☲☳☴☵☶☷ (kind `glyph`)

Template tags whose name starts with `<` (as in documentation) are ignored.

Statuses: `ok`, `mismatch` (name, bits, code, meaning or act disagree with the
table; for JSON only the keys present are compared), and `unknown` (name is not
a trigram). Everything except `ok` is invalid.

The JSON `byte` field is not cross-checked. The example object in SPEC.md
(`byte` 5 with `pareto_parity` and `holds` true) does not satisfy the oracle
byte formula, so enforcing it would flag the spec's own example.

`bagua-grep xs` uses the same engine with `Options{XS: true}`: only JSON
frames are considered, and a single pretty-printed JSON frame is accepted.

## Trace validation (`bagua.ValidateTrace`)

The first match on each line is one event. Lines without a match are counted as
skipped. State: active `kan`, active `xun`, "grounded" (li or dui since the last
reset), `li` seen, dry-run seen, and "needs dui" after a stale ref.

| Trigram | Rule |
| --- | --- |
| qian | needs grounding; blocked by active kan and by active xun; consumes grounding (a reset) |
| xun | opens tension; cleared by a later li, or by gen with a stop_reason |
| kan | opens uncertainty (repeat allowed); cleared by li with provenance, or gen with a stop_reason |
| zhen | needs a li since the last reset, or a line containing `dry-run`; blocked by active kan |
| gen | with a stop_reason: clears kan and xun and resets grounding. Without one: no effect |
| dui | needs a target (a word containing `:` or `/` or `http`, or a `target` field); a valid dui grounds |
| li | grounds; always clears xun; clears kan only with provenance (`file:line`, a 7-40 char hex sha, or the words output, diff, sha, proof, provenance, or a `proof`/`provenance`/`sha` field) |
| kun | out of band: listed separately, never changes state |

`--strict` adds: xun needs blocker detail, kan needs a gap, li needs provenance,
gen needs a stop_reason. A stop_reason is the text `stop_reason=...`,
`stop_reason: ...` or `reason: ...`, or a JSON `stop_reason` field.

A line containing `stale ref`, `stale-ref`, `stale HEAD` (any case) downgrades
to kan, drops grounding and requires a dui before the next qian.

For JSON lines, detail comes from the keys blocker, gap, detail, target, proof,
provenance, sha, stop_reason, reason, note, text, msg and message, read from the
`bagua` object, the frame and its `meta`.

The summary is the fan-in winner over semantic events:
gen > xun > kan > dui > zhen > li > qian > kun (kun only when there are no
other events).

## Exit codes

0 clean, 1 invalid findings (`scan`, `xs`) or guard violations (`validate`),
2 usage or I/O error (also wins over 1).

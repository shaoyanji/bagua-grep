# bagua-grep

![banner](assets/banner.png)


**Grep the eight trigrams — in files, docs and xs frames.**

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go)](https://go.dev/)
[![CI](https://github.com/shaoyanji/bagua-grep/actions/workflows/ci.yml/badge.svg)](https://github.com/shaoyanji/bagua-grep/actions/workflows/ci.yml)
[![Pages](https://github.com/shaoyanji/bagua-grep/actions/workflows/pages.yml/badge.svg)](https://github.com/shaoyanji/bagua-grep/actions/workflows/pages.yml)
[![demo](https://img.shields.io/badge/demo-GitHub%20Pages-58a6ff)](https://shaoyanji.github.io/bagua-grep/)
[![spec](https://img.shields.io/badge/spec-SPEC.md-blue)](SPEC.md)

Bagua-greppable search and guard validator across files and xs frames

## Quick start

```bash
go build -o bagua-grep .          # Go 1.23+, standard library only
./bagua-grep legend               # the eight trigrams
./bagua-grep scan docs/ README.md --recursive --only invalid
./bagua-grep annotate --trigram li --rank 2 --holds   # [bagua:li:101:5:evidenced-policy:ground] byte=149
./bagua-grep xs frames.ndjson     # bagua / meta.bagua objects in xs frames
printf '%s\n' '[bagua:qian:111:7:full-triad-oracle:synthesize]' | ./bagua-grep validate
go vet ./... && go test ./... -count=1
```

Commands: `scan`, `validate`, `annotate`, `legend`, `xs`. Exit codes: 0 clean,
1 invalid findings or guard violations, 2 usage or I/O error. Rules and details
are in [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

See [`docs/`](docs/) for endpoints and architecture, [`SPEC.md`](SPEC.md) for the
reviewed build spec, and the [live demo](https://shaoyanji.github.io/bagua-grep/).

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

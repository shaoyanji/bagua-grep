# Canonical Bagua tags (bagua-greppable)

Tag: `[bagua:<trigram>:<bits>:<code>:<meaning>:<act>]`

| Glyph | Name | Bits | Code | Meaning | Act |
| --- | --- | --- | --- | --- | --- |
| ☰ | qian | 111 | 7 | full-triad-oracle | synthesize |
| ☱ | dui | 110 | 6 | structural-policy | validate |
| ☲ | li | 101 | 5 | evidenced-policy | ground |
| ☳ | zhen | 100 | 4 | policy-boundary | act |
| ☴ | xun | 011 | 3 | typed-claim | tension |
| ☵ | kan | 010 | 2 | ontology-only | uncertainty |
| ☶ | gen | 001 | 1 | epistemic-only | halt |
| ☷ | kun | 000 | 0 | ungrounded-prose | eof |

Grep examples:

    bagua-grep scan docs/ --pattern li
    rg '\[bagua:li:' .
    rg '☲' .
    bagua-grep xs frames.ndjson
    bagua-grep validate trace.log --strict

Oracle byte: `code + evidence_rank*8 + pareto_parity*64 + holds*128`.

    bagua-grep annotate --trigram li --rank 2 --holds   # byte=149
    bagua-grep annotate --trigram li --byte 133          # derives parity/holds/rank from the byte

// Package bagua implements recognition, normalization and guard validation of
// Bagua epistemic annotations. It depends only on the Go standard library.
package bagua

import "strings"

// Trigram is one row of the trigram table.
type Trigram struct {
	Glyph   string `json:"glyph"`
	Name    string `json:"name"`
	Bits    string `json:"bits"`
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
	Act     string `json:"act"`
}

var table = []Trigram{
	{"☰", "qian", "111", 7, "full-triad-oracle", "synthesize"},
	{"☱", "dui", "110", 6, "structural-policy", "validate"},
	{"☲", "li", "101", 5, "evidenced-policy", "ground"},
	{"☳", "zhen", "100", 4, "policy-boundary", "act"},
	{"☴", "xun", "011", 3, "typed-claim", "tension"},
	{"☵", "kan", "010", 2, "ontology-only", "uncertainty"},
	{"☶", "gen", "001", 1, "epistemic-only", "halt"},
	{"☷", "kun", "000", 0, "ungrounded-prose", "eof"},
}

// Legend returns a copy of the trigram table in canonical order (qian..kun).
func Legend() []Trigram {
	out := make([]Trigram, len(table))
	copy(out, table)
	return out
}

// Lookup resolves a trigram by name (case-insensitive) or glyph.
func Lookup(s string) (Trigram, bool) {
	s = strings.TrimSpace(s)
	l := strings.ToLower(s)
	for _, t := range table {
		if t.Name == l || t.Glyph == s {
			return t, true
		}
	}
	return Trigram{}, false
}

// OracleByte computes code + evidence_rank*8 + (parity?64:0) + (holds?128:0).
func OracleByte(code, evidenceRank int, paretoParity, holds bool) int {
	b := code + evidenceRank*8
	if paretoParity {
		b += 64
	}
	if holds {
		b += 128
	}
	return b
}

// precedence lists trigrams from strongest to weakest for fan-in.
var precedence = []string{"gen", "xun", "kan", "dui", "zhen", "li", "qian", "kun"}

// FanIn returns the winning trigram name under the precedence
// gen > xun > kan > dui > zhen > li > qian > kun, or "" when names has no
// known trigram.
func FanIn(names []string) string {
	have := map[string]bool{}
	for _, n := range names {
		have[strings.ToLower(n)] = true
	}
	for _, p := range precedence {
		if have[p] {
			return p
		}
	}
	return ""
}

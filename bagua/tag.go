package bagua

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Sentinel errors returned (wrapped) by ParseTag.
var (
	ErrMalformed = errors.New("malformed bagua tag")
	ErrUnknown   = errors.New("unknown trigram")
	ErrMismatch  = errors.New("mismatch")
)

// Tag is the JSON/Go form of a Bagua annotation.
type Tag struct {
	V            int    `json:"v"`
	Trigram      string `json:"trigram"`
	Bits         string `json:"bits"`
	Code         int    `json:"code"`
	Meaning      string `json:"meaning"`
	Act          string `json:"act"`
	EvidenceTier string `json:"evidence_tier,omitempty"`
	EvidenceRank int    `json:"evidence_rank"`
	ParetoParity bool   `json:"pareto_parity"`
	Holds        bool   `json:"holds"`
	Byte         int    `json:"byte"`
}

// String renders the canonical tag [bagua:<trigram>:<bits>:<code>:<meaning>:<act>].
func (t Tag) String() string {
	return fmt.Sprintf("[bagua:%s:%s:%d:%s:%s]", t.Trigram, t.Bits, t.Code, t.Meaning, t.Act)
}

// NewTag builds a consistent Tag for a trigram name or glyph. evidenceRank must
// be in 0..7 (it occupies three bits of the oracle byte).
func NewTag(name string, evidenceRank int, paretoParity, holds bool, tier string) (Tag, error) {
	tr, ok := Lookup(name)
	if !ok {
		return Tag{}, fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	if evidenceRank < 0 || evidenceRank > 7 {
		return Tag{}, fmt.Errorf("evidence_rank %d out of range 0..7", evidenceRank)
	}
	return Tag{
		V: 1, Trigram: tr.Name, Bits: tr.Bits, Code: tr.Code, Meaning: tr.Meaning, Act: tr.Act,
		EvidenceTier: tier, EvidenceRank: evidenceRank, ParetoParity: paretoParity, Holds: holds,
		Byte: OracleByte(tr.Code, evidenceRank, paretoParity, holds),
	}, nil
}

const tagPattern = `\[bagua:([^:\]\s]+):([^:\]\s]*):([^:\]\s]*):([^:\]\s]*):([^:\]\s]*)\]`

var (
	tagRe      = regexp.MustCompile(tagPattern)
	tagExactRe = regexp.MustCompile(`^` + tagPattern + `$`)
)

// ParseTag parses a canonical tag. The returned Tag holds the fields as written
// (with the trigram resolved to its name). The error wraps ErrMalformed,
// ErrUnknown or ErrMismatch; on ErrMismatch the Tag is still populated.
func ParseTag(s string) (Tag, error) {
	m := tagExactRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Tag{}, fmt.Errorf("%w: %q", ErrMalformed, s)
	}
	return tagFromMatch(m)
}

func tagFromMatch(m []string) (Tag, error) {
	tr, ok := Lookup(m[1])
	if !ok {
		return Tag{}, fmt.Errorf("%w: %q", ErrUnknown, m[1])
	}
	t := Tag{V: 1, Trigram: tr.Name, Bits: m[2], Meaning: m[4], Act: m[5]}
	code, err := strconv.Atoi(m[3])
	if err == nil {
		t.Code = code
	}
	t.Byte = t.Code
	probs := checkFields(tr, map[string]string{"bits": m[2], "code": m[3], "meaning": m[4], "act": m[5]})
	if len(probs) > 0 {
		return t, fmt.Errorf("%w: %s", ErrMismatch, strings.Join(probs, "; "))
	}
	return t, nil
}

// checkFields compares the provided fields (only those present) to the table row.
func checkFields(tr Trigram, got map[string]string) []string {
	var probs []string
	if v, ok := got["bits"]; ok && v != tr.Bits {
		probs = append(probs, fmt.Sprintf("bits %q != %q for %s", v, tr.Bits, tr.Name))
	}
	if v, ok := got["code"]; ok {
		if n, err := strconv.Atoi(v); err != nil || n != tr.Code {
			probs = append(probs, fmt.Sprintf("code %q != %d for %s", v, tr.Code, tr.Name))
		}
	}
	if v, ok := got["meaning"]; ok && v != tr.Meaning {
		probs = append(probs, fmt.Sprintf("meaning %q != %q for %s", v, tr.Meaning, tr.Name))
	}
	if v, ok := got["act"]; ok && v != tr.Act {
		probs = append(probs, fmt.Sprintf("act %q != %q for %s", v, tr.Act, tr.Name))
	}
	return probs
}

package bagua

import (
	"io"
	"regexp"
	"strings"
)

// Violation rule identifiers.
const (
	RuleMismatch        = "mismatch"
	RuleQianNoGround    = "qian-without-ground"
	RuleQianKan         = "qian-blocked-by-kan"
	RuleQianXun         = "qian-blocked-by-xun"
	RuleQianNeedsDui    = "qian-needs-dui-after-stale-ref"
	RuleZhenNoGround    = "zhen-without-ground"
	RuleZhenKan         = "zhen-blocked-by-kan"
	RuleDuiNoTarget     = "dui-missing-target"
	RuleXunNoBlocker    = "xun-missing-blocker"     // strict only
	RuleKanNoGap        = "kan-missing-gap"         // strict only
	RuleLiNoProvenance  = "li-missing-provenance"   // strict only
	RuleGenNoStopReason = "gen-missing-stop-reason" // strict only
)

// TraceOptions configures ValidateTrace.
type TraceOptions struct {
	// Strict additionally requires a blocker detail on xun, a gap on kan,
	// provenance on li and a stop_reason on gen.
	Strict bool
}

// Event is one semantic (non-kun) record of a trace.
type Event struct {
	Line    int    `json:"line"`
	Trigram string `json:"trigram"`
}

// Violation is a broken guard rule.
type Violation struct {
	Line    int    `json:"line"`
	Trigram string `json:"trigram"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// TraceResult is the outcome of ValidateTrace.
type TraceResult struct {
	Events     []Event     `json:"events"`
	Violations []Violation `json:"violations"`
	// OutOfBand lists the line numbers of kun (eof) records. They never
	// change semantic state and are not counted as claims.
	OutOfBand []int `json:"out_of_band"`
	// Skipped counts lines carrying no Bagua tag.
	Skipped int `json:"skipped"`
	// Summary is the fan-in winner (gen > xun > kan > dui > zhen > li > qian > kun).
	Summary string `json:"summary"`
}

var (
	provenanceRe = regexp.MustCompile(`(?i)(\b[\w./-]+:\d+\b|\b[0-9a-f]{7,40}\b|\b(diff|output|sha|proof|provenance)\b)`)
	stopReasonRe = regexp.MustCompile(`(?i)\b(stop[_-]?reason|reason)\s*[:=]\s*\S+`)
	dryRunRe     = regexp.MustCompile(`(?i)dry[-_]run`)
	staleRe      = regexp.MustCompile(`(?i)\bstale[-_ ](ref|head)\b`)
)

type traceState struct {
	kan, xun bool
	grounded bool // li or dui seen since last reset
	liSeen   bool
	dryRun   bool
	needDui  bool // stale ref/HEAD seen: only dui re-grounds
}

func (s *traceState) reset() {
	s.grounded, s.liSeen, s.dryRun, s.needDui = false, false, false, false
}

// ValidateTrace checks an ordered trace: one Bagua tag (or JSON bagua object)
// per line; lines without a tag are skipped. The first match on a line is used.
//
// "Reset" (for qian's "li or dui seen since last reset") happens at the start
// of the trace, after each qian, and on a gen that carries a stop_reason.
func ValidateTrace(r io.Reader, o TraceOptions) (TraceResult, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return TraceResult{}, err
	}
	res := TraceResult{Events: []Event{}, Violations: []Violation{}, OutOfBand: []int{}}
	var st traceState
	var names []string

	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimRight(raw, "\r")
		fs := scanLine(line, n, "", Options{})
		if len(fs) == 0 {
			if strings.TrimSpace(line) != "" {
				res.Skipped++
			}
			continue
		}
		f := fs[0]
		viol := func(rule, msg string) {
			res.Violations = append(res.Violations, Violation{Line: n, Trigram: f.Trigram, Rule: rule, Message: msg})
		}
		if !f.Valid() {
			viol(RuleMismatch, f.Detail)
			continue
		}
		if f.Trigram == "kun" {
			res.OutOfBand = append(res.OutOfBand, n)
			continue
		}
		res.Events = append(res.Events, Event{Line: n, Trigram: f.Trigram})
		names = append(names, f.Trigram)

		text := f.Text
		if f.Kind != KindJSON {
			text = strings.TrimSpace(line[:f.Start] + " " + line[f.End:])
		} else {
			var parts []string
			for _, k := range detailKeys {
				if v := f.Fields[k]; v != "" {
					parts = append(parts, k+"="+v)
				}
			}
			text = strings.Join(parts, " ")
		}
		field := func(keys ...string) string {
			for _, k := range keys {
				if v := f.Fields[k]; v != "" {
					return v
				}
			}
			return ""
		}
		hasDryRun := dryRunRe.MatchString(line)

		switch f.Trigram {
		case "qian":
			if !st.grounded {
				viol(RuleQianNoGround, "qian requires a prior li or dui since the last reset")
			}
			if st.kan {
				viol(RuleQianKan, "qian blocked by active kan (uncertainty)")
			}
			if st.xun {
				viol(RuleQianXun, "qian blocked by active xun (tension)")
			}
			if st.needDui && st.grounded {
				viol(RuleQianNeedsDui, "stale ref/HEAD forces a dui before qian")
			}
			st.reset()
		case "xun":
			st.xun = true
			if o.Strict && field("blocker", "detail") == "" && strings.TrimSpace(text) == "" {
				viol(RuleXunNoBlocker, "xun requires a typed blocker detail")
			}
		case "kan":
			st.kan = true
			if o.Strict && field("gap", "detail") == "" && strings.TrimSpace(text) == "" {
				viol(RuleKanNoGap, "kan requires an explicit gap")
			}
		case "zhen":
			if hasDryRun {
				st.dryRun = true
			}
			if st.kan {
				viol(RuleZhenKan, "zhen blocked by active kan (uncertainty)")
			}
			if !st.liSeen && !st.dryRun {
				viol(RuleZhenNoGround, "zhen requires li or a recorded dry-run")
			}
		case "gen":
			if field("stop_reason") != "" || stopReasonRe.MatchString(text) {
				st.kan, st.xun = false, false
				st.reset()
			} else if o.Strict {
				viol(RuleGenNoStopReason, "gen requires a stop_reason; without one it clears nothing")
			}
		case "dui":
			if hasTarget(field("target"), text) {
				st.grounded = true
				st.needDui = false
			} else {
				viol(RuleDuiNoTarget, "dui requires a target reference")
			}
		case "li":
			st.grounded, st.liSeen = true, true
			st.xun = false
			if field("proof", "provenance", "sha") != "" || provenanceRe.MatchString(text) {
				st.kan = false
			} else if o.Strict {
				viol(RuleLiNoProvenance, "li requires provenance (output, diff, sha or file:line)")
			}
		}

		if staleRe.MatchString(line) {
			st.kan = true
			st.grounded, st.liSeen = false, false
			st.needDui = true
		}
	}
	res.Summary = FanIn(names)
	if res.Summary == "" && len(res.OutOfBand) > 0 {
		res.Summary = "kun"
	}
	return res, nil
}

func hasTarget(field, text string) bool {
	if field != "" {
		return true
	}
	for _, w := range strings.Fields(text) {
		lw := strings.ToLower(w)
		if strings.Contains(w, ":") || strings.Contains(w, "/") || strings.Contains(lw, "http") {
			return true
		}
	}
	return false
}

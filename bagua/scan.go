package bagua

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Finding statuses. Only StatusOK is valid.
const (
	StatusOK       = "ok"
	StatusMismatch = "mismatch"
	StatusUnknown  = "unknown"
)

// Finding kinds.
const (
	KindTag   = "tag"   // canonical [bagua:...] tag
	KindGlyph = "glyph" // ☰..☷
	KindName  = "name"  // bagua:<name>, "trigram":"<name>", trigram: <name>
	KindJSON  = "json"  // JSON bagua object (top-level or meta.bagua)
)

// Finding is one normalized match.
type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	Kind    string `json:"kind"`
	Trigram string `json:"trigram"`
	Glyph   string `json:"glyph,omitempty"`
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Text    string `json:"text"`
	Topic   string `json:"topic,omitempty"`
	ID      string `json:"id,omitempty"`

	// Start and End are byte offsets of the match within its line (text kinds).
	Start int `json:"-"`
	End   int `json:"-"`
	// Fields holds detail keys (blocker, gap, target, ...) of JSON findings.
	Fields map[string]string `json:"-"`
}

// Valid reports whether the finding is consistent with the trigram table.
func (f Finding) Valid() bool { return f.Status == StatusOK }

// Options configures Scan.
type Options struct {
	// XS restricts matching to JSON frames: only bagua objects in frame
	// meta (or top-level) are reported; text matching is skipped. A single
	// pretty-printed JSON frame is accepted as well as NDJSON.
	XS bool
}

var (
	bareRe     = regexp.MustCompile(`\bbagua:([A-Za-z]+)`)
	jsonTrigRe = regexp.MustCompile(`"trigram"\s*:\s*"([^"]*)"`)
	proseRe    = regexp.MustCompile(`\btrigram:\s*([A-Za-z]+)`)
)

// Scan reads r and returns every Bagua finding, ordered by line then column.
// name is recorded in Finding.File.
func Scan(r io.Reader, name string, opts Options) ([]Finding, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if opts.XS {
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
			return scanLine(string(trimmed), 1, name, opts), nil
		}
	}
	var out []Finding
	for i, line := range strings.Split(string(data), "\n") {
		out = append(out, scanLine(strings.TrimRight(line, "\r"), i+1, name, opts)...)
	}
	return out, nil
}

func scanLine(line string, n int, file string, o Options) []Finding {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "{") && json.Valid([]byte(trimmed)) {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.UseNumber()
		var obj map[string]any
		if dec.Decode(&obj) == nil {
			if fs := frameFindings(obj, trimmed, n, file); len(fs) > 0 || o.XS {
				return fs
			}
		}
	}
	if o.XS {
		return nil
	}
	return scanText(line, n, file)
}

func frameFindings(obj map[string]any, text string, n int, file string) []Finding {
	topic, _ := obj["topic"].(string)
	id, _ := obj["id"].(string)
	meta, _ := obj["meta"].(map[string]any)
	var cands []map[string]any
	if b, ok := obj["bagua"].(map[string]any); ok {
		cands = append(cands, b)
	}
	if meta != nil {
		if b, ok := meta["bagua"].(map[string]any); ok {
			cands = append(cands, b)
		}
	}
	var out []Finding
	for _, b := range cands {
		f := jsonFinding(b)
		f.File, f.Line, f.Col, f.Kind, f.Text, f.Topic, f.ID = file, n, 1, KindJSON, text, topic, id
		f.Fields = collectFields(b, obj, meta)
		out = append(out, f)
	}
	return out
}

var detailKeys = []string{"blocker", "gap", "detail", "target", "proof", "provenance", "sha",
	"stop_reason", "reason", "note", "text", "msg", "message"}

func collectFields(maps ...map[string]any) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for _, k := range detailKeys {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				if _, dup := out[k]; !dup {
					out[k] = strings.TrimSpace(s)
				}
			}
		}
	}
	return out
}

func jsonFinding(b map[string]any) Finding {
	name, _ := b["trigram"].(string)
	f := Finding{Trigram: strings.ToLower(name), Status: StatusOK}
	tr, ok := Lookup(name)
	if !ok {
		f.Status = StatusUnknown
		if name == "" {
			f.Detail = "missing trigram"
		} else {
			f.Detail = "unknown trigram " + name
		}
		return f
	}
	f.Trigram, f.Glyph = tr.Name, tr.Glyph
	got := map[string]string{}
	for _, k := range []string{"bits", "code", "meaning", "act"} {
		v, present := b[k]
		if !present {
			continue
		}
		switch x := v.(type) {
		case string:
			got[k] = x
		case json.Number:
			got[k] = x.String()
		default:
			got[k] = "?"
		}
	}
	if probs := checkFields(tr, got); len(probs) > 0 {
		f.Status = StatusMismatch
		f.Detail = strings.Join(probs, "; ")
	}
	return f
}

type span struct{ s, e int }

func overlaps(used []span, s, e int) bool {
	for _, u := range used {
		if s < u.e && u.s < e {
			return true
		}
	}
	return false
}

func scanText(line string, n int, file string) []Finding {
	var out []Finding
	var used []span
	add := func(s, e int, kind string, tr Trigram, known bool, raw, status, detail string) {
		if overlaps(used, s, e) {
			return
		}
		used = append(used, span{s, e})
		f := Finding{File: file, Line: n, Col: utf8.RuneCountInString(line[:s]) + 1, Kind: kind,
			Trigram: tr.Name, Glyph: tr.Glyph, Status: status, Detail: detail, Text: line[s:e], Start: s, End: e}
		if !known {
			f.Trigram = strings.ToLower(raw)
		}
		out = append(out, f)
	}
	for _, m := range tagRe.FindAllStringSubmatchIndex(line, -1) {
		sub := make([]string, 6)
		for i := range sub {
			sub[i] = line[m[2*i]:m[2*i+1]]
		}
		if strings.HasPrefix(sub[1], "<") {
			continue // documentation template such as [bagua:<trigram>:...]
		}
		t, err := tagFromMatch(sub)
		tr, known := Lookup(sub[1])
		switch {
		case errors.Is(err, ErrUnknown):
			add(m[0], m[1], KindTag, tr, false, sub[1], StatusUnknown, err.Error())
		case errors.Is(err, ErrMismatch):
			add(m[0], m[1], KindTag, tr, known, sub[1], StatusMismatch, strings.TrimPrefix(err.Error(), "mismatch: "))
		default:
			add(m[0], m[1], KindTag, tr, known, t.Trigram, StatusOK, "")
		}
	}
	for _, m := range bareRe.FindAllStringSubmatchIndex(line, -1) {
		if tr, ok := Lookup(line[m[2]:m[3]]); ok {
			add(m[0], m[1], KindName, tr, true, "", StatusOK, "")
		}
	}
	for _, m := range jsonTrigRe.FindAllStringSubmatchIndex(line, -1) {
		raw := line[m[2]:m[3]]
		if strings.HasPrefix(raw, "<") {
			continue
		}
		if tr, ok := Lookup(raw); ok {
			add(m[0], m[1], KindName, tr, true, "", StatusOK, "")
		} else {
			add(m[0], m[1], KindName, Trigram{}, false, raw, StatusUnknown, "unknown trigram "+raw)
		}
	}
	for _, m := range proseRe.FindAllStringSubmatchIndex(line, -1) {
		if tr, ok := Lookup(line[m[2]:m[3]]); ok {
			add(m[0], m[1], KindName, tr, true, "", StatusOK, "")
		}
	}
	for _, tr := range table {
		for from := 0; ; {
			i := strings.Index(line[from:], tr.Glyph)
			if i < 0 {
				break
			}
			s := from + i
			add(s, s+len(tr.Glyph), KindGlyph, tr, true, "", StatusOK, "")
			from = s + len(tr.Glyph)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// Filter keeps findings by validity ("valid", "invalid" or "all") and, when
// pattern is non-nil, by a match against the trigram name, glyph or text.
func Filter(fs []Finding, only string, pattern *regexp.Regexp) []Finding {
	var out []Finding
	for _, f := range fs {
		switch only {
		case "valid":
			if !f.Valid() {
				continue
			}
		case "invalid":
			if f.Valid() {
				continue
			}
		}
		if pattern != nil && !(pattern.MatchString(f.Trigram) || (f.Glyph != "" && pattern.MatchString(f.Glyph)) || pattern.MatchString(f.Text)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

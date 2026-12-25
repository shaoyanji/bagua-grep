package bagua

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestLegendEveryTrigram(t *testing.T) {
	want := map[string]struct {
		glyph, bits string
		code        int
		meaning     string
		act         string
	}{
		"qian": {"☰", "111", 7, "full-triad-oracle", "synthesize"},
		"dui":  {"☱", "110", 6, "structural-policy", "validate"},
		"li":   {"☲", "101", 5, "evidenced-policy", "ground"},
		"zhen": {"☳", "100", 4, "policy-boundary", "act"},
		"xun":  {"☴", "011", 3, "typed-claim", "tension"},
		"kan":  {"☵", "010", 2, "ontology-only", "uncertainty"},
		"gen":  {"☶", "001", 1, "epistemic-only", "halt"},
		"kun":  {"☷", "000", 0, "ungrounded-prose", "eof"},
	}
	lg := Legend()
	if len(lg) != 8 {
		t.Fatalf("legend has %d rows", len(lg))
	}
	for _, tr := range lg {
		w := want[tr.Name]
		if tr.Glyph != w.glyph || tr.Bits != w.bits || tr.Code != w.code || tr.Meaning != w.meaning || tr.Act != w.act {
			t.Errorf("%s: got %+v", tr.Name, tr)
		}
		// code is the integer value of the bits
		var v int
		fmt.Sscanf(tr.Bits, "%b", &v)
		if v != tr.Code {
			t.Errorf("%s: bits %s != code %d", tr.Name, tr.Bits, tr.Code)
		}
		for _, key := range []string{tr.Name, tr.Glyph, strings.ToUpper(tr.Name)} {
			if got, ok := Lookup(key); !ok || got != tr {
				t.Errorf("Lookup(%q) = %v,%v", key, got, ok)
			}
		}
		// canonical tag round trip, by name and by glyph
		canon := fmt.Sprintf("[bagua:%s:%s:%d:%s:%s]", tr.Name, tr.Bits, tr.Code, tr.Meaning, tr.Act)
		for _, s := range []string{canon, strings.Replace(canon, tr.Name, tr.Glyph, 1)} {
			tag, err := ParseTag(s)
			if err != nil || tag.Trigram != tr.Name || tag.String() != canon {
				t.Errorf("ParseTag(%q) = %v, %v", s, tag, err)
			}
		}
	}
	lg[0].Name = "x"
	if Legend()[0].Name != "qian" {
		t.Error("Legend must return a copy")
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("unexpected lookup")
	}
}

func TestOracleByte(t *testing.T) {
	cases := []struct {
		code, rank    int
		parity, holds bool
		want          int
	}{
		{5, 0, false, false, 5},
		{5, 2, false, false, 21},
		{5, 0, true, false, 69},
		{5, 0, false, true, 133},
		{7, 7, true, true, 255},
		{0, 0, false, false, 0},
	}
	for _, c := range cases {
		if got := OracleByte(c.code, c.rank, c.parity, c.holds); got != c.want {
			t.Errorf("%+v got %d", c, got)
		}
	}
}

func TestNewTag(t *testing.T) {
	tag, err := NewTag("li", 1, true, true, "eval")
	if err != nil || tag.Byte != 5+8+64+128 || tag.Bits != "101" || tag.EvidenceTier != "eval" {
		t.Fatalf("%+v %v", tag, err)
	}
	if _, err := NewTag("zzz", 0, false, false, ""); !errors.Is(err, ErrUnknown) {
		t.Errorf("want ErrUnknown, got %v", err)
	}
	if _, err := NewTag("li", 8, false, false, ""); err == nil {
		t.Error("rank 8 must fail")
	}
	if _, err := NewTag("li", -1, false, false, ""); err == nil {
		t.Error("rank -1 must fail")
	}
}

func TestParseTagErrors(t *testing.T) {
	if _, err := ParseTag("[bagua:li:101]"); !errors.Is(err, ErrMalformed) {
		t.Errorf("malformed: %v", err)
	}
	if _, err := ParseTag("[bagua:foo:101:5:a:b]"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	mism := map[string]string{
		"bits":    "[bagua:li:111:5:evidenced-policy:ground]",
		"code":    "[bagua:li:101:6:evidenced-policy:ground]",
		"codeNaN": "[bagua:li:101:x:evidenced-policy:ground]",
		"meaning": "[bagua:li:101:5:other:ground]",
		"act":     "[bagua:li:101:5:evidenced-policy:act]",
		"empty":   "[bagua:li:101:5::ground]",
	}
	for k, s := range mism {
		tag, err := ParseTag(s)
		if !errors.Is(err, ErrMismatch) {
			t.Errorf("%s: want mismatch, got %v", k, err)
		}
		if tag.Trigram != "li" {
			t.Errorf("%s: tag should still be populated: %+v", k, tag)
		}
	}
}

func scan(t *testing.T, in string, o Options) []Finding {
	t.Helper()
	fs, err := Scan(strings.NewReader(in), "f", o)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestScanText(t *testing.T) {
	in := "a [bagua:li:101:5:evidenced-policy:ground] ok\n" +
		"b [bagua:li:111:5:evidenced-policy:ground] bad\n" +
		"c ☴ tension\n" +
		"d bagua:kan and \"trigram\":\"gen\" and trigram: Zhen\n" +
		"e [bagua:foo:1:1:a:b] and \"trigram\":\"nope\"\n" +
		"plain line\n"
	fs := scan(t, in, Options{})
	type k struct {
		line int
		kind string
		tri  string
		st   string
	}
	var got []k
	for _, f := range fs {
		got = append(got, k{f.Line, f.Kind, f.Trigram, f.Status})
	}
	want := []k{
		{1, "tag", "li", "ok"},
		{2, "tag", "li", "mismatch"},
		{3, "glyph", "xun", "ok"},
		{4, "name", "kan", "ok"},
		{4, "name", "gen", "ok"},
		{4, "name", "zhen", "ok"},
		{5, "tag", "foo", "unknown"},
		{5, "name", "nope", "unknown"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if fs[1].Detail == "" || fs[1].Valid() {
		t.Errorf("mismatch detail missing: %+v", fs[1])
	}
	if fs[2].Col != 3 || fs[2].Glyph != "☴" {
		t.Errorf("glyph col (runes): %+v", fs[2])
	}
}

func TestScanNoDoubleCountInsideTag(t *testing.T) {
	// glyph as the tag name must be one finding, not tag + glyph + bare name.
	fs := scan(t, "[bagua:☲:101:5:evidenced-policy:ground]", Options{})
	if len(fs) != 1 || fs[0].Kind != KindTag || fs[0].Trigram != "li" || !fs[0].Valid() {
		t.Fatalf("%+v", fs)
	}
}

func TestScanSkipsTemplates(t *testing.T) {
	if fs := scan(t, "[bagua:<trigram>:<bits>:<code>:<meaning>:<act>] \"trigram\":\"<name>\"", Options{}); len(fs) != 0 {
		t.Fatalf("%+v", fs)
	}
}

func TestScanMultipleGlyphsAndCRLF(t *testing.T) {
	fs := scan(t, "☰☷\r\n☲\r\n", Options{})
	if len(fs) != 3 || fs[0].Trigram != "qian" || fs[1].Trigram != "kun" || fs[2].Line != 2 {
		t.Fatalf("%+v", fs)
	}
}

func TestScanJSONFrames(t *testing.T) {
	in := `{"id":"03A","topic":"agent.turn","meta":{"bagua":{"v":1,"trigram":"li","bits":"101","code":5,"meaning":"evidenced-policy","act":"ground","byte":5}}}` + "\n" +
		`{"topic":"x","bagua":{"trigram":"kan","bits":"010","code":3}}` + "\n" +
		`{"trigram":"gen"}` + "\n" +
		`{"bagua":{"bits":"1"}}` + "\n" +
		`{"bagua":{"trigram":"nope"}}` + "\n" +
		`{"note":"[bagua:xun:011:3:typed-claim:tension]"}` + "\n"
	fs := scan(t, in, Options{})
	if len(fs) != 6 {
		t.Fatalf("%d findings: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Kind != KindJSON || !f.Valid() || f.Topic != "agent.turn" || f.ID != "03A" || f.Trigram != "li" {
		t.Errorf("meta.bagua: %+v", f)
	}
	if fs[1].Status != StatusMismatch || !strings.Contains(fs[1].Detail, "code") {
		t.Errorf("code mismatch: %+v", fs[1])
	}
	if fs[2].Kind != KindName || fs[2].Trigram != "gen" {
		t.Errorf("non-bagua JSON falls back to text: %+v", fs[2])
	}
	if fs[3].Status != StatusUnknown || fs[3].Detail != "missing trigram" {
		t.Errorf("missing trigram: %+v", fs[3])
	}
	if fs[4].Status != StatusUnknown {
		t.Errorf("unknown trigram: %+v", fs[4])
	}
	if fs[5].Kind != KindTag || !fs[5].Valid() {
		t.Errorf("tag in json string: %+v", fs[5])
	}
}

func TestScanXS(t *testing.T) {
	nd := `{"topic":"a","meta":{"bagua":{"trigram":"li","bits":"101","code":5}}}` + "\n" +
		"not json ☲ bagua:li\n" +
		`{"topic":"b","meta":{"other":1}}` + "\n" +
		`{"topic":"c","text":"[bagua:li:101:5:evidenced-policy:ground]"}` + "\n"
	fs := scan(t, nd, Options{XS: true})
	if len(fs) != 1 || fs[0].Topic != "a" || fs[0].Kind != KindJSON {
		t.Fatalf("ndjson: %+v", fs)
	}
	pretty := "{\n \"id\": \"1\",\n \"meta\": {\"bagua\": {\"trigram\": \"dui\", \"bits\": \"110\", \"code\": 6}}\n}\n"
	fs = scan(t, pretty, Options{XS: true})
	if len(fs) != 1 || fs[0].Trigram != "dui" || fs[0].ID != "1" || !fs[0].Valid() {
		t.Fatalf("pretty: %+v", fs)
	}
	if fs := scan(t, "", Options{XS: true}); len(fs) != 0 {
		t.Errorf("empty: %+v", fs)
	}
}

func TestFilter(t *testing.T) {
	fs := scan(t, "[bagua:li:101:5:evidenced-policy:ground]\n[bagua:li:000:5:evidenced-policy:ground]\n☴ x\n", Options{})
	if n := len(Filter(fs, "all", nil)); n != 3 {
		t.Errorf("all: %d", n)
	}
	if n := len(Filter(fs, "valid", nil)); n != 2 {
		t.Errorf("valid: %d", n)
	}
	if n := len(Filter(fs, "invalid", nil)); n != 1 {
		t.Errorf("invalid: %d", n)
	}
	if n := len(Filter(fs, "all", regexp.MustCompile(`^li$`))); n != 2 {
		t.Errorf("pattern name: %d", n)
	}
	if n := len(Filter(fs, "all", regexp.MustCompile(`☴`))); n != 1 {
		t.Errorf("pattern glyph: %d", n)
	}
	if n := len(Filter(fs, "valid", regexp.MustCompile(`000`))); n != 0 {
		t.Errorf("pattern+only: %d", n)
	}
}

func TestFanIn(t *testing.T) {
	order := []string{"gen", "xun", "kan", "dui", "zhen", "li", "qian", "kun"}
	for i, win := range order {
		if got := FanIn(order[i:]); got != win {
			t.Errorf("FanIn(%v) = %s", order[i:], got)
		}
		// presence of weaker trigrams never changes the winner
		rev := append([]string{}, order[i:]...)
		for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
			rev[l], rev[r] = rev[r], rev[l]
		}
		if got := FanIn(rev); got != win {
			t.Errorf("FanIn reversed(%v) = %s", rev, got)
		}
	}
	if FanIn(nil) != "" || FanIn([]string{"zzz"}) != "" {
		t.Error("empty fan-in")
	}
	if FanIn([]string{"LI", "Qian"}) != "li" {
		t.Error("case-insensitive")
	}
}

func trace(t *testing.T, in string, strict bool) TraceResult {
	t.Helper()
	r, err := ValidateTrace(strings.NewReader(in), TraceOptions{Strict: strict})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rules(r TraceResult) string {
	var s []string
	for _, v := range r.Violations {
		s = append(s, fmt.Sprintf("%d:%s", v.Line, v.Rule))
	}
	return strings.Join(s, ",")
}

const (
	li   = "[bagua:li:101:5:evidenced-policy:ground]"
	dui  = "[bagua:dui:110:6:structural-policy:validate]"
	qian = "[bagua:qian:111:7:full-triad-oracle:synthesize]"
	zhen = "[bagua:zhen:100:4:policy-boundary:act]"
	xun  = "[bagua:xun:011:3:typed-claim:tension]"
	kan  = "[bagua:kan:010:2:ontology-only:uncertainty]"
	gen  = "[bagua:gen:001:1:epistemic-only:halt]"
	kun  = "[bagua:kun:000:0:ungrounded-prose:eof]"
)

func TestTraceQian(t *testing.T) {
	if r := trace(t, qian+"\n", false); rules(r) != "1:"+RuleQianNoGround {
		t.Errorf("no ground: %s", rules(r))
	}
	if r := trace(t, li+" main.go:3\n"+qian+"\n", false); rules(r) != "" {
		t.Errorf("li then qian: %s", rules(r))
	}
	if r := trace(t, dui+" see src/x.go\n"+qian+"\n", false); rules(r) != "" {
		t.Errorf("dui then qian: %s", rules(r))
	}
	// qian consumes grounding
	if r := trace(t, li+"\n"+qian+"\n"+qian+"\n", false); rules(r) != "3:"+RuleQianNoGround {
		t.Errorf("second qian: %s", rules(r))
	}
	// both blockers reported
	r := trace(t, li+"\n"+xun+" b\n"+kan+" g\n"+qian+"\n", false)
	if rules(r) != "4:"+RuleQianKan+",4:"+RuleQianXun {
		t.Errorf("blockers: %s", rules(r))
	}
}

func TestTraceXun(t *testing.T) {
	// xun blocks qian until a later li clears it
	if r := trace(t, li+"\n"+xun+" conflict\n"+qian+"\n", false); rules(r) != "3:"+RuleQianXun {
		t.Errorf("blocked: %s", rules(r))
	}
	if r := trace(t, li+"\n"+xun+" conflict\n"+li+"\n"+qian+"\n", false); rules(r) != "" {
		t.Errorf("cleared by li: %s", rules(r))
	}
	if r := trace(t, li+"\n"+xun+" conflict\n"+gen+" stop_reason=user\n"+li+"\n"+qian+"\n", false); rules(r) != "" {
		t.Errorf("cleared by gen: %s", rules(r))
	}
	// strict blocker detail
	if r := trace(t, xun+"\n", true); rules(r) != "1:"+RuleXunNoBlocker {
		t.Errorf("strict: %s", rules(r))
	}
	if r := trace(t, xun+"\n", false); rules(r) != "" {
		t.Errorf("non-strict: %s", rules(r))
	}
	if r := trace(t, xun+" blocker: ci red\n", true); rules(r) != "" {
		t.Errorf("strict with blocker: %s", rules(r))
	}
}

func TestTraceKan(t *testing.T) {
	// kan blocks zhen and qian
	r := trace(t, li+"\n"+kan+" gap\n"+zhen+"\n"+qian+"\n", false)
	if rules(r) != "3:"+RuleZhenKan+",4:"+RuleQianKan {
		t.Errorf("blocks: %s", rules(r))
	}
	// kan during kan is allowed
	if r := trace(t, kan+" a\n"+kan+" b\n", false); rules(r) != "" {
		t.Errorf("kan in kan: %s", rules(r))
	}
	// li without proof does not clear; li with proof does
	if r := trace(t, kan+" g\n"+li+"\n"+zhen+"\n", false); rules(r) != "3:"+RuleZhenKan {
		t.Errorf("li w/o proof: %s", rules(r))
	}
	if r := trace(t, kan+" g\n"+li+" output: ok\n"+zhen+"\n", false); rules(r) != "" {
		t.Errorf("li with proof: %s", rules(r))
	}
	if r := trace(t, kan+" g\n"+li+" a.go:12\n"+zhen+"\n", false); rules(r) != "" {
		t.Errorf("li with file:line: %s", rules(r))
	}
	if r := trace(t, kan+" g\n"+li+" deadbeef1\n"+zhen+"\n", false); rules(r) != "" {
		t.Errorf("li with sha: %s", rules(r))
	}
	// gen with stop_reason clears; without does not
	if r := trace(t, kan+" g\n"+gen+" stop_reason: asked\n"+li+"\n"+zhen+"\n", false); rules(r) != "" {
		t.Errorf("gen clears: %s", rules(r))
	}
	if r := trace(t, kan+" g\n"+gen+"\n"+li+"\n"+zhen+"\n", false); rules(r) != "4:"+RuleZhenKan {
		t.Errorf("gen w/o reason: %s", rules(r))
	}
	if r := trace(t, kan+"\n", true); rules(r) != "1:"+RuleKanNoGap {
		t.Errorf("strict gap: %s", rules(r))
	}
}

func TestTraceZhen(t *testing.T) {
	if r := trace(t, zhen+"\n", false); rules(r) != "1:"+RuleZhenNoGround {
		t.Errorf("bare: %s", rules(r))
	}
	if r := trace(t, zhen+" dry-run only\n", false); rules(r) != "" {
		t.Errorf("dry-run: %s", rules(r))
	}
	if r := trace(t, li+"\n"+zhen+"\n", false); rules(r) != "" {
		t.Errorf("after li: %s", rules(r))
	}
	// dui alone does not satisfy zhen
	if r := trace(t, dui+" a/b\n"+zhen+"\n", false); rules(r) != "2:"+RuleZhenNoGround {
		t.Errorf("after dui: %s", rules(r))
	}
}

func TestTraceGenAndLiStrict(t *testing.T) {
	if r := trace(t, gen+"\n", true); rules(r) != "1:"+RuleGenNoStopReason {
		t.Errorf("gen strict: %s", rules(r))
	}
	if r := trace(t, gen+"\n", false); rules(r) != "" {
		t.Errorf("gen lax: %s", rules(r))
	}
	if r := trace(t, li+"\n", true); rules(r) != "1:"+RuleLiNoProvenance {
		t.Errorf("li strict: %s", rules(r))
	}
	if r := trace(t, li+" sha abc\n", true); rules(r) != "" {
		t.Errorf("li strict ok: %s", rules(r))
	}
	// gen with stop_reason resets grounding
	if r := trace(t, li+"\n"+gen+" stop_reason=x\n"+qian+"\n", false); rules(r) != "3:"+RuleQianNoGround {
		t.Errorf("gen reset: %s", rules(r))
	}
}

func TestTraceDui(t *testing.T) {
	for _, ok := range []string{" docs/a.md", " https://x.y", " ref:main", " HTTP"} {
		if r := trace(t, dui+ok+"\n", false); rules(r) != "" {
			t.Errorf("dui%q: %s", ok, rules(r))
		}
	}
	if r := trace(t, dui+" please check\n", false); rules(r) != "1:"+RuleDuiNoTarget {
		t.Errorf("dui no target: %s", rules(r))
	}
	if r := trace(t, dui+"\n"+qian+"\n", false); rules(r) != "1:"+RuleDuiNoTarget+",2:"+RuleQianNoGround {
		t.Errorf("dui without target does not ground: %s", rules(r))
	}
}

func TestTraceKunOutOfBand(t *testing.T) {
	r := trace(t, kun+"\n"+li+"\n"+kun+"\n", false)
	if len(r.OutOfBand) != 2 || r.OutOfBand[0] != 1 || r.OutOfBand[1] != 3 {
		t.Errorf("oob: %v", r.OutOfBand)
	}
	if len(r.Events) != 1 || r.Summary != "li" || rules(r) != "" {
		t.Errorf("kun must not be semantic: %+v", r)
	}
	// kun between li and qian does not disturb state
	if r := trace(t, li+"\n"+kun+"\n"+qian+"\n", false); rules(r) != "" {
		t.Errorf("kun neutral: %s", rules(r))
	}
	if r := trace(t, kun+"\n", false); r.Summary != "kun" || len(r.Events) != 0 {
		t.Errorf("only kun: %+v", r)
	}
}

func TestTraceSummaryAndSkips(t *testing.T) {
	r := trace(t, "hello\n\n"+li+" a.go:1\n"+qian+"\n"+xun+" b\n", false)
	if r.Summary != "xun" || r.Skipped != 1 || len(r.Events) != 3 {
		t.Errorf("%+v", r)
	}
	if r := trace(t, "", false); r.Summary != "" || len(r.Events) != 0 {
		t.Errorf("empty: %+v", r)
	}
	for _, c := range []struct{ in, want string }{
		{li + "\n" + qian + "\n", "li"},
		{li + "\n" + zhen + "\n", "zhen"},
		{dui + " a/b\n" + zhen + " dry-run\n", "dui"},
		{li + "\n" + kan + " g\n", "kan"},
		{kan + " g\n" + gen + " stop_reason=x\n", "gen"},
	} {
		if got := trace(t, c.in, false).Summary; got != c.want {
			t.Errorf("summary %q = %s want %s", c.in, got, c.want)
		}
	}
}

func TestTraceMismatchLine(t *testing.T) {
	r := trace(t, "[bagua:li:111:5:evidenced-policy:ground]\n", false)
	if rules(r) != "1:"+RuleMismatch || len(r.Events) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestTraceJSONLines(t *testing.T) {
	in := `{"bagua":{"trigram":"kan","bits":"010","code":2,"gap":"no eval"}}` + "\n" +
		`{"meta":{"bagua":{"trigram":"li","bits":"101","code":5,"proof":"a.go:9"}}}` + "\n" +
		`{"bagua":{"trigram":"zhen","bits":"100","code":4}}` + "\n" +
		`{"bagua":{"trigram":"dui","target":"main"}}` + "\n" +
		`{"bagua":{"trigram":"gen","stop_reason":"done"}}` + "\n"
	r := trace(t, in, true)
	if rules(r) != "" || r.Summary != "gen" || len(r.Events) != 5 {
		t.Errorf("%s %+v", rules(r), r)
	}
	r = trace(t, `{"bagua":{"trigram":"xun"}}`+"\n", true)
	if rules(r) != "1:"+RuleXunNoBlocker {
		t.Errorf("json xun strict: %s", rules(r))
	}
	r = trace(t, `{"blocker":"ci","bagua":{"trigram":"xun"}}`+"\n", true)
	if rules(r) != "" {
		t.Errorf("json xun blocker: %s", rules(r))
	}
}

func TestTraceStaleRef(t *testing.T) {
	// stale HEAD downgrades to kan, which blocks zhen/qian until proof
	r := trace(t, li+" a.go:1\n"+zhen+" stale HEAD\n"+zhen+"\n", false)
	if rules(r) != "3:"+RuleZhenKan+",3:"+RuleZhenNoGround {
		t.Errorf("stale kan: %s", rules(r))
	}
	// li with proof clears kan, but only a dui re-grounds qian
	r = trace(t, li+" a.go:1\n"+li+" stale-ref\n"+li+" b.go:2\n"+qian+"\n", false)
	if rules(r) != "4:"+RuleQianNeedsDui {
		t.Errorf("needs dui: %s", rules(r))
	}
	r = trace(t, li+" a.go:1\n"+li+" stale-ref\n"+li+" b.go:2\n"+dui+" origin/main\n"+qian+"\n", false)
	if rules(r) != "" {
		t.Errorf("dui satisfies: %s", rules(r))
	}
}

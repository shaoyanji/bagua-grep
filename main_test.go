package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodTag = "[bagua:li:101:5:evidenced-policy:ground]"
const badTag = "[bagua:li:111:5:evidenced-policy:ground]"

func do(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersion(t *testing.T) {
	if version == "" {
		t.Fatal("empty version")
	}
	if c, out, _ := do(t, "", "version"); c != 0 || !strings.HasPrefix(out, "bagua-grep ") {
		t.Errorf("%d %q", c, out)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{}, {"bogus"}, {"scan"}, {"scan", "--only", "x", "-"}, {"scan", "--format", "x", "-"},
		{"scan", "--pattern", "(", "-"}, {"scan", "--include", "[", "."}, {"scan", "--nope"},
		{"validate", "a", "b"}, {"validate", "--format", "x"}, {"annotate"},
		{"annotate", "--trigram", "zzz"}, {"annotate", "--trigram", "li", "--byte", "300"},
		{"annotate", "--trigram", "li", "--byte", "6"}, {"annotate", "--trigram", "li", "--rank", "9"},
		{"legend", "x"}, {"scan", "/definitely/not/here"}, {"validate", "/definitely/not/here"},
	} {
		if c, _, _ := do(t, "", args...); c != 2 {
			t.Errorf("%v: exit %d, want 2", args, c)
		}
	}
}

func TestScanStdinExitCodes(t *testing.T) {
	c, out, _ := do(t, goodTag+"\n", "scan", "--stdin")
	if c != 0 || !strings.Contains(out, "<stdin>:1:1: li tag ok") {
		t.Errorf("%d %q", c, out)
	}
	c, out, _ = do(t, badTag+"\n", "scan", "-")
	if c != 1 || !strings.Contains(out, "mismatch") {
		t.Errorf("%d %q", c, out)
	}
	// --only valid hides the mismatch, so no violation
	if c, out, _ := do(t, badTag+"\n", "scan", "--stdin", "--only", "valid"); c != 0 || out != "" {
		t.Errorf("%d %q", c, out)
	}
	if c, _, _ := do(t, goodTag+"\n", "scan", "--stdin", "--only", "invalid"); c != 0 {
		t.Errorf("exit %d", c)
	}
	// flags after positionals
	if c, out, _ := do(t, "☴ x\n☲ y\n", "scan", "-", "--pattern", "^xun$"); c != 0 || strings.Count(out, "\n") != 1 {
		t.Errorf("%d %q", c, out)
	}
}

func TestScanFormats(t *testing.T) {
	in := goodTag + ` a,b` + "\n" + "☴\n"
	_, out, _ := do(t, in, "scan", "--stdin", "--format", "json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) != 2 || arr[0]["trigram"] != "li" || arr[1]["kind"] != "glyph" {
		t.Errorf("json: %v %q", err, out)
	}
	_, out, _ = do(t, "nothing\n", "scan", "--stdin", "--format", "json")
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("empty json: %q", out)
	}
	_, out, _ = do(t, in, "scan", "--stdin", "--format", "ndjson")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !json.Valid([]byte(lines[0])) || !json.Valid([]byte(lines[1])) {
		t.Errorf("ndjson: %q", out)
	}
	_, out, _ = do(t, in, "scan", "--stdin", "--format", "toon")
	if !strings.HasPrefix(out, "findings[2]{file,line,col,kind,trigram,status,text}:\n") ||
		!strings.Contains(out, `  <stdin>,2,1,glyph,xun,ok,☴`) ||
		!strings.Contains(out, `"[bagua:li:101:5:evidenced-policy:ground]"`) {
		t.Errorf("toon: %q", out)
	}
}

func TestScanFilesAndDirs(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.md", goodTag+"\n")
	write("b.txt", "☴\n")
	write("sub/c.md", "☵\n")
	write(".git/x.md", "☶\n")
	write("bin.dat", "☷\x00\n")

	count := func(args ...string) int {
		c, out, errs := do(t, "", args...)
		if c != 0 {
			t.Fatalf("%v: exit %d %s", args, c, errs)
		}
		return strings.Count(out, "\n")
	}
	if n := count("scan", dir); n != 2 { // top level only, binary skipped
		t.Errorf("non-recursive: %d", n)
	}
	if n := count("scan", dir, "--recursive"); n != 3 { // .git skipped
		t.Errorf("recursive: %d", n)
	}
	if n := count("scan", dir, "-r", "--include", "*.md"); n != 2 {
		t.Errorf("include: %d", n)
	}
	if n := count("scan", dir, "-r", "--include", "*.txt,c.md"); n != 2 {
		t.Errorf("include list: %d", n)
	}
	// explicit file ignores --include
	if n := count("scan", filepath.Join(dir, "b.txt"), "--include", "*.md"); n != 1 {
		t.Errorf("explicit file: %d", n)
	}
	// missing path among good ones: still exit 2
	if c, _, _ := do(t, "", "scan", dir, filepath.Join(dir, "nope")); c != 2 {
		t.Errorf("missing path exit %d", c)
	}
}

func TestXS(t *testing.T) {
	frames := `{"id":"1","topic":"t","meta":{"bagua":{"trigram":"li","bits":"101","code":5}}}` + "\n" +
		`{"id":"2","topic":"t","meta":{"bagua":{"trigram":"li","bits":"000","code":5}}}` + "\n" +
		"junk ☲\n"
	c, out, _ := do(t, frames, "xs")
	if c != 1 || strings.Count(out, "\n") != 2 || !strings.Contains(out, "mismatch") {
		t.Errorf("%d %q", c, out)
	}
	p := filepath.Join(t.TempDir(), "f.ndjson")
	os.WriteFile(p, []byte(frames), 0o644)
	c, out, _ = do(t, "", "xs", p, "--only", "valid", "--format", "ndjson")
	if c != 0 || !strings.Contains(out, `"id":"1"`) || strings.Contains(out, `"id":"2"`) {
		t.Errorf("%d %q", c, out)
	}
}

func TestValidateCLI(t *testing.T) {
	good := goodTag + " a.go:1\n" + "[bagua:qian:111:7:full-triad-oracle:synthesize]\n"
	c, out, _ := do(t, good, "validate")
	if c != 0 || !strings.Contains(out, "events=2 violations=0") || !strings.Contains(out, "summary=li") {
		t.Errorf("%d %q", c, out)
	}
	c, out, _ = do(t, "[bagua:qian:111:7:full-triad-oracle:synthesize]\n", "validate", "-")
	if c != 1 || !strings.Contains(out, "line 1: qian [qian-without-ground]") {
		t.Errorf("%d %q", c, out)
	}
	c, out, _ = do(t, "[bagua:xun:011:3:typed-claim:tension]\n", "validate", "--strict", "--format", "json")
	var res map[string]any
	if c != 1 || json.Unmarshal([]byte(out), &res) != nil || res["summary"] != "xun" {
		t.Errorf("%d %q", c, out)
	}
	if c, _, _ := do(t, "[bagua:xun:011:3:typed-claim:tension]\n", "validate"); c != 0 {
		t.Errorf("non-strict exit %d", c)
	}
	p := filepath.Join(t.TempDir(), "t.log")
	os.WriteFile(p, []byte(good), 0o644)
	if c, _, _ := do(t, "", "validate", p); c != 0 {
		t.Errorf("file exit %d", c)
	}
	if c, out, _ := do(t, "", "validate"); c != 0 || !strings.Contains(out, "summary=-") {
		t.Errorf("empty: %d %q", c, out)
	}
}

func TestAnnotate(t *testing.T) {
	c, out, _ := do(t, "", "annotate", "--trigram", "li")
	if c != 0 || out != "[bagua:li:101:5:evidenced-policy:ground] byte=5\n" {
		t.Errorf("%d %q", c, out)
	}
	_, out, _ = do(t, "", "annotate", "--trigram", "li", "--holds=true", "--rank", "2", "--parity")
	if out != "[bagua:li:101:5:evidenced-policy:ground] byte=213\n" { // 5+16+64+128
		t.Errorf("%q", out)
	}
	_, out, _ = do(t, "", "annotate", "--trigram", "☲", "--byte", "133")
	if out != "[bagua:li:101:5:evidenced-policy:ground] byte=133\n" {
		t.Errorf("%q", out)
	}
	c, out, _ = do(t, "", "annotate", "--trigram", "qian", "--byte", "255", "--json")
	var tag map[string]any
	if c != 0 || json.Unmarshal([]byte(out), &tag) != nil || tag["holds"] != true || tag["pareto_parity"] != true ||
		tag["evidence_rank"] != float64(7) || tag["byte"] != float64(255) || tag["v"] != float64(1) {
		t.Errorf("%d %q", c, out)
	}
}

func TestLegend(t *testing.T) {
	c, out, _ := do(t, "", "legend")
	if c != 0 || strings.Count(out, "\n") != 9 || !strings.Contains(out, "☰") || !strings.Contains(out, "full-triad-oracle") {
		t.Errorf("%d %q", c, out)
	}
	_, out, _ = do(t, "", "legend", "--json")
	var arr []map[string]any
	if json.Unmarshal([]byte(out), &arr) != nil || len(arr) != 8 || arr[0]["name"] != "qian" {
		t.Errorf("%q", out)
	}
}

func TestToonStr(t *testing.T) {
	for in, want := range map[string]string{"abc": "abc", "": `""`, "a,b": `"a,b"`, " x": `" x"`, "a:b": `"a:b"`} {
		if got := toonStr(in); got != want {
			t.Errorf("toonStr(%q)=%s want %s", in, got, want)
		}
	}
	if shorten(strings.Repeat("x", 200)) != strings.Repeat("x", 117)+"..." {
		t.Error("shorten")
	}
}

// Command bagua-grep makes Bagua epistemic annotations greppable and auditable.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/shaoyanji/bagua-grep/bagua"
)

var version = "0.1.0"

const usage = `usage:
  bagua-grep scan PATH... [--pattern P] [--only valid|invalid|all]
                          [--format text|json|ndjson|toon] [--recursive]
                          [--include GLOB[,GLOB]] [--stdin]
  bagua-grep validate [FILE] [--format text|json] [--strict]
  bagua-grep annotate --trigram NAME [--byte N] [--holds=bool] [--rank N]
                      [--parity=bool] [--tier T] [--json]
  bagua-grep legend [--json]
  bagua-grep xs [FRAME.json|FRAME.ndjson ...] [scan filter/format flags]
  bagua-grep version

exit codes: 0 ok, 1 violations/invalid findings, 2 usage or I/O error`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	rest := args[1:]
	switch args[0] {
	case "scan":
		return cmdScan(rest, stdin, stdout, stderr, false)
	case "xs":
		return cmdScan(rest, stdin, stdout, stderr, true)
	case "validate":
		return cmdValidate(rest, stdin, stdout, stderr)
	case "annotate":
		return cmdAnnotate(rest, stdout, stderr)
	case "legend":
		return cmdLegend(rest, stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, "bagua-grep "+version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n%s\n", args[0], usage)
	return 2
}

// parseArgs parses flags interleaved with positional arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet("bagua-grep "+name, flag.ContinueOnError)
	f.SetOutput(stderr)
	return f
}

func cmdScan(args []string, stdin io.Reader, stdout, stderr io.Writer, xs bool) int {
	name := "scan"
	if xs {
		name = "xs"
	}
	fl := newFlags(name, stderr)
	pattern := fl.String("pattern", "", "regexp matched against trigram name, glyph or matched text")
	only := fl.String("only", "all", "valid|invalid|all")
	format := fl.String("format", "text", "text|json|ndjson|toon")
	recursive := fl.Bool("recursive", false, "descend into directories")
	fl.BoolVar(recursive, "r", false, "alias for --recursive")
	include := fl.String("include", "", "glob(s) on file base names, comma separated (directory walks only)")
	useStdin := fl.Bool("stdin", false, "read standard input")
	paths, err := parseArgs(fl, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "bagua-grep %s: %s\n", name, fmt.Sprintf(format, a...))
		return 2
	}
	switch *only {
	case "valid", "invalid", "all":
	default:
		return fail("--only must be valid, invalid or all")
	}
	switch *format {
	case "text", "json", "ndjson", "toon":
	default:
		return fail("--format must be text, json, ndjson or toon")
	}
	var re *regexp.Regexp
	if *pattern != "" {
		if re, err = regexp.Compile(*pattern); err != nil {
			return fail("bad --pattern: %v", err)
		}
	}
	var globs []string
	for _, g := range strings.Split(*include, ",") {
		if g = strings.TrimSpace(g); g != "" {
			if _, err := filepath.Match(g, ""); err != nil {
				return fail("bad --include glob %q", g)
			}
			globs = append(globs, g)
		}
	}
	if xs && len(paths) == 0 {
		*useStdin = true
	}
	if !xs && len(paths) == 0 && !*useStdin {
		return fail("no PATH given (use --stdin to read standard input)")
	}

	opts := bagua.Options{XS: xs}
	var all []bagua.Finding
	ioErr := false
	scanOne := func(r io.Reader, label string) {
		fs, err := bagua.Scan(r, label, opts)
		if err != nil {
			fmt.Fprintf(stderr, "bagua-grep: %s: %v\n", label, err)
			ioErr = true
			return
		}
		all = append(all, fs...)
	}
	scanFile := func(p string) {
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
			ioErr = true
			return
		}
		if isBinary(data) {
			return
		}
		scanOne(strings.NewReader(string(data)), p)
	}
	if *useStdin {
		scanOne(stdin, "<stdin>")
	}
	for _, p := range paths {
		if p == "-" {
			scanOne(stdin, "<stdin>")
			continue
		}
		st, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
			ioErr = true
			continue
		}
		if !st.IsDir() {
			scanFile(p)
			continue
		}
		matches := func(base string) bool {
			if len(globs) == 0 {
				return true
			}
			for _, g := range globs {
				if ok, _ := filepath.Match(g, base); ok {
					return true
				}
			}
			return false
		}
		walkErr := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != p && (d.Name() == ".git" || !*recursive) {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() && matches(d.Name()) {
				scanFile(path)
			}
			return nil
		})
		if walkErr != nil {
			fmt.Fprintf(stderr, "bagua-grep: %v\n", walkErr)
			ioErr = true
		}
	}

	res := bagua.Filter(all, *only, re)
	if err := writeFindings(stdout, res, *format); err != nil {
		fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
		return 2
	}
	if ioErr {
		return 2
	}
	for _, f := range res {
		if !f.Valid() {
			return 1
		}
	}
	return 0
}

func isBinary(data []byte) bool {
	n := len(data)
	if n > 8000 {
		n = 8000
	}
	for _, b := range data[:n] {
		if b == 0 {
			return true
		}
	}
	return false
}

func writeFindings(w io.Writer, fs []bagua.Finding, format string) error {
	switch format {
	case "json":
		if fs == nil {
			fs = []bagua.Finding{}
		}
		return writeJSON(w, fs)
	case "ndjson":
		enc := json.NewEncoder(w)
		for _, f := range fs {
			if err := enc.Encode(f); err != nil {
				return err
			}
		}
	case "toon":
		fmt.Fprintf(w, "findings[%d]{file,line,col,kind,trigram,status,text}:\n", len(fs))
		for _, f := range fs {
			fmt.Fprintf(w, "  %s,%d,%d,%s,%s,%s,%s\n", toonStr(f.File), f.Line, f.Col, f.Kind,
				toonStr(f.Trigram), f.Status, toonStr(f.Text))
		}
	default:
		for _, f := range fs {
			fmt.Fprintf(w, "%s:%d:%d: %s %s %s %s", f.File, f.Line, f.Col, f.Trigram, f.Kind, f.Status, shorten(f.Text))
			if f.Detail != "" {
				fmt.Fprintf(w, " (%s)", f.Detail)
			}
			fmt.Fprintln(w)
		}
	}
	return nil
}

func shorten(s string) string {
	r := []rune(s)
	if len(r) > 120 {
		return string(r[:117]) + "..."
	}
	return s
}

// toonStr quotes a value when it would be ambiguous in a TOON-style row.
func toonStr(s string) string {
	if s == "" || strings.ContainsAny(s, ",:\"\n\r\\[]{}") || strings.TrimSpace(s) != s {
		return strconv.Quote(s)
	}
	return s
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cmdValidate(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := newFlags("validate", stderr)
	format := fl.String("format", "text", "text|json")
	strict := fl.Bool("strict", false, "also require blocker/gap/provenance/stop_reason details")
	pos, err := parseArgs(fl, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *format != "text" && *format != "json" || len(pos) > 1 {
		fmt.Fprintln(stderr, "bagua-grep validate: usage: validate [FILE] [--format text|json] [--strict]")
		return 2
	}
	var r io.Reader = stdin
	if len(pos) == 1 && pos[0] != "-" {
		f, err := os.Open(pos[0])
		if err != nil {
			fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
			return 2
		}
		defer f.Close()
		r = f
	}
	res, err := bagua.ValidateTrace(r, bagua.TraceOptions{Strict: *strict})
	if err != nil {
		fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
		return 2
	}
	if *format == "json" {
		if err := writeJSON(stdout, res); err != nil {
			fmt.Fprintf(stderr, "bagua-grep: %v\n", err)
			return 2
		}
	} else {
		for _, v := range res.Violations {
			fmt.Fprintf(stdout, "line %d: %s [%s] %s\n", v.Line, v.Trigram, v.Rule, v.Message)
		}
		fmt.Fprintf(stdout, "events=%d violations=%d out-of-band=%d skipped=%d summary=%s\n",
			len(res.Events), len(res.Violations), len(res.OutOfBand), res.Skipped, orDash(res.Summary))
	}
	if len(res.Violations) > 0 {
		return 1
	}
	return 0
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func cmdAnnotate(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("annotate", stderr)
	tri := fl.String("trigram", "", "trigram name or glyph (required)")
	byteFlag := fl.Int("byte", -1, "oracle byte (0..255); overrides --rank/--parity/--holds")
	holds := fl.Bool("holds", false, "holds bit (+128)")
	parity := fl.Bool("parity", false, "pareto_parity bit (+64)")
	rank := fl.Int("rank", 0, "evidence_rank 0..7 (+8 each)")
	tier := fl.String("tier", "eval", "evidence_tier")
	asJSON := fl.Bool("json", false, "print the JSON object instead of the tag")
	pos, err := parseArgs(fl, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *tri == "" || len(pos) > 0 {
		fmt.Fprintln(stderr, "bagua-grep annotate: usage: annotate --trigram NAME [--byte N] [--holds=bool]")
		return 2
	}
	tr, ok := bagua.Lookup(*tri)
	if !ok {
		fmt.Fprintf(stderr, "bagua-grep annotate: unknown trigram %q\n", *tri)
		return 2
	}
	if *byteFlag >= 0 {
		b := *byteFlag
		if b > 255 {
			fmt.Fprintln(stderr, "bagua-grep annotate: --byte must be 0..255")
			return 2
		}
		if b&7 != tr.Code {
			fmt.Fprintf(stderr, "bagua-grep annotate: --byte %d has code %d, but %s has code %d\n", b, b&7, tr.Name, tr.Code)
			return 2
		}
		*rank, *parity, *holds = (b>>3)&7, b&64 != 0, b&128 != 0
	}
	tag, err := bagua.NewTag(tr.Name, *rank, *parity, *holds, *tier)
	if err != nil {
		fmt.Fprintf(stderr, "bagua-grep annotate: %v\n", err)
		return 2
	}
	if *asJSON {
		b, _ := json.Marshal(tag)
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprintf(stdout, "%s byte=%d\n", tag, tag.Byte)
	}
	return 0
}

func cmdLegend(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("legend", stderr)
	asJSON := fl.Bool("json", false, "print JSON")
	pos, err := parseArgs(fl, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintln(stderr, "bagua-grep legend: usage: legend [--json]")
		return 2
	}
	if *asJSON {
		if err := writeJSON(stdout, bagua.Legend()); err != nil {
			return 2
		}
		return 0
	}
	fmt.Fprintf(stdout, "%-5s %-5s %-5s %-5s %-18s %s\n", "GLYPH", "NAME", "BITS", "CODE", "MEANING", "ACT")
	for _, t := range bagua.Legend() {
		fmt.Fprintf(stdout, "%-5s %-5s %-5s %-5d %-18s %s\n", t.Glyph, t.Name, t.Bits, t.Code, t.Meaning, t.Act)
	}
	return 0
}

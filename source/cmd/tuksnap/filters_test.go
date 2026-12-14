package main

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func runLine(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

var oneErrorLine = regexp.MustCompile(`^tuksnap: [^\n]+\.\n\n$`)

// [dgk6g]
func TestFilterValues(t *testing.T) {
	good := map[string][]string{
		"--older-than":   {"36h", "6mon", "1.5d", "0min", "2Weeks", "3years", "10MIN", "1hr", "4wk", "1y"},
		"--newer-than":   {"90minutes", "1day"},
		"--larger-than":  {"500MB", "2GiB", "1b", "1.5tb", "7EiB", "10kB"},
		"--smaller-than": {"1KiB", "3PB"},
		"--inc-r":        {"@before-", "^a.*b$", "(?i)x", `\.`},
		"--exc-regex":    {"[a-z]+"},
		"--inc":          {"*/home/*", "a◉STAR◉b", "[abc]", "[!a-c]x", "[^a]", "◉U+2A◉", "◉U+1F600◉", "◉ESCAPE_CHAR◉", `a\b`, "]", "[◉RIGHT_BRACKET◉]", "[a-]", "[-a]", "a\nb", "a◉BACKSLASH◉"},
		"--exclude-glob": {"*keep*", "?"},
	}
	for opt, values := range good {
		for _, v := range values {
			if code, _, stderr := runLine("list", opt, v); code != 0 {
				t.Errorf("list %s %q: exit %d, %q", opt, v, code, stderr)
			}
		}
	}
	bad := map[string][]string{
		"--older-than":   {"x", "36", "h", "-1d", "1e3d", "1m", "1 d", "1.d", ".5d", "36hh", "1d2h", "+1d", "1,5d", "1٣d"},
		"--newer-than":   {"inf", "NaN", "1mo"},
		"--larger-than":  {"500", "1M", "1KIBB", "-1GB", "GB", "1G", "1 MB"},
		"--smaller-than": {"0x10MB", "1e9B"},
		"--inc-r":        {"(a", "a**", "[z-a]", "x{2,1}", `\8`, "a\n("},
		"--exc-r":        {"[a"},
		"--inc":          {"a◉FOO◉", "a◉STAR", "[abc", "[]", "[!]", "[z-a]", "◉U+D800◉", "◉U+110000◉", "◉U+◉", "◉u+2a◉", "◉U+1234567◉", "◉star◉", "a\n[", "◉U+12G◉", "a\xffb", "\xff"},
		"--exc":          {"x[", "◉◉"},
	}
	for opt, values := range bad {
		for _, v := range values {
			code, stdout, stderr := runLine("list", opt, v)
			if code != 2 || stdout != "" || !oneErrorLine.MatchString(stderr) || !strings.HasPrefix(stderr, "tuksnap: "+opt+" ") {
				t.Errorf("list %s %q: exit %d, stdout %q, stderr %q, want one error line about %s", opt, v, code, stdout, stderr, opt)
			}
			// The same check with = and with the other command.
			if code, _, stderr2 := runLine("delete", opt+"="+v); code != 2 || stderr2 != stderr {
				t.Errorf("delete %s=%q: exit %d, stderr %q, want %q", opt, v, code, stderr2, stderr)
			}
		}
	}

	// The first error on the line wins, and a value error comes before the grouping is looked at.
	if _, _, stderr := runLine("list", "--and", "--older-than", "x", "--bogus"); !strings.HasPrefix(stderr, `tuksnap: --older-than "x" isn't an age`) {
		t.Errorf("first error: %q", stderr)
	}
	if _, _, stderr := runLine("list", "--bogus", "--older-than", "x"); !strings.HasPrefix(stderr, "tuksnap: --bogus isn't an option") {
		t.Errorf("first error: %q", stderr)
	}
	if _, _, stderr := runLine("create", "--older-than", "x"); !strings.HasPrefix(stderr, `tuksnap: --older-than "x" isn't an age`) {
		t.Errorf("value before command check: %q", stderr)
	}
}

// [dgk6k]
func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pat        string
		ignoreCase bool
		yes, no    []string
	}{
		{"*/home/*", false, []string{"tank/x/home/y@s", "a/home/"}, []string{"tank/homes@s", "home/x"}},
		{"a◉STAR◉b", false, []string{"a*b"}, []string{"axb", "a**b"}},
		{"a?c", false, []string{"a/c", "abc"}, []string{"ac", "abbc"}},
		{"[!a-c]x", false, []string{"dx", "/x"}, []string{"bx", "x"}},
		{"[^a]", false, []string{"b"}, []string{"a"}},
		{"[◉RIGHT_BRACKET◉a]", false, []string{"]", "a"}, []string{"b"}},
		{"[a-]", false, []string{"-", "a"}, []string{"b"}},
		{"[-a]", false, []string{"-", "a"}, []string{"b"}},
		{"[!-a]", false, []string{"b"}, []string{"-", "a"}},
		{"[a◉U+2D◉c]", false, []string{"-", "a", "c"}, []string{"b"}},
		{`a\b`, false, []string{`a\b`}, []string{"ab"}},
		{"◉U+2A◉", false, []string{"*"}, []string{"x"}},
		{"◉QUESTION_MARK◉◉LEFT_BRACKET◉◉BACKSLASH◉", false, []string{`?[\`}, []string{`x[\`}},
		{"◉ESCAPE_CHAR◉", false, []string{"◉"}, []string{"x"}},
		{"ABC", true, []string{"abc", "ABC"}, []string{"abd"}},
		{"ABC", false, []string{"ABC"}, []string{"abc"}},
		{"home", false, []string{"home"}, []string{"tank/home", "homes"}},
		{"a.b+", false, []string{"a.b+"}, []string{"axb+", "a.bb"}},
		{"*", false, []string{"", "a\nb"}, nil},
		{"]", false, []string{"]"}, []string{"x"}},
		{"[[]", false, []string{"["}, []string{"x"}},
	}
	for _, c := range cases {
		re, err := globRegexp(c.pat, c.ignoreCase)
		if err != nil {
			t.Errorf("%q: %v", c.pat, err)
			continue
		}
		m := regexp.MustCompile(re)
		for _, s := range c.yes {
			if !m.MatchString(s) {
				t.Errorf("%q (%s) should match %q", c.pat, re, s)
			}
		}
		for _, s := range c.no {
			if m.MatchString(s) {
				t.Errorf("%q (%s) shouldn't match %q", c.pat, re, s)
			}
		}
	}
}

// [dgk6h]
func TestFilterGrouping(t *testing.T) {
	errs := []struct {
		line string
		want string
	}{
		{"--inc a --or --inc b --and --inc c", "--and and --or can't go together"},
		{"--inc a --and --inc b --or --inc c", "--and and --or can't go together"},
		{"[ --inc a --or --inc b --and --inc c ]", "--and and --or can't go together"},
		{"--widen --inc a", "--widen can't be first in its group"},
		{"--inc a --or --widen --inc b", "--widen can't be first in its group"},
		{"--inc a [ --widen --inc b ]", "--widen can't be first in its group"},
		{"--inc a --begin-group --widen --inc b --end-group", "--widen can't be first in its group"},
		{"-i --widen --inc a", "--widen can't be first in its group"},
		{"--explain --widen --inc a", "--widen can't be first in its group"},
		{"--inc a --not --widen --inc b", "--widen goes before --not"},
		{"--not", "--not needs a filter option or [ after it"},
		{"--inc a --widen", "--widen needs a filter option or [ after it"},
		{"--not --or --inc a", "--not needs a filter option or [ after it"},
		{"--not -i --inc a", "--not needs a filter option or [ after it"},
		{"--not --not --inc a", "--not needs a filter option or [ after it"},
		{"--inc a --widen --widen --inc b", "--widen needs a filter option or [ after it"},
		{"--inc a --widen ]", "--widen needs a filter option or [ after it"},
		{"--inc a [ --not ]", "--not needs a filter option or [ after it"},
		{"--and --inc a", "--and needs filters before it"},
		{"--inc a --or", "--or needs filters after it"},
		{"--inc a --or --or --inc b", "--or needs filters before it"},
		{"--inc a --or -i", "--or needs filters after it"},
		{"--inc a --explain --or", "--or needs filters after it"},
		{"[ --inc a --and ]", "--and needs filters after it"},
		{"[ --or --inc a ]", "--or needs filters before it"},
		{"[ ]", "a [ ] has nothing in it"},
		{"--begin-grp --end-grp", "a [ ] has nothing in it"},
		{"[ -i ]", "a [ ] has nothing in it"},
		{"[ --inc a", "a [ or --begin-group doesn't have a ] after it"},
		{"[ [ --inc a ]", "a [ or --begin-group doesn't have a ] after it"},
		{"] --inc a", "a ] or --end-group doesn't have a [ before it"},
		{"--inc a ]", "a ] or --end-group doesn't have a [ before it"},
		{"--inc a ] [", "a ] or --end-group doesn't have a [ before it"},
		{"[ --inc a ] ]", "a ] or --end-group doesn't have a [ before it"},
	}
	for _, c := range errs {
		args := append([]string{"list"}, strings.Fields(c.line)...)
		code, stdout, stderr := runLine(args...)
		if code != 2 || stdout != "" || !oneErrorLine.MatchString(stderr) || !strings.HasPrefix(stderr, "tuksnap: "+c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", c.line, code, stdout, stderr, c.want)
		}
	}

	for _, line := range []string{
		"[ --inc a --or --inc b ] --and --inc c",
		"--inc a --or [ --inc b --and --inc c ]",
		"--inc a --widen --not --inc b",
		"--inc a --exc b --widen --inc c",
		"--inc a --widen [ --inc b --larger-than 1GB ]",
		"--not [ --inc a --or --not [ --exc b ] ]",
		"[ [ [ --inc a ] ] ]",
		"--inc a --and --inc b --and --inc c",
		"-i -ni -i",
		"--explain",
		"",
	} {
		args := append([]string{"list"}, strings.Fields(line)...)
		if code, _, stderr := runLine(args...); code != 0 {
			t.Errorf("%s: exit %d, %q", line, code, stderr)
		}
	}

	p := parseArgs(strings.Fields("list -i --inc a [ --exc-r b --or --not --inc c -ni ] --widen --older-than 1d --inc d --explain"))
	want := &filterExpr{groups: [][]filterItem{{
		{name: "inc-glob", value: "a", ignoreCase: true},
		{name: "[", inner: &filterExpr{op: "or", groups: [][]filterItem{
			{{name: "exc-regex", value: "b", ignoreCase: true}},
			{{not: true, name: "inc-glob", value: "c", ignoreCase: true}},
		}}},
		{widen: true, name: "older-than", value: "1d"},
		{name: "inc-glob", value: "d"},
	}}}
	if p.err != nil || !p.explain || !reflect.DeepEqual(p.tree, want) {
		t.Errorf("tree: err %v, explain %v, %#v", p.err, p.explain, p.tree)
	}
	if p := parseArgs([]string{"list", "--inc", "a"}); p.explain || p.tree == nil {
		t.Errorf("--explain set without it: %+v", p)
	}
}

// [dgk6j]
func TestExplain(t *testing.T) {
	cases := []struct {
		line []string
		want string
	}{
		// The example in design.md, word for word.
		{[]string{"delete", "--inc", "*_zfs-auto-snap_*", "--older-than", "60d", "--or", "--inc-regex", "@before-", "--larger-than", "10GB", "--exc", "*keep*", "--explain"},
			"[ --inc '*_zfs-auto-snap_*' --older-than 60d ]\n--or [ --inc-regex '@before-' --larger-than 10GB --exc '*keep*' ]\n\n"},
		{[]string{"list", "--explain"}, "No filters.\n\n"},
		{[]string{"list", "-i", "--explain"}, "No filters.\n\n"},
		{[]string{"--explain", "list", "--inc", "A", "[", "--inc", "B", "--or", "--inc", "C", "]"}, "[ --inc 'A' [ [ --inc 'B' ] --or [ --inc 'C' ] ] ]\n\n"},
		{[]string{"list", "--inc", "a", "--widen", "[", "--inc", "b", "--larger-than", "1GB", "]", "-explain"}, "[ --inc 'a' --widen [ --inc 'b' --larger-than 1GB ] ]\n\n"},
		{[]string{"list", "-i", "--inc", "a", "--or", "-i", "--inc", "b", "--inc-r", "c", "--older-than", "1d", "-ni", "--exc", "d", "-i", "--explain"},
			"[ -i --inc 'a' ]\n--or [ --inc 'b' --inc-regex 'c' --older-than 1d -ni --exc 'd' ]\n\n"},
		{[]string{"list", "-i", "[", "--inc", "a", "]", "--not", "--inc", "b", "--explain"}, "[ [ -i --inc 'a' ] --not --inc 'b' ]\n\n"},
		{[]string{"list", "--inc", "it's", "--explain"}, `[ --inc 'it'\''s' ]` + "\n\n"},
		{[]string{"list", "--include-glob", "x", "--exclude-r", "y", "--begin-grp", "--not", "--inc", "z", "--end-group", "--explain"}, "[ --inc 'x' --exc-regex 'y' [ --not --inc 'z' ] ]\n\n"},
		{[]string{"list", "--inc", "a", "--and", "--exc", "b", "--and", "--newer-than=2w", "--smaller-than", "1MiB", "--explain"}, "[ --inc 'a' ]\n--and [ --exc 'b' ]\n--and [ --newer-than 2w --smaller-than 1MiB ]\n\n"},
		{[]string{"list", "--inc", "a", "--widen", "--not", "[", "--inc", "b", "--and", "--inc", "c", "]", "--explain"}, "[ --inc 'a' --widen --not [ [ --inc 'b' ] --and [ --inc 'c' ] ] ]\n\n"},
	}
	for _, c := range cases {
		code, stdout, stderr := runLine(c.line...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, stdout\n%s\nwant\n%s", c.line, code, stderr, stdout, c.want)
		}
		checkSpacing(t, strings.Join(c.line, " "), stdout, false)
	}

	// An info option wins over --explain, and an error stops it.
	if code, stdout, _ := runLine("delete", "--explain", "--inc", "a", "--help"); code != 0 || stdout != helpText {
		t.Errorf("--help with --explain: exit %d, %q", code, stdout)
	}
	for _, line := range [][]string{{"delete", "--explain", "--bogus"}, {"delete", "--explain", "--inc", "a", "--or"}, {"create", "--explain"}, {"delete", "--explain", "--older-than", "1"}} {
		if code, stdout, _ := runLine(line...); code != 2 || stdout != "" {
			t.Errorf("%q: exit %d, stdout %q", line, code, stdout)
		}
	}
}

// [dgk6p] Random lines that pass give the same filters when their --explain text is read back the way a shell would, apart from brackets around a single group.
func TestExplainRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	values := map[string][]string{
		"--inc":         {"*_hourly", "it's", "a b", "a\nb", "◉STAR◉x", "[!a-c]*", "''", `a\'b`, "-x", "--or", "]", "$HOME"},
		"--exc-r":       {"@before-", "^a'b$", "(?i)x y", `\.`},
		"--older-than":  {"36h", "6mon"},
		"--larger-than": {"10GB", "2GiB"},
	}
	opts := []string{"--inc", "--exc-r", "--older-than", "--larger-than"}
	var line []string
	flipCase := func() {
		for rng.IntN(4) == 0 {
			line = append(line, []string{"-i", "-ni", "--ignore-case", "--no-ignore-case"}[rng.IntN(4)])
		}
	}
	var expr func(depth int)
	expr = func(depth int) {
		op := []string{"--and", "--or"}[rng.IntN(2)]
		for g, groups := 0, 1+rng.IntN(3); g < groups; g++ {
			if g > 0 {
				line = append(line, op)
			}
			for k, items := 0, 1+rng.IntN(3); k < items; k++ {
				flipCase()
				if k > 0 && rng.IntN(4) == 0 {
					line = append(line, "--widen")
				}
				if rng.IntN(4) == 0 {
					line = append(line, "--not")
				}
				if depth < 3 && rng.IntN(4) == 0 {
					line = append(line, []string{"[", "--begin-group"}[rng.IntN(2)])
					expr(depth + 1)
					flipCase()
					line = append(line, []string{"]", "--end-grp"}[rng.IntN(2)])
					continue
				}
				o := opts[rng.IntN(len(opts))]
				line = append(line, o, values[o][rng.IntN(len(values[o]))])
			}
			flipCase()
		}
	}
	nested, multi := 0, 0
	for n := 0; n < 3000; n++ {
		line = []string{"delete"}
		expr(0)
		line = append(line, "--explain")
		code, out, stderr := runLine(line...)
		if code != 0 {
			t.Fatalf("%q: exit %d, %q", line, code, stderr)
		}
		words, err := shellWords(out)
		if err != nil {
			t.Fatalf("%q: --explain gave %q, which %v", line, out, err)
		}
		again := parseArgs(append([]string{"delete"}, words...))
		if again.err != nil {
			t.Fatalf("%q: --explain gave %q, which fails with %v", line, out, again.err)
		}
		first := parseArgs(line)
		if a, b := normExpr(first.tree), normExpr(again.tree); !reflect.DeepEqual(a, b) {
			t.Fatalf("%q: --explain gave %q, which reads back as a different tree:\n%#v\n%#v", line, out, a, b)
		}
		if strings.Contains(out, "[ [") {
			nested++
		}
		if len(first.tree.groups) > 1 {
			multi++
		}
	}
	// The generator still makes nested brackets and joined groups.
	if nested < 300 || multi < 300 {
		t.Errorf("only %d nested and %d joined lines", nested, multi)
	}
}

// Single quotes, backslashes outside them, and blanks between words, which is all --explain writes.
func shellWords(s string) ([]string, error) {
	var words []string
	var w strings.Builder
	inWord, quoted := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quoted && c == '\'':
			quoted = false
		case quoted:
			w.WriteByte(c)
		case c == '\'':
			quoted, inWord = true, true
		case c == '\\' && i+1 < len(s):
			i++
			w.WriteByte(s[i])
			inWord = true
		case c == ' ' || c == '\n' || c == '\t':
			if inWord {
				words = append(words, w.String())
				w.Reset()
				inWord = false
			}
		default:
			w.WriteByte(c)
			inWord = true
		}
	}
	if quoted {
		return nil, errors.New("has a quote left open")
	}
	if inWord {
		words = append(words, w.String())
	}
	return words, nil
}

// A group that's only a bracket with one group in it is that group, and a tree that's only a bracket is what's in it.
func normExpr(e *filterExpr) *filterExpr {
	out := &filterExpr{op: e.op}
	for _, g := range e.groups {
		out.groups = append(out.groups, normGroup(g))
	}
	if len(out.groups) == 1 && len(out.groups[0]) == 1 && plainBracket(out.groups[0][0]) {
		return out.groups[0][0].inner
	}
	return out
}

func normGroup(g []filterItem) []filterItem {
	out := make([]filterItem, 0, len(g))
	for _, it := range g {
		if it.inner != nil {
			it.inner = normExpr(it.inner)
		}
		out = append(out, it)
	}
	if len(out) == 1 && plainBracket(out[0]) && len(out[0].inner.groups) == 1 {
		return out[0].inner.groups[0]
	}
	return out
}

func plainBracket(it filterItem) bool {
	return it.inner != nil && !it.not && !it.widen
}

package main

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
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
		"--older-than":   {"36h", "6mon", "1.5d", "0min", "2Weeks", "3years", "10MIN", "1hr", "4wk", "1y", "292y", "3504mon", "106650d", "291.99999y", "000000000000000000000000001y"},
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
		"--older-than":   {"x", "36", "h", "-1d", "1e3d", "1m", "1 d", "1.d", ".5d", "36hh", "1d2h", "+1d", "1,5d", "1٣d", "293y", "1000y", "99999999999999999999999y", "3505mon", "15237w", "292.00001y", "99999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999min"},
		"--newer-than":   {"inf", "NaN", "1mo", "293y", "292.0000000000000000000000000000001y"},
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
			// Run the same check with = and with delete.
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

// [dgmhz] An age past what a time.Duration can store would wrap negative and pick every snapshot.
func TestAgeDuration(t *testing.T) {
	for v, want := range map[string]time.Duration{
		"0min":   0,
		"90min":  90 * time.Minute,
		"1.5h":   90 * time.Minute,
		"2days":  48 * time.Hour,
		"1w":     7 * 24 * time.Hour,
		"1y":     31556952 * time.Second,
		"12mon":  31556952 * time.Second,
		"0.5mon": 31556952 * time.Second / 24,
		"292y":   292 * 31556952 * time.Second,
	} {
		if got, err := ageDuration(v); err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", v, got, err, want)
		}
	}
	// The largest count of each unit that fits passes, and one more is refused.
	for unit, span := range ageUnitLen {
		most := int64(maxAgeYears*ageYear) / int64(span)
		if got, err := ageDuration(fmt.Sprintf("%d%s", most, unit)); err != nil || got <= 0 {
			t.Errorf("%d%s: %v, %v", most, unit, got, err)
		}
		v := fmt.Sprintf("%d%s", most+1, unit)
		if _, err := ageDuration(v); err == nil || err.Error() != fmt.Sprintf("%q is more than 292 years, the longest age tuksnap takes", v) {
			t.Errorf("%s: %v", v, err)
		}
	}
	if code, _, stderr := runLine("delete", "--older-than", "1000y"); code != 2 || stderr != "tuksnap: --older-than \"1000y\" is more than 292 years, the longest age tuksnap takes.\n\n" {
		t.Errorf("delete --older-than 1000y: exit %d, %q", code, stderr)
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
		{"--widen --inc a", "--widen isn't an option"},
		{"--not", "--not needs a filter option or [ after it"},
		{"--inc a --or", "--or needs a filter option or [ after it"},
		{"--inc a --and", "--and needs a filter option or [ after it"},
		{"--not --not --older-than 1d", "--not needs a filter option or [ after it"},
		{"--not -i --older-than 1d", "--not needs a filter option or [ after it"},
		{"--inc a --or -i --inc b", "--or needs a filter option or [ after it"},
		{"--inc a --or --type zfs --inc b", "--or needs a filter option or [ after it"},
		{"--inc a --or --or --inc b", "--or needs a filter option or [ after it"},
		{"--inc a --explain --or", "--or needs a filter option or [ after it"},
		{"--inc a [ --not ]", "--not needs a filter option or [ after it"},
		{"--inc a [ --inc b --or ]", "--or needs a filter option or [ after it"},
		{"--inc a --or --not --and --inc b", "--not needs a filter option or [ after it"},
		{"--or --inc a", "--or needs a filter before it"},
		{"-o --older-than 1d", "-o needs a filter before it"},
		{"--and --inc a", "--and needs a filter before it"},
		{"-i --type zfs -a --all", "-a needs a filter before it"},
		{"[ --or --inc a ]", "--or needs a filter before it"},
		{"--inc a [ -a --inc b ]", "-a needs a filter before it"},
		{"--not --inc a", "--not can't go before --inc. Use --exc"},
		{"--inc a --not --inc-r b", "--not can't go before --inc-r. Use --exc-r"},
		{"--inc a --not --exc b", "--not can't go before --exc. Use --inc"},
		{"--inc a --not --exc-r b", "--not can't go before --exc-r. Use --inc-r"},
		{"--inc a --or --not --all", "--not can't go before --all"},
		{"--inc a --not --or --older-than 1d", "--not goes after --or, as in --or --not"},
		{"--not --or --inc a", "--not goes after --or, as in --or --not"},
		{"--inc a --and --exc b", "--and goes only before an --inc or --all"},
		{"--inc a --and --older-than 1d", "--and goes only before an --inc or --all"},
		{"--inc a -a [ --inc b ]", "-a goes only before an --inc or --all, so not before a bracket"},
		{"--inc a --and --not [ --inc b ]", "--and goes only before an --inc or --all"},
		{"--inc a --or --exc b", "--or can't go before --exc, since it would add everything that doesn't match. Use --or [ --all --exc PATTERN ]"},
		{"--inc a -o --exc-r b", "-o can't go before --exc-r, since it would add everything that doesn't match. Use -o [ --all --exc-r PATTERN ]"},
		{"--older-than 1d --inc a", "--inc on a line that started from everything needs --or to add, or --and to keep only what matches"},
		{"--exc a --all", "--all on a line that started from everything"},
		{"--not [ --inc a ] --inc b", "--inc on a line that started from everything"},
		{"[ --exc a ] --inc b", "--inc on a line that started from everything"},
		{"--inc a [ --older-than 1d --inc-r b ]", "--inc-r on a line that started from everything"},
		{"[ ]", "[ ] has nothing in it"},
		{"--begin-grp --end-grp", "--begin-grp --end-grp has nothing in it"},
		{"[ -i --match path ]", "[ ] has nothing in it"},
		{"[ --inc a", "[ doesn't have a ] or --end-group after it"},
		{"[ [ --inc a ]", "[ doesn't have a ] or --end-group after it"},
		{"] --inc a", "] doesn't have a [ or --begin-group before it"},
		{"--inc a ]", "] doesn't have a [ or --begin-group before it"},
		{"--inc a ] [", "] doesn't have a [ or --begin-group before it"},
		{"[ --inc a ] ]", "] doesn't have a [ or --begin-group before it"},
		{"--inc a -or", "-or needs a filter option or [ after it"},
		{"--inc a -not -a --inc b", "-not needs a filter option or [ after it"},
		{"-and --inc a", "-and needs a filter before it"},
		{"--inc a -not --include b", "-not can't go before --include. Use --exclude"},
		{"--inc a --not -exclude-regex b", "--not can't go before -exclude-regex. Use -include-regex"},
		{"--inc a --or -not -all", "-not can't go before -all"},
		{"--inc a --not -o --older-than 1d", "--not goes after -o, as in -o --not"},
		{"--inc a -a --older-than 1d", "-a goes only before an --inc or --all, so not before --older-than"},
		{"--inc a -o --exclude-g b", "-o can't go before --exclude-g, since it would add everything that doesn't match. Use -o [ --all --exclude-g PATTERN ]"},
		{"--older-than 1d -inc-glob a", "-inc-glob on a line that started from everything"},
		{"--begin-group --inc a", "--begin-group doesn't have a ] or --end-group after it"},
		{"--inc a -end-grp", "-end-grp doesn't have a [ or --begin-group before it"},
		{"--type", "--type needs zfs, btrfs, or all after it"},
		{"--type ZFS", `--type "ZFS" isn't zfs, btrfs, or all`},
		{"--type=ext4", `--type "ext4" isn't zfs, btrfs, or all`},
		{"--match Path", `--match "Path" isn't name or path`},
		{"--match=", "--match needs name or path after it"},
	}
	for _, c := range errs {
		args := append([]string{"list"}, strings.Fields(c.line)...)
		code, stdout, stderr := runLine(args...)
		if code != 2 || stdout != "" || !oneErrorLine.MatchString(stderr) || !strings.HasPrefix(stderr, "tuksnap: "+c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", c.line, code, stdout, stderr, c.want)
		}
	}

	for _, line := range []string{
		"--inc a --or --inc b --and --inc c",
		"--older-than 1d -o --inc-regex x",
		"--older-than 1d -a --inc x",
		"--inc a -o --not --older-than 1d",
		"--inc a --or --not [ --inc b --exc c ]",
		"--not [ --inc a --or --not [ --exc b ] ]",
		"[ [ [ --inc a ] ] ]",
		"--all --exc *keep*",
		"--exc a --or --all",
		"--inc a [ --older-than 1d -o --inc b ]",
		"-i -ni -i",
		"--type btrfs --match path --type=all --match=name",
		"--explain",
		"",
	} {
		args := append([]string{"list"}, strings.Fields(line)...)
		if code, _, stderr := runLine(args...); code != 0 {
			t.Errorf("%s: exit %d, %q", line, code, stderr)
		}
	}

	// Modes stay in force across brackets, and the implicit --all takes the modes in force at its position.
	p := parseArgs(strings.Fields("list -i --type zfs --older-than 1d --or --inc a [ --match path --inc b --exc-r c --and --all ] --type btrfs --or --not [ --larger-than 1GB ] -ni --exc d --explain"))
	want := []filterStep{
		{action: "add", name: "all", fsType: "zfs", implicit: true},
		{action: "keep", name: "older-than", value: "1d", fsType: "zfs", typed: "--older-than"},
		{action: "add", name: "inc-glob", value: "a", ignoreCase: true, fsType: "zfs", typed: "--inc"},
		{action: "keep", name: "[", typed: "[", inner: []filterStep{
			{action: "add", name: "inc-glob", value: "b", ignoreCase: true, matchPath: true, fsType: "zfs", typed: "--inc"},
			{action: "remove", name: "exc-regex", value: "c", ignoreCase: true, matchPath: true, fsType: "zfs", typed: "--exc-r"},
			{action: "keep", name: "all", fsType: "zfs", typed: "--all"},
		}},
		{action: "add", not: true, name: "[", typed: "[", inner: []filterStep{
			{action: "add", name: "all", fsType: "btrfs", implicit: true},
			{action: "keep", name: "larger-than", value: "1GB", fsType: "btrfs", typed: "--larger-than"},
		}},
		{action: "remove", name: "exc-glob", value: "d", matchPath: true, fsType: "btrfs", typed: "--exc"},
	}
	if p.err != nil || !p.explain || !reflect.DeepEqual(p.steps, want) {
		t.Errorf("steps: err %v, explain %v, %#v", p.err, p.explain, p.steps)
	}
	if p := parseArgs([]string{"list", "--inc", "a"}); p.explain || len(p.steps) != 1 {
		t.Errorf("--explain set without it: %+v", p)
	}
	if p := parseArgs([]string{"list", "-i", "--type", "btrfs"}); !reflect.DeepEqual(p.steps, []filterStep{{action: "add", name: "all", fsType: "btrfs", implicit: true}}) {
		t.Errorf("a line without a filter: %#v", p.steps)
	}
}

// [dgmh8] What each step does to the list so far, one case per rule in Filters.
func TestFilterActions(t *testing.T) {
	var brief func(steps []filterStep) string
	brief = func(steps []filterStep) string {
		words := make([]string, len(steps))
		for k, st := range steps {
			w := st.action + " "
			if st.not {
				w += "!"
			}
			if st.name == "[" {
				w += "[" + brief(st.inner) + "]"
			} else {
				w += st.name
			}
			if st.implicit {
				w += "*"
			}
			words[k] = w
		}
		return strings.Join(words, ", ")
	}
	for line, want := range map[string]string{
		"--inc a":                               "add inc-glob",
		"--all":                                 "add all",
		"--exc a":                               "add all*, remove exc-glob",
		"--older-than 1d":                       "add all*, keep older-than",
		"--larger-than 1GB":                     "add all*, keep larger-than",
		"":                                      "add all*",
		"[ --inc a ]":                           "add [add inc-glob]",
		"[ --exc a ]":                           "add all*, keep [add all*, remove exc-glob]",
		"--not [ --inc a ]":                     "add all*, keep ![add inc-glob]",
		"--inc a --inc-r b":                     "add inc-glob, add inc-regex",
		"--inc a --or --inc b":                  "add inc-glob, add inc-glob",
		"--inc a --and --inc b":                 "add inc-glob, keep inc-glob",
		"--inc a -a --all":                      "add inc-glob, keep all",
		"--inc a --exc b":                       "add inc-glob, remove exc-glob",
		"--inc a --exc-r b":                     "add inc-glob, remove exc-regex",
		"--inc a --older-than 1d":               "add inc-glob, keep older-than",
		"--inc a --or --older-than 1d":          "add inc-glob, add older-than",
		"--inc a --not --newer-than 1d":         "add inc-glob, keep !newer-than",
		"--inc a --or --not --smaller-than 1GB": "add inc-glob, add !smaller-than",
		"--inc a -o [ --smaller-than 1GB ]":     "add inc-glob, add [add all*, keep smaller-than]",
		"--inc a [ --inc b ]":                   "add inc-glob, keep [add inc-glob]",
		"--older-than 1d -o --inc a":            "add all*, keep older-than, add inc-glob",
		"--older-than 1d -a --inc a":            "add all*, keep older-than, keep inc-glob",
		"[ [ --inc a ] ] --inc b":               "add [add [add inc-glob]], add inc-glob",
	} {
		p := parseArgs(append([]string{"list"}, strings.Fields(line)...))
		if got := brief(p.steps); p.err != nil || got != want {
			t.Errorf("%q: err %v, got %q, want %q", line, p.err, got, want)
		}
	}
}

// [dgmhk] --match path covers every pattern after it, regexes as well as wildcards, per Targets in design.md.
func TestMatchPathCoversRegex(t *testing.T) {
	p := parseArgs(strings.Fields("list --match path --inc-r ^/mnt/ --exc-r x --match name --inc-r y"))
	var got []bool
	for _, st := range p.steps {
		got = append(got, st.matchPath)
	}
	if p.err != nil || !reflect.DeepEqual(got, []bool{true, true, false}) {
		t.Errorf("matchPath on the regex steps: err %v, got %v, want [true true false]", p.err, got)
	}
	for line, want := range map[string]string{
		"--match path --inc-r a --inc b":           "add     --match path --inc-regex 'a'\nadd     --inc 'b'\n\n",
		"--inc a --match path --exc-r b --exc-r c": "add     --inc 'a'\nremove  --match path --exc-regex 'b'\nremove  --exc-regex 'c'\n\n",
	} {
		args := append(append([]string{"list"}, strings.Fields(line)...), "--explain")
		if code, stdout, stderr := runLine(args...); code != 0 || stdout != want {
			t.Errorf("%s: exit %d, %q, got\n%s\nwant\n%s", line, code, stderr, stdout, want)
		}
	}
}

// [dgk6j]
func TestExplain(t *testing.T) {
	cases := []struct {
		line []string
		want string
	}{
		// This is the example in design.md, word for word.
		{[]string{"delete", "--inc", "*_zfs-auto-snap_*", "--older-than", "60d", "--or", "[", "--inc-regex", "@before-", "--larger-than", "10GB", "--exc", "*keep*", "]", "--explain"},
			"add     --inc '*_zfs-auto-snap_*'\nkeep    --older-than 60d\nadd     [\n    add     --inc-regex '@before-'\n    keep    --larger-than 10GB\n    remove  --exc '*keep*'\n]\n\n"},
		{[]string{"list", "--explain"}, "No filters.\n\n"},
		{[]string{"list", "-i", "--match", "path", "--explain"}, "No filters.\n\n"},
		{[]string{"list", "--type", "btrfs", "--explain"}, "add     --type btrfs --all\n\n"},
		// create works on its targets, and a --type before one only limits that target.
		{[]string{"create", "--type", "zfs", "tank", "--explain"}, "No filters.\n\n"},
		{[]string{"create", "-i", "--type", "btrfs", "--match", "path", "tank", "pool", "--explain"}, "No filters.\n\n"},
		{[]string{"create", "tank", "--type", "zfs", "--explain"}, "No filters.\n\n"},
		{[]string{"--explain", "list", "--inc", "A", "[", "--inc", "B", "--or", "--inc", "C", "]"}, "add     --inc 'A'\nkeep    [\n    add     --inc 'B'\n    add     --inc 'C'\n]\n\n"},
		{[]string{"list", "-i", "--inc", "a", "--inc-r", "c", "-ni", "--exc", "d", "-i", "--older-than", "1d", "--explain"},
			"add     -i --inc 'a'\nadd     --inc-regex 'c'\nremove  -ni --exc 'd'\nkeep    --older-than 1d\n\n"},
		{[]string{"list", "-i", "[", "--inc", "a", "]", "--not", "[", "--newer-than", "2w", "]", "--explain"},
			"add     [\n    add     -i --inc 'a'\n]\nkeep    --not [\n    add     --all\n    keep    --newer-than 2w\n]\n\n"},
		{[]string{"list", "--inc", "it's", "--explain"}, `add     --inc 'it'\''s'` + "\n\n"},
		{[]string{"list", "--include-glob", "x", "--exclude-r", "y", "--begin-grp", "--exc", "z", "--end-group", "--explain"},
			"add     --inc 'x'\nremove  --exc-regex 'y'\nkeep    [\n    add     --all\n    remove  --exc 'z'\n]\n\n"},
		{[]string{"list", "--older-than", "1d", "-a", "--inc", "a", "-o", "--all", "--smaller-than=1MiB", "--explain"},
			"add     --all\nkeep    --older-than 1d\nkeep    --inc 'a'\nadd     --all\nkeep    --smaller-than 1MiB\n\n"},
		{[]string{"list", "--match", "path", "--type", "zfs", "--inc", "/mnt/*", "--match", "name", "--type", "all", "--exc", "b", "--inc-r", "c", "--explain"},
			"add     --type zfs --match path --inc '/mnt/*'\nremove  --type all --match name --exc 'b'\nadd     --inc-regex 'c'\n\n"},
		{[]string{"list", "[", "[", "--inc", "a", "]", "]", "--explain"}, "add     [\n    add     [\n        add     --inc 'a'\n    ]\n]\n\n"},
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

// [dgk6p] Random lines that pass give the same steps when their --explain text is read back the way a shell would, with --or or --and put back where the action needs one.
func TestExplainRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	values := map[string][]string{
		"--inc":         {"*_hourly", "it's", "a b", "a\nb", "◉STAR◉x", "[!a-c]*", "''", `a\'b`, "-x", "--or", "]", "$HOME", "/mnt/*"},
		"--inc-r":       {"@before-", "(?i)x y"},
		"--exc":         {"*keep*", "add", "]"},
		"--exc-r":       {"@before-", "^a'b$", `\.`},
		"--older-than":  {"36h", "6mon"},
		"--larger-than": {"10GB", "2GiB"},
	}
	pick := func(xs ...string) string { return xs[rng.IntN(len(xs))] }
	var line []string
	modes := func() {
		for rng.IntN(3) == 0 {
			switch rng.IntN(3) {
			case 0:
				line = append(line, pick("-i", "-ni", "--ignore-case", "--no-ignore-case"))
			case 1:
				line = append(line, "--type", pick("zfs", "btrfs", "all"))
			default:
				line = append(line, "--match="+pick("name", "path"))
			}
		}
	}
	// gen returns whether the line started with an --inc rather than from everything.
	var gen func(depth int) bool
	gen = func(depth int) bool {
		started, fromAll := false, false
		for k, n := 0, 1+rng.IntN(3); k < n; k++ {
			modes()
			kind := rng.IntN(4)
			if depth >= 3 && kind == 3 {
				kind = 2
			}
			switch kind {
			case 0:
				if k > 0 && (fromAll || rng.IntN(2) == 0) {
					line = append(line, pick("--or", "-o", "--and", "-a"))
				}
				if rng.IntN(4) == 0 {
					line = append(line, "--all")
				} else {
					o := pick("--inc", "--inc-r")
					line = append(line, o, pick(values[o]...))
				}
				started = started || k == 0
			case 1:
				o := pick("--exc", "--exc-r")
				line = append(line, o, pick(values[o]...))
				fromAll = fromAll || k == 0
			default:
				if k > 0 && rng.IntN(2) == 0 {
					line = append(line, pick("--or", "-o"))
				}
				not := rng.IntN(3) == 0
				if not {
					line = append(line, "--not")
				}
				if kind == 2 {
					o := pick("--older-than", "--larger-than")
					line = append(line, o, pick(values[o]...))
				} else {
					line = append(line, pick("[", "--begin-group"))
					innerStarted := gen(depth + 1)
					modes()
					line = append(line, pick("]", "--end-grp"))
					if k == 0 && innerStarted && !not {
						started = true
						continue
					}
				}
				fromAll = fromAll || k == 0
			}
		}
		return started
	}
	nested, implicit, negated := 0, 0, 0
	actions := map[string]int{}
	var count func(steps []filterStep, depth int)
	count = func(steps []filterStep, depth int) {
		for _, st := range steps {
			actions[st.action]++
			if st.not {
				negated++
			}
			if st.name == "[" {
				if depth > 0 {
					nested++
				}
				count(st.inner, depth+1)
			}
		}
	}
	for n := 0; n < 3000; n++ {
		line = []string{"delete", "tank"}
		gen(0)
		modes()
		line = append(line, "--explain")
		code, out, stderr := runLine(line...)
		if code != 0 {
			t.Fatalf("%q: exit %d, %q", line, code, stderr)
		}
		words, err := readExplain(out)
		if err != nil {
			t.Fatalf("%q: --explain gave %q, which %v", line, out, err)
		}
		again := parseArgs(append([]string{"delete", "tank"}, words...))
		if again.err != nil {
			t.Fatalf("%q: --explain gave %q, read back as %q, which fails with %v", line, out, words, again.err)
		}
		first := parseArgs(line)
		if a, b := clearImplicit(first.steps), clearImplicit(again.steps); !reflect.DeepEqual(a, b) {
			t.Fatalf("%q: --explain gave %q, which reads back as different steps:\n%#v\n%#v", line, out, a, b)
		}
		if first.steps[0].implicit {
			implicit++
		}
		count(first.steps, 0)
	}
	// The generator still makes each kind of line.
	if nested < 300 || implicit < 300 || negated < 300 || actions["add"] < 300 || actions["keep"] < 300 || actions["remove"] < 300 {
		t.Errorf("only %d nested brackets, %d implicit starts, %d --not, and actions %v", nested, implicit, negated, actions)
	}
}

// readExplain turns --explain text back into a line. It drops each action and puts back the --or or --and it needs, after the mode words.
func readExplain(out string) ([]string, error) {
	lines, err := shellLines(out)
	if err != nil {
		return nil, err
	}
	var words []string
	firstOnLine := []bool{true}
	for _, l := range lines {
		if len(l) == 1 && l[0] == "]" {
			words = append(words, "]")
			firstOnLine = firstOnLine[:len(firstOnLine)-1]
			continue
		}
		action, rest := l[0], l[1:]
		k := 0
	modes:
		for k < len(rest) {
			switch rest[k] {
			case "--type", "--match":
				k += 2
			case "-i", "-ni":
				k++
			default:
				break modes
			}
		}
		words = append(words, rest[:k]...)
		filter := rest[k]
		if filter == "--not" {
			filter = rest[k+1]
		}
		top := len(firstOnLine) - 1
		switch {
		case action == "keep" && (filter == "--inc" || filter == "--inc-regex" || filter == "--all"):
			words = append(words, "--and")
		case action == "add" && (filter == "[" || strings.HasSuffix(filter, "-than")) && !firstOnLine[top]:
			words = append(words, "--or")
		}
		firstOnLine[top] = false
		words = append(words, rest[k:]...)
		if filter == "[" {
			firstOnLine = append(firstOnLine, true)
		}
	}
	return words, nil
}

// shellLines reads single quotes, backslashes outside them, and blanks between words, which is all --explain writes. A newline outside quotes ends a line.
func shellLines(s string) ([][]string, error) {
	var lines [][]string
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
			if c == '\n' && len(words) > 0 {
				lines = append(lines, words)
				words = nil
			}
		default:
			w.WriteByte(c)
			inWord = true
		}
	}
	if quoted {
		return nil, errors.New("has a quote left open")
	}
	if inWord || len(words) > 0 {
		return nil, errors.New("doesn't end with a newline")
	}
	return lines, nil
}

func clearImplicit(steps []filterStep) []filterStep {
	out := make([]filterStep, len(steps))
	for k, st := range steps {
		st.implicit = false
		if st.inner != nil {
			st.inner = clearImplicit(st.inner)
		}
		out[k] = st
	}
	return clearTyped(out)
}

// clearTyped clears each step's typed spelling, since --explain prints the canonical names and the spellings would never match.
func clearTyped(steps []filterStep) []filterStep {
	out := make([]filterStep, len(steps))
	for k, st := range steps {
		st.typed = ""
		if st.inner != nil {
			st.inner = clearTyped(st.inner)
		}
		out[k] = st
	}
	return out
}

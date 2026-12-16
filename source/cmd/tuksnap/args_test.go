package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// [dgk64]
func TestParseCommands(t *testing.T) {
	// Each line has only what its command needs.
	for _, line := range [][]string{{"auto"}, {"create", "tank"}, {"list"}, {"delete", "--inc", "x"}, {"prune"}, {"rollback", "tank@x"}, {"install"}, {"uninstall"}} {
		var stdout, stderr bytes.Buffer
		if code := run(line, &stdout, &stderr); code != 0 || stdout.String() != passText(line) || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", line[0], code, stdout.String(), stderr.String())
		}
	}
	p := parseArgs([]string{"-y", "list", "tank/home@x", "--", "-odd", "--help"})
	if p.err != nil || p.command != "list" || !reflect.DeepEqual(p.targets, []target{{"tank/home@x", "all"}, {"-odd", "all"}, {"--help", "all"}}) || p.info != "" {
		t.Errorf("targets after --: %+v", p)
	}
	if p := parseArgs([]string{"--", "list"}); p.err != nil || p.command != "list" {
		t.Errorf("command after --: %+v", p)
	}
	for _, args := range [][]string{nil, {"-y"}, {"lists"}, {"LIST"}, {"help"}, {"tank", "list"}, {"--config", "list"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "tuksnap --help for the list") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
}

// [dgk65]
func TestParseOptions(t *testing.T) {
	for _, args := range [][]string{
		{"list", "-y", "--dry-run", "-dry-run", "--yes", "-yes", "--y"},
		{"--quiet", "list", "-quiet"},
		{"list", "-v", "--verbose", "-verbose", "--v"},
		{"list", "--vv", "-vv"},
		{"list", "--config=a"}, {"list", "-config", "a"}, {"list", "--config", "-a"}, {"list", "-config=a=b"},
		{"rollback", "--force", "tank@x"}, {"-force", "rollback", "tank@x"},
		{"delete", "--inc", "x"}, {"list", "-inc-g=x"}, {"list", "--inc-glob", "x"}, {"list", "--include", "x"}, {"list", "--include-g", "x"}, {"list", "--include-glob", "x"},
		{"list", "--exc", "x"}, {"list", "--exc-g", "x"}, {"list", "--exclude-glob", "x"},
		{"list", "--inc-r", "x"}, {"list", "--inc-regex", "x"}, {"list", "--include-r", "x"}, {"list", "--include-regex", "x"}, {"list", "--exc-r", "x"}, {"list", "--exclude-regex", "x"},
		{"list", "--older-than", "1d", "--newer-than=2h", "--larger-than", "1GB", "-smaller-than=2GiB"},
		{"list", "-i", "--inc", "x", "-ni", "--ignore-case", "--no-ignore-case"},
		{"list", "[", "--inc", "x", "--or", "--not", "--older-than", "1d", "]", "--or", "--begin-group", "--inc", "w", "-o", "--older-than", "1d", "--exc", "z", "--end-group", "--begin-grp", "--inc", "v", "-a", "--all", "--end-grp", "--type", "zfs", "--match", "path"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 || stdout.String() != passText(args) {
			t.Errorf("%q: exit %d, stderr %q", args, code, stderr.String())
		}
	}

	p := parseArgs([]string{"-y", "--dry-run", "list", "--vv", "--config", "--help", "tank"})
	if p.err != nil || !p.yes || !p.dryRun || p.level != "vv" || p.config != "--help" || p.info != "" || !reflect.DeepEqual(p.targets, []target{{"tank", "all"}}) {
		t.Errorf("parsed %+v", p)
	}
	p = parseArgs([]string{"delete", "--include-g=a=b", "--begin-group", "-exc-r", "-c", "]", "--older-than", "1d"})
	want := []filterArg{{"inc-glob", "a=b", "--include-g"}, {"[", "", "--begin-group"}, {"exc-regex", "-c", "-exc-r"}, {"]", "", "]"}, {"older-than", "1d", "--older-than"}}
	if p.err != nil || !reflect.DeepEqual(p.filters, want) {
		t.Errorf("filters %+v, err %v", p.filters, p.err)
	}
	if p := parseArgs([]string{"rollback", "-force", "tank@x"}); !p.force || p.err != nil {
		t.Errorf("--force: %+v", p)
	}
}

// [dgk66]
func TestParseErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"", "list"}, `"" isn't a command`},
		{[]string{""}, `"" isn't a command`},
		{[]string{"list", "--bogus"}, "--bogus isn't an option"},
		{[]string{"list", "--bogus=1"}, "--bogus isn't an option"},
		{[]string{"list", "-"}, "- isn't an option"},
		{[]string{"list", "---yes"}, "---yes isn't an option"},
		{[]string{"list", "--YES"}, "--YES isn't an option"},
		{[]string{"list", "-yv"}, "-yv isn't an option"},
		{[]string{"list", "--incl", "x"}, "--incl isn't an option"},
		{[]string{"list", "--yes=1"}, "--yes doesn't take a value"},
		{[]string{"list", "-y="}, "-y doesn't take a value"},
		{[]string{"list", "--help=x"}, "--help doesn't take a value"},
		{[]string{"list", "--config"}, "--config needs a file name after it"},
		{[]string{"list", "--config="}, "--config needs a file name after it"},
		{[]string{"list", "--config", ""}, "--config needs a file name after it"},
		{[]string{"list", "--inc"}, "--inc needs a pattern after it"},
		{[]string{"list", "--older-than"}, "--older-than needs an age after it"},
		{[]string{"list", "--larger-than="}, "--larger-than needs a size after it"},
		{[]string{"list", "--quiet", "--verbose"}, "--quiet and --verbose can't go together"},
		{[]string{"list", "-v", "--quiet"}, "-v and --quiet can't go together"},
		{[]string{"--quiet", "list", "--vv"}, "--quiet and --vv can't go together"},
		{[]string{"list", "--vv", "-v"}, "--vv and -v can't go together"},
		{[]string{"list", "--config=a", "--config", "b"}, "--config is given twice"},
		{[]string{"list", "--config=a", "-config", "b"}, "-config is given twice"},
		{[]string{"list", "--force"}, "--force only goes with rollback"},
		{[]string{"rollback", "--inc", "x"}, "--inc only goes with create, list, and delete"},
		{[]string{"prune", "["}, "[ only goes with create, list, and delete"},
		{[]string{"auto", "--explain"}, "--explain only goes with create, list, delete, and prune"},
		{[]string{"-i", "rollback"}, "-i only goes with create, list, and delete"},
		{[]string{"bogus", "--force"}, `"bogus" isn't a command`},
		{[]string{"list", "--bogus", "--force"}, "--bogus isn't an option"},
	}
	for _, c := range cases {
		name := strings.Join(c.args, " ")
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q, want exit 2 and nothing on stdout", name, code, stdout.String())
		}
		if want := "tuksnap: " + c.want; !strings.HasPrefix(stderr.String(), want) {
			t.Errorf("%q: stderr %q, want it to start %q", name, stderr.String(), want)
		}
		checkSpacing(t, name, stderr.String(), false)
		// An info option still wins on the same line, unless it's taken as the value of the option before it.
		last := c.args[len(c.args)-1]
		spec := options[strings.TrimLeft(last, "-")]
		swallowed := spec.value != ""
		stdout.Reset()
		stderr.Reset()
		withDonate := append(append([]string{}, c.args...), "--donate")
		code = run(withDonate, &stdout, &stderr)
		if swallowed && checkFilterValue(spec.name, "--donate") != nil {
			// --donate is taken as the value, then refused as an age or a size.
			if code != 2 || !strings.Contains(stderr.String(), `"--donate" isn't`) {
				t.Errorf("%q --donate: exit %d, stderr %q, want --donate refused as the value", name, code, stderr.String())
			}
		} else if swallowed && (code != 0 || stdout.String() != passText(withDonate)) {
			t.Errorf("%q --donate: exit %d, stdout %q, want --donate read as the value", name, code, stdout.String())
		}
		if !swallowed && (code != 0 || stdout.String() != donateText || stderr.Len() != 0) {
			t.Errorf("%q --donate: exit %d, stdout %q, stderr %q", name, code, stdout.String(), stderr.String())
		}
	}
}

// expandOptional expands the optional parts of a spelling as help writes it, so --inc[lude][-g[lob]] gives all 6.
func expandOptional(s string) []string {
	open := strings.IndexByte(s, '[')
	if open < 0 {
		return []string{s}
	}
	depth, end := 0, -1
	for k := open; k < len(s) && end < 0; k++ {
		switch s[k] {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				end = k
			}
		}
	}
	var out []string
	for _, rest := range expandOptional(s[end+1:]) {
		out = append(out, s[:open]+rest)
		for _, inner := range expandOptional(s[open+1 : end]) {
			out = append(out, s[:open]+inner+rest)
		}
	}
	return out
}

// [dgk68]
func TestHelpListsEveryOption(t *testing.T) {
	inHelp := map[string]bool{}
	for _, word := range regexp.MustCompile(`(?m)(?:^|[ ,])(--?[a-zA-Z][a-zA-Z\[\]-]*)`).FindAllStringSubmatch(helpText, -1) {
		for _, s := range expandOptional(word[1]) {
			inHelp[strings.TrimLeft(s, "-")] = true
		}
	}
	for s := range options {
		if !inHelp[s] {
			t.Errorf("the parser takes -%s, but --help doesn't list it", s)
		}
	}
	for s := range inHelp {
		if _, ok := options[s]; !ok {
			t.Errorf("--help lists -%s, but the parser doesn't take it", s)
		}
	}
	if len(inHelp) < 40 {
		t.Errorf("found only %d spellings in --help, so the scan is broken", len(inHelp))
	}
}

// [dgk69]
func TestParseOneDashOrTwo(t *testing.T) {
	for s, spec := range options {
		cmd := []string{"list"}
		switch spec.scope {
		case rollbackOnly:
			cmd = []string{"rollback", "tank@x"}
		case createOnly:
			cmd = []string{"create", "tank"}
		}
		// The grouping options need filters around them to make a line that passes.
		around := map[string][2][]string{"and": {{"--inc", "a"}, {"--inc", "b"}}, "or": {{"--inc", "a"}, {"--inc", "b"}}, "not": {nil, {"--older-than", "1d"}}, "[": {nil, {"--inc", "b", "]"}}, "]": {{"[", "--inc", "a"}, nil}}[spec.name]
		line := func(dashes string) []string {
			l := append(append([]string{}, cmd...), around[0]...)
			if l = append(l, dashes+s); spec.value != "" {
				l = append(l, sampleValue(spec))
			}
			return append(l, around[1]...)
		}
		one, two := parseArgs(line("-")), parseArgs(line("--"))
		if one.err != nil || two.err != nil {
			t.Errorf("-%s: errors %v and %v", s, one.err, two.err)
		}
		// Only the spellings differ, so they're cleared on copies, and two stays as parsed for the --s=x check below.
		spelled := func(p parsed) parsed {
			p.err, p.levelArg, p.typed = nil, "", nil
			p.filters = slices.Clone(p.filters)
			for i := range p.filters {
				p.filters[i].Typed = ""
			}
			p.steps = clearTyped(p.steps)
			return p
		}
		if !reflect.DeepEqual(spelled(one), spelled(two)) {
			t.Errorf("-%s and --%s differ: %+v and %+v", s, s, one, two)
		}
		if eq := parseArgs(append(append([]string{}, cmd...), "--"+s+"="+sampleValue(spec))); spec.value != "" && (eq.err != nil || !reflect.DeepEqual(eq.filters, two.filters) || eq.config != two.config || eq.desc != two.desc) {
			t.Errorf("--%s=x and --%s x differ: %+v and %+v", s, s, eq, two)
		}
	}
	p := parseArgs([]string{"list", "--", "[", "]", "--inc", "x"})
	if p.err != nil || len(p.filters) != 0 || !reflect.DeepEqual(p.targets, []target{{"[", "all"}, {"]", "all"}, {"--inc", "all"}, {"x", "all"}}) {
		t.Errorf("after --, brackets and options should be targets: %+v", p)
	}
}

// sampleValue returns a value that passes for the option, since an age or a size is checked.
func sampleValue(spec optSpec) string {
	switch spec.value {
	case "an age":
		return "1d"
	case "a size":
		return "1GB"
	case "zfs, btrfs, or all":
		return "zfs"
	case "name or path":
		return "path"
	}
	return "x"
}

// [dgk6a]
func TestParseRandomLines(t *testing.T) {
	pool := []string{"list", "delete", "rollback", "create", "tank", "tank/home@x", "", "-", "--", "---x", "--bogus", "=", "[", "]", "--help", "-h", "--version", "--about", "--donate", "--help=1", "--config=c", "-config", "--inc=a", "-exc-r", "--older-than", "-y", "--quiet", "-v", "--vv", "--force", "-i", "--not", "--or", "--begin-group", "--explain"}
	errLine := regexp.MustCompile(`^tuksnap: [^\n]+\.\n\n$`)
	texts := map[string]string{"help": helpText, "version": versionText() + "\n" + copyrightLine + "\n", "about": aboutText(), "donate": donateText, "": notYetText}
	rng := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < 20000; n++ {
		line := make([]string, rng.IntN(7))
		for k := range line {
			line[k] = pool[rng.IntN(len(pool))]
		}
		name := fmt.Sprintf("%q", line)
		p := parseArgs(line)
		var stdout, stderr bytes.Buffer
		code := run(line, &stdout, &stderr)
		switch {
		case p.info == "" && p.err != nil:
			if code != 2 || stdout.Len() != 0 || !errLine.MatchString(stderr.String()) {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 2 and one error line", name, code, stdout.String(), stderr.String())
			}
		case p.info == "" && p.explain:
			if code != 0 || stderr.Len() != 0 || stdout.String() != explainText(p.steps) {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 0 and the --explain text", name, code, stdout.String(), stderr.String())
			}
		case p.info == "" && p.command == "list" && len(p.targets) > 0:
			// No target names anything on the empty system.
			if code != 2 || stdout.Len() != 0 || !errLine.MatchString(stderr.String()) || !strings.HasPrefix(stderr.String(), "tuksnap: nothing is named ") {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 2 and nothing is named", name, code, stdout.String(), stderr.String())
			}
		case p.info == "" && (code != 0 || stderr.Len() != 0 || stdout.String() != passText(line)):
			t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 0 and the text for a passing line", name, code, stdout.String(), stderr.String())
		case p.info != "" && (code != 0 || stderr.Len() != 0 || stdout.String() != texts[p.info]):
			t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 0 and the %q text", name, code, stdout.String(), stderr.String(), p.info)
		}

		// A --help on the end wins over any error, unless it's a value or comes after --.
		swallowed := false
		for k := 0; k < len(line); k++ {
			if line[k] == "--" {
				swallowed = true
				break
			}
			if spec, ok := options[strings.TrimLeft(line[k], "-")]; ok && spec.value != "" && strings.HasPrefix(line[k], "-") && !strings.Contains(line[k], "=") {
				if k == len(line)-1 {
					swallowed = true
				}
				k++
			}
		}
		if swallowed {
			continue
		}
		stdout.Reset()
		stderr.Reset()
		want := texts[p.info]
		if p.info == "" {
			want = helpText
		}
		if code := run(append(line, "--help"), &stdout, &stderr); code != 0 || stdout.String() != want || stderr.Len() != 0 {
			t.Fatalf("%s --help: exit %d, stdout %q, stderr %q", name, code, stdout.String(), stderr.String())
		}
	}
}

// [dgk74]
func TestCommandArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"delete"}, "delete needs a filter"},
		{[]string{"delete", "tank"}, "delete needs a filter"},
		{[]string{"delete", "--explain"}, "delete needs a filter"},
		{[]string{"delete", "-i", "--explain"}, "delete needs a filter"},
		{[]string{"delete", "-y", "--dry-run", "--quiet"}, "delete needs a filter"},
		{[]string{"create"}, "create needs a target"},
		{[]string{"create", "--desc", "x"}, "create needs a target"},
		{[]string{"rollback"}, "rollback needs the snapshot to go back to"},
		{[]string{"rollback", "--force", "-y"}, "rollback needs the snapshot to go back to"},
		{[]string{"rollback", "tank@a", "tank@b"}, "rollback takes one snapshot, but got 2"},
		{[]string{"rollback", "tank@a", "--", "tank@b", "tank@c"}, "rollback takes one snapshot, but got 3"},
		{[]string{"auto", "tank"}, `auto takes its targets from the config, so "tank" can't go here`},
		{[]string{"prune", "tank", "pool"}, `prune takes its targets from the config, so "tank" can't go here`},
		{[]string{"install", "tank"}, `install doesn't take a target, so "tank" can't go here`},
		{[]string{"uninstall", "--", "-x"}, `uninstall doesn't take a target, so "-x" can't go here`},
		{[]string{"list", ""}, "a target can't be empty"},
		{[]string{"list", "tank", ""}, "a target can't be empty"},
		{[]string{"create", "", "tank"}, "a target can't be empty"},
		{[]string{"rollback", ""}, "a target can't be empty"},
		{[]string{"delete", "--inc", "x", ""}, "a target can't be empty"},
		{[]string{"auto", ""}, "a target can't be empty"},
		{[]string{"list", "--desc", "x"}, "--desc only goes with create"},
		{[]string{"rollback", "tank@x", "--description=x"}, "--description only goes with create"},
		{[]string{"create", "tank", "--desc"}, "--desc needs a description after it"},
		{[]string{"create", "tank", "--desc="}, "--desc needs a description after it"},
		{[]string{"create", "tank", "--desc", "a", "--description", "b"}, "--description is given twice"},
		{[]string{"create", "tank", "-description=a", "-description=b"}, "-description is given twice"},
		{[]string{"create", "tank", "--description=a", "-desc", "b"}, "-desc is given twice"},
		{[]string{"create", "tank", "-description=a/b"}, `-description can't have '/'`},
		// Scope errors come first, as they did before this check.
		{[]string{"rollback", "--inc", "x"}, "--inc only goes with create, list, and delete"},
	} {
		name := strings.Join(c.args, " ")
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if want := "tuksnap: " + c.want; code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want exit 2 and %q", name, code, stdout.String(), stderr.String(), want)
		}
		checkSpacing(t, name, stderr.String(), false)
		// An info option still wins. It goes first, so it isn't a value or after --.
		stdout.Reset()
		stderr.Reset()
		if code := run(append([]string{"--about"}, c.args...), &stdout, &stderr); code != 0 || stdout.String() != aboutText() {
			t.Errorf("%q --about: exit %d, stderr %q", name, code, stderr.String())
		}
	}

	for _, line := range [][]string{
		{"delete", "--inc", "x"}, {"delete", "tank", "pool", "--older-than", "1d"}, {"delete", "tank", "--exc-r", "x"}, {"delete", "tank", "[", "--larger-than", "1GB", "]"},
		{"create", "tank"}, {"create", "tank", "/mnt/data", "--desc", "before-kernel-upgrade"}, {"create", "--description=a.b_D-9", "tank"}, {"create", "tank", "--desc", "x_tuksnap_hourly"},
		{"rollback", "tank/home@x"}, {"rollback", "/opt/bsnaps/@/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly", "--force"}, {"rollback", "--", "-odd@x"},
		{"list"}, {"delete", "--all", "tank", "pool", "/mnt/data"},
		{"auto", "--quiet"}, {"prune", "--dry-run"}, {"install", "-y"}, {"uninstall"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(line, &stdout, &stderr); code != 0 || stdout.String() != passText(line) || stderr.Len() != 0 {
			t.Errorf("%q: exit %d, stderr %q", line, code, stderr.String())
		}
	}
	if p := parseArgs([]string{"create", "tank", "--desc", "x"}); p.err != nil || p.desc != "x" || !reflect.DeepEqual(p.targets, []target{{"tank", "all"}}) {
		t.Errorf("create: %+v", p)
	}
	if p := parseArgs([]string{"delete", "--explain", "--inc", "x"}); p.err != nil || !p.explain {
		t.Errorf("delete --explain with a filter: %+v", p)
	}
}

// [dgk75]
func TestDescription(t *testing.T) {
	long := strings.Repeat("a", maxDescLen)
	if len("0s7kf0g_20261101-010000_utcm0800_"+long) != 255 {
		t.Fatalf("a %d-byte description doesn't make a 255-byte name", maxDescLen)
	}
	for _, d := range []string{"x", "before-kernel-upgrade", "A.b_c_9-z", "tuksnap", "tuksnap-hourly", "x_tuksnap_", "_tuksnap_", long} {
		if err := checkDesc(d); err != nil {
			t.Errorf("%q: %v", d, err)
		}
	}
	for d, want := range map[string]string{
		"tuksnap_":               "can't start with tuksnap_",
		"tuksnap_hourly":         "can't start with tuksnap_",
		"TUKSNAP_hourly":         "can't start with tuksnap_",
		"Tuksnap_x":              "can't start with tuksnap_",
		"a/b":                    `can't have '/'`,
		"a b":                    `can't have ' '`,
		"a@b":                    `can't have '@'`,
		"a:b":                    `can't have ':'`,
		"a\tb":                   `can't have '\t'`,
		"a\nb":                   `can't have '\n'`,
		"café":                   `can't have 'é'`,
		"a\xffb":                 `can't have '�'`,
		"*":                      `can't have '*'`,
		long + "a":               "can be at most 222 characters, and this one has 223",
		long + "é":               `can't have 'é'`,
		"tuksnap_" + long:        "can't start with tuksnap_",
		strings.Repeat("é", 200): `can't have 'é'`,
	} {
		err := checkDesc(d)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v, want %q", d, err, want)
		}
		var stdout, stderr bytes.Buffer
		if code := run([]string{"create", "tank", "--desc", d}, &stdout, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), "tuksnap: --desc "+want) {
			t.Errorf("create --desc %q: exit %d, stderr %q", d, code, stderr.String())
		}
	}
}

// [dgk7e]
func TestDeleteNeedsAPickingFilter(t *testing.T) {
	// The loop walks the table, so a filter option added later is sorted too. One that picks snapshots passes alone, and the rest can't stand alone.
	lines := [][]string{{"delete", "["}, {"delete", "]"}, {"delete", "[", "]"}}
	picks := map[string]bool{"inc-glob": true, "exc-glob": true, "inc-regex": true, "exc-regex": true, "all": true, "older-than": true, "newer-than": true, "larger-than": true, "smaller-than": true}
	doesnt := map[string]bool{"ignore-case": true, "no-ignore-case": true, "[": true, "]": true, "and": true, "or": true, "not": true, "explain": true, "type": true, "match": true, "recursive": true}
	picking := 0
	for s, spec := range options {
		if spec.scope != filterCommands && spec.scope != nameFilterCommands && spec.scope != explainCommands {
			continue
		}
		if picks[spec.name] == doesnt[spec.name] {
			t.Errorf("--%s isn't sorted into one that picks snapshots or one that doesn't", s)
		}
		if !picks[spec.name] {
			if spec.value == "" {
				lines = append(lines, []string{"delete", "--" + s}, []string{"delete", "-" + s, "tank"})
			} else {
				lines = append(lines, []string{"delete", "--" + s, sampleValue(spec)}, []string{"delete", "tank", "-" + s + "=" + sampleValue(spec)})
			}
			continue
		}
		picking++
		// Each line has a target, since an --exc or an age first would need a start without one.
		l := []string{"delete", "tank", "--" + s}
		short := []string{"delete", "tank", "-" + s}
		if spec.value != "" {
			l = append(l, sampleValue(spec))
			short[2] += "=" + sampleValue(spec)
		}
		for _, line := range [][]string{l, short} {
			if code, stdout, stderr := runLine(line...); code != 0 || stdout != notYetText || stderr != "" {
				t.Errorf("%q: exit %d, stdout %q, stderr %q", line, code, stdout, stderr)
			}
		}
	}
	// The count covers --inc, --exc, their regex forms in every spelling, --all, and the 4 ages and sizes.
	if picking < 20 {
		t.Errorf("only %d spellings pick snapshots", picking)
	}
	for _, line := range lines {
		if code, _, stderr := runLine(line...); code != 2 || !strings.HasPrefix(stderr, "tuksnap: delete needs a filter") {
			t.Errorf("%q: exit %d, stderr %q", line, code, stderr)
		}
	}
}

// [dgk7f]
func TestEmptyTargetEveryCommand(t *testing.T) {
	least := map[string][]string{"create": {"tank"}, "delete": {"--inc", "x"}, "rollback": {"tank@x"}}
	for cmd := range commands {
		for _, line := range [][]string{
			append(append([]string{cmd}, least[cmd]...), ""),
			append([]string{cmd, ""}, least[cmd]...),
			append(append([]string{cmd}, least[cmd]...), "--", ""),
		} {
			if code, _, stderr := runLine(line...); code != 2 || !strings.HasPrefix(stderr, "tuksnap: a target can't be empty") {
				t.Errorf("%q: exit %d, stderr %q", line, code, stderr)
			}
		}
	}
}

// [dgmhd] create's targets or filters, the start rule, -r, the list options, and --type on targets.
func TestCreateAndStart(t *testing.T) {
	for _, line := range []string{
		"create tank pool /mnt/data",
		"create --inc tank/*",
		"create --all --exc *tmp*",
		"create [ --inc a ]",
		"create --inc-r x -o --not [ --exc y ]",
		"create -i --type zfs --match path --inc /mnt/*",
		"create --type zfs -i tank",
		"create tank -r",
		"create --recursive tank --desc before-upgrade",
		"delete tank --exc x",
		"delete tank pool --older-than 1d",
		"delete --all --older-than 1d",
		"delete --inc a --exc b",
		"delete [ --inc a ] --older-than 1d",
		"delete -r tank --all",
		"list --older-than 1d",
		"list -r",
		"list --names -H",
		"list --json --no-headers",
		"list -n",
		"rollback tank@x --no-save-current",
		"prune --explain",
	} {
		if code, stdout, stderr := runLine(strings.Fields(line)...); code != 0 || stdout != passText(strings.Fields(line)) || stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", line, code, stdout, stderr)
		}
	}
	if code, stdout, _ := runLine("create", "--inc", "a", "--explain"); code != 0 || stdout != "add     --inc 'a'\n\n" {
		t.Errorf("create --explain: exit %d, %q", code, stdout)
	}

	const noStart = " needs a target, or a first filter that's an --inc, an --all, or a [ that starts with one"
	for line, want := range map[string]string{
		"create tank --inc a":         "create takes targets or filters, but not both",
		"create --all tank":           "create takes targets or filters, but not both",
		"create tank [ --inc a ]":     "create takes targets or filters, but not both",
		"create tank --inc a --or":    "--or needs a filter option or [ after it",
		"create --older-than 1d tank": "--older-than only goes with list and delete",
		"create --larger-than 1GB":    "--larger-than only goes with list and delete",
		"create":                      "create" + noStart,
		"create --exc a":              "create" + noStart,
		"create --not [ --inc a ]":    "create" + noStart,
		"create [ --exc a ]":          "create" + noStart,
		"create -i --type zfs":        "create" + noStart,
		"delete --exc a":              "delete" + noStart,
		"delete --older-than 1d":      "delete" + noStart,
		"delete --not [ --inc a ]":    "delete" + noStart,
		"delete --type zfs":           "delete needs a filter, such as --inc or --older-than",
		"delete":                      "delete needs a filter, such as --inc or --older-than",
		"create --inc a -r":           "-r takes in what's under each target, so create needs a target with it",
		"delete --all --recursive":    "--recursive takes in what's under each target, so delete needs a target with it",
		"list --names --json":         "--names and --json can't go together",
		"list -json -names":           "-names and -json can't go together",
		"create tank --desc a:b":      "--desc can't have ':'",
		"rollback tank@x -r":          "-r only goes with create, list, and delete",
		"list --no-save-current":      "--no-save-current only goes with rollback",
		"delete --json --all":         "--json only goes with list",
		"create -H tank":              "-H only goes with list",
		"rollback --explain tank@x":   "--explain only goes with create, list, delete, and prune",
		"auto -r":                     "-r only goes with create, list, and delete",
		"create tank --match path -i -r --type all --inc x": "create takes targets or filters, but not both",
	} {
		code, stdout, stderr := runLine(strings.Fields(line)...)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "tuksnap: "+want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", line, code, stdout, stderr, want)
		}
		checkSpacing(t, line, stderr, false)
	}

	p := parseArgs(strings.Fields("list -n -r --names -H tank --type btrfs bf7/@home /mnt --type zfs pool -- --type"))
	want := []target{{"tank", "all"}, {"bf7/@home", "btrfs"}, {"/mnt", "btrfs"}, {"pool", "zfs"}, {"--type", "zfs"}}
	if p.err != nil || !p.dryRun || !p.recurse || !p.names || !p.noHeads || p.json || !reflect.DeepEqual(p.targets, want) {
		t.Errorf("list: %+v", p)
	}
	if p := parseArgs([]string{"rollback", "tank@x", "--no-save-current"}); p.err != nil || !p.noSave {
		t.Errorf("rollback: %+v", p)
	}
	if p := parseArgs([]string{"list", "--json"}); p.err != nil || !p.json {
		t.Errorf("list --json: %+v", p)
	}
}

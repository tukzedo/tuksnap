package main

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// One filter and what it does to the list so far. See Filters in design.md.
type filterStep struct {
	action     string // add, keep, or remove
	not        bool
	name       string // canonical, such as inc-glob, all, or "[" for a bracket
	value      string
	ignoreCase bool         // patterns only
	matchPath  bool         // patterns only
	fsType     string       // zfs, btrfs, or all; "" on a bracket
	implicit   bool         // the --all a line starts from when its first filter isn't an --inc
	inner      []filterStep // brackets only
	typed      string       // as typed, for errors; "" when implicit
}

var ageUnits = map[string]string{}

func init() {
	for unit, forms := range map[string][]string{
		"min": {"min", "mins", "minute", "minutes"},
		"h":   {"h", "hr", "hrs", "hour", "hours"},
		"d":   {"d", "day", "days"},
		"w":   {"w", "wk", "wks", "week", "weeks"},
		"mon": {"mon", "mons", "month", "months"},
		"y":   {"y", "yr", "yrs", "year", "years"},
	} {
		for _, f := range forms {
			ageUnits[f] = unit
		}
	}
}

// Gregorian average, so 12mon is 1y.
const ageYear = 365*24*time.Hour + 5*time.Hour + 49*time.Minute + 12*time.Second

var ageUnitLen = map[string]time.Duration{"min": time.Minute, "h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour, "mon": ageYear / 12, "y": ageYear}

// A time.Duration tops out a bit past 292 years, and past that it wraps negative, which would pick every snapshot.
const maxAgeYears = 292

// Exact, so the limit doesn't move with float rounding.
func ageDuration(v string) (time.Duration, error) {
	m := amount.FindStringSubmatch(v)
	unit := ""
	if m != nil {
		unit = ageUnits[strings.ToLower(m[2])]
	}
	if unit == "" {
		return 0, fmt.Errorf("%q isn't an age, such as 36h or 6mon. The units are min, h, d, w, mon, and y", v)
	}
	// amount already matched a number, so it can't fail.
	span, _ := new(big.Rat).SetString(m[1])
	span.Mul(span, new(big.Rat).SetInt64(int64(ageUnitLen[unit])))
	if span.Cmp(new(big.Rat).SetInt64(int64(maxAgeYears*ageYear))) > 0 {
		return 0, fmt.Errorf("%q is more than %d years, the longest age tuksnap takes", v, maxAgeYears)
	}
	ns, _ := span.Float64()
	return time.Duration(ns), nil
}

// 1000 or 1024 to the power of the index.
var sizeUnits = map[string]int{"b": 0, "kb": 1, "mb": 2, "gb": 3, "tb": 4, "pb": 5, "eb": 6, "kib": 1, "mib": 2, "gib": 3, "tib": 4, "pib": 5, "eib": 6}

var amount = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([A-Za-z]+)$`)

func isAmount(v string, units func(string) bool) bool {
	m := amount.FindStringSubmatch(v)
	if m == nil || !units(strings.ToLower(m[2])) {
		return false
	}
	_, err := strconv.ParseFloat(m[1], 64)
	return err == nil
}

// The names tuksnap takes between 2 escape marks. shcl's other names are for characters a snapshot name can't have.
var escapeNames = map[string]rune{"STAR": '*', "QUESTION_MARK": '?', "LEFT_BRACKET": '[', "RIGHT_BRACKET": ']', "BACKSLASH": '\\', "ESCAPE_CHAR": '◉'}

func escapedRune(name string) (rune, bool) {
	if r, ok := escapeNames[name]; ok {
		return r, true
	}
	hex, ok := strings.CutPrefix(name, "U+")
	if !ok || len(hex) == 0 || len(hex) > 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || !utf8.ValidRune(rune(n)) {
		return 0, false
	}
	return rune(n), true
}

// Turns a wildcard into an anchored regular expression. * and ? match a / too.
func globRegexp(pat string, ignoreCase bool) (string, error) {
	if !utf8.ValidString(pat) {
		return "", errors.New("has bytes that aren't UTF-8")
	}
	var re strings.Builder
	re.WriteString("(?s)")
	if ignoreCase {
		re.WriteString("(?i)")
	}
	re.WriteString("^")
	inClass := false
	var class []string // each piece is a literal as \x{..}, or a bare - for a range
	for rest := pat; rest != ""; {
		r, size := utf8.DecodeRuneInString(rest)
		rest = rest[size:]
		literal := r == '◉'
		if literal {
			name, after, found := strings.Cut(rest, "◉")
			if !found {
				return "", errors.New("has a ◉ without a partner. A real ◉ is ◉ESCAPE_CHAR◉")
			}
			esc, ok := escapedRune(name)
			if !ok {
				return "", fmt.Errorf("has an unknown escape %q", "◉"+name+"◉")
			}
			r, rest = esc, after
		}
		switch {
		case inClass && !literal && r == ']':
			if len(class) == 0 || (len(class) == 1 && class[0] == "^") {
				return "", errors.New("has an empty [ ]")
			}
			re.WriteString("[" + strings.Join(class, "") + "]")
			inClass, class = false, nil
		case inClass && !literal && r == '-' && len(class) > 0 && class[len(class)-1] != "^":
			class = append(class, "-")
		case inClass && !literal && (r == '!' || r == '^') && len(class) == 0:
			class = append(class, "^")
		case inClass:
			class = append(class, fmt.Sprintf(`\x{%x}`, r))
		case !literal && r == '[':
			inClass = true
		case !literal && r == '*':
			re.WriteString(".*")
		case !literal && r == '?':
			re.WriteString(".")
		default:
			re.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	if inClass {
		return "", errors.New("has a [ without a ] after it")
	}
	re.WriteString("$")
	if _, err := regexp.Compile(re.String()); err != nil {
		var se *syntax.Error
		if errors.As(err, &se) && se.Code == syntax.ErrInvalidCharRange {
			return "", errors.New("has a [ ] range that runs backward")
		}
		return "", errors.New("isn't a wildcard pattern")
	}
	return re.String(), nil
}

// Checked where the option is read, so the first error on the line is the one printed.
func checkFilterValue(name, v string) error {
	switch name {
	case "older-than", "newer-than":
		if _, err := ageDuration(v); err != nil {
			return err
		}
	case "larger-than", "smaller-than":
		if !isAmount(v, func(u string) bool { _, ok := sizeUnits[u]; return ok }) {
			return fmt.Errorf("%q isn't a size, such as 500MB or 2GiB", v)
		}
	case "inc-regex", "exc-regex":
		if _, err := regexp.Compile(v); err != nil {
			why := "it doesn't parse"
			var se *syntax.Error
			if errors.As(err, &se) {
				why = se.Code.String()
			}
			return fmt.Errorf("%q isn't a regular expression: %s", v, why)
		}
	case "inc-glob", "exc-glob":
		if _, err := globRegexp(v, false); err != nil {
			return fmt.Errorf("%q %s", v, err)
		}
	case "type":
		if v != "zfs" && v != "btrfs" && v != "all" {
			return fmt.Errorf("%q isn't zfs, btrfs, or all", v)
		}
	case "match":
		if v != "name" && v != "path" {
			return fmt.Errorf("%q isn't name or path", v)
		}
	}
	return nil
}

type filterBuilder struct {
	args       []filterArg
	pos        int
	ignoreCase bool
	matchPath  bool
	fsType     string
}

// Builds the steps from the filter options in order. A line without a filter is one implicit --all, with the modes at its end.
func buildFilters(args []filterArg) ([]filterStep, error) {
	b := filterBuilder{args: args, fsType: "all"}
	// line reads to the end, or fails on a stray ].
	steps, err := b.line("")
	if err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		steps = []filterStep{implicitAll(b.fsType)}
	}
	return steps, nil
}

func implicitAll(fsType string) filterStep {
	return filterStep{action: "add", name: "all", fsType: fsType, implicit: true}
}

// What a filter does without --or, --and, or --not in front.
func filterKind(name string) string {
	switch name {
	case "inc-glob", "inc-regex", "all":
		return "inc"
	case "exc-glob", "exc-regex":
		return "exc"
	}
	return "keep"
}

// The same at the top level and inside a bracket, since a bracket's inside is read as a line of its own. open is the bracket as typed, or "" at the top level.
func (b *filterBuilder) line(open string) ([]filterStep, error) {
	var steps []filterStep
	fromAll := false
	for b.pos < len(b.args) {
		a := b.args[b.pos]
		switch a.Name {
		case "ignore-case", "no-ignore-case":
			b.ignoreCase = a.Name == "ignore-case"
			b.pos++
			continue
		case "match":
			b.matchPath = a.Value == "path"
			b.pos++
			continue
		case "type":
			b.fsType = a.Value
			b.pos++
			continue
		case "]":
			if open == "" {
				return nil, fmt.Errorf("%s doesn't have a [ or --begin-group before it", a.Typed)
			}
			if len(steps) == 0 {
				return nil, fmt.Errorf("%s %s has nothing in it", open, a.Typed)
			}
			return steps, nil
		}
		fsType := b.fsType
		st, prefix, err := b.step(len(steps) == 0)
		if err != nil {
			return nil, err
		}
		kind := filterKind(st.name)
		if len(steps) == 0 {
			if kind == "inc" || (st.name == "[" && !st.not && st.inner[0].action == "add" && !st.inner[0].implicit) {
				st.action = "add"
				steps = append(steps, st)
				continue
			}
			fromAll = true
			steps = append(steps, implicitAll(fsType))
		}
		switch {
		case kind == "inc" && prefix == "" && fromAll:
			return nil, fmt.Errorf("%s on a line that started from everything needs --or to add, or --and to keep only what matches", st.shown())
		case kind == "inc" && prefix == "and":
			st.action = "keep"
		case kind == "inc":
			st.action = "add"
		case kind == "exc":
			st.action = "remove"
		case prefix == "or":
			st.action = "add"
		default:
			st.action = "keep"
		}
		steps = append(steps, st)
	}
	if open != "" {
		return nil, fmt.Errorf("%s doesn't have a ] or --end-group after it", open)
	}
	return steps, nil
}

// One [--or|--and] [--not] FILTER, with nothing between them. Returns the --or or --and, which the line turns into an action.
func (b *filterBuilder) step(first bool) (filterStep, string, error) {
	var st filterStep
	last := ""
	next := func() (filterArg, error) {
		b.pos++
		if b.pos >= len(b.args) {
			return filterArg{}, fmt.Errorf("%s needs a filter option or [ after it", last)
		}
		return b.args[b.pos], nil
	}
	a := b.args[b.pos]
	prefix := ""
	var err error
	prefixTyped := ""
	if a.Name == "or" || a.Name == "and" {
		if first {
			return st, "", fmt.Errorf("%s needs a filter before it", a.Typed)
		}
		prefix, prefixTyped, last = a.Name, a.Typed, a.Typed
		if a, err = next(); err != nil {
			return st, "", err
		}
	}
	if a.Name == "not" {
		st.not, last = true, a.Typed
		if a, err = next(); err != nil {
			return st, "", err
		}
		if a.Name == "or" && prefix == "" {
			return st, "", fmt.Errorf("%s goes after %s, as in %s %s", last, a.Typed, a.Typed, last)
		}
	}
	kind := filterKind(a.Name)
	switch a.Name {
	case "[":
		b.pos++
		if st.inner, err = b.line(a.Typed); err != nil {
			return st, "", err
		}
		b.pos++
		st.name, st.typed = "[", a.Typed
	case "inc-glob", "exc-glob", "inc-regex", "exc-regex", "all", "older-than", "newer-than", "larger-than", "smaller-than":
		b.pos++
		st.name, st.value, st.fsType, st.typed = a.Name, a.Value, b.fsType, a.Typed
		st.ignoreCase = b.ignoreCase && isPattern(a.Name)
		st.matchPath = b.matchPath && isPattern(a.Name)
	default:
		return st, "", fmt.Errorf("%s needs a filter option or [ after it", last)
	}
	name := st.shown()
	switch {
	case st.not && kind == "inc" && st.name == "all":
		return st, "", fmt.Errorf("%s can't go before %s", last, name)
	case st.not && kind == "inc":
		// Every spelling of an --inc has inc in it once, as every --exc has exc.
		return st, "", fmt.Errorf("%s can't go before %s. Use %s", last, name, strings.Replace(name, "inc", "exc", 1))
	case st.not && kind == "exc":
		return st, "", fmt.Errorf("%s can't go before %s. Use %s", last, name, strings.Replace(name, "exc", "inc", 1))
	case prefix == "and" && kind != "inc":
		return st, "", fmt.Errorf("%s goes only before an --inc or --all, so not before %s", prefixTyped, name)
	case prefix == "or" && kind == "exc":
		return st, "", fmt.Errorf("%s can't go before %s, since it would add everything that doesn't match. Use %s [ --all %s PATTERN ]", prefixTyped, name, prefixTyped, name)
	}
	return st, prefix, nil
}

func isPattern(name string) bool {
	return strings.HasSuffix(name, "-glob") || strings.HasSuffix(name, "-regex")
}

var explainNames = map[string]string{"inc-glob": "--inc", "exc-glob": "--exc", "[": "a bracket"}

// As typed, or the canonical name for an implicit --all. A bracket is "a bracket" either way.
func (st filterStep) shown() string {
	if st.typed == "" || st.name == "[" {
		return optName(st.name)
	}
	return st.typed
}

func optName(name string) string {
	if n := explainNames[name]; n != "" {
		return n
	}
	return "--" + name
}

// The modes explain has printed so far, so it prints one only where it changes.
type explainModes struct {
	ignoreCase bool
	matchPath  bool
	fsType     string
}

// One line per step, with what it does first. A bracket's steps are indented under it.
func explainText(steps []filterStep) string {
	if len(steps) == 0 || (len(steps) == 1 && steps[0].implicit && steps[0].fsType == "all") {
		return "No filters.\n\n"
	}
	var out strings.Builder
	explainSteps(&out, steps, "", &explainModes{fsType: "all"})
	out.WriteString("\n")
	return out.String()
}

func explainSteps(out *strings.Builder, steps []filterStep, indent string, m *explainModes) {
	for _, st := range steps {
		w := []string{fmt.Sprintf("%-7s", st.action)}
		if st.fsType != "" && st.fsType != m.fsType {
			m.fsType = st.fsType
			w = append(w, "--type", st.fsType)
		}
		if isPattern(st.name) && st.matchPath != m.matchPath {
			m.matchPath = st.matchPath
			match := "name"
			if st.matchPath {
				match = "path"
			}
			w = append(w, "--match", match)
		}
		if isPattern(st.name) && st.ignoreCase != m.ignoreCase {
			m.ignoreCase = st.ignoreCase
			caseOpt := "-ni"
			if st.ignoreCase {
				caseOpt = "-i"
			}
			w = append(w, caseOpt)
		}
		if st.not {
			w = append(w, "--not")
		}
		switch {
		case st.name == "[":
			out.WriteString(indent + strings.Join(append(w, "["), " ") + "\n")
			explainSteps(out, st.inner, indent+"    ", m)
			out.WriteString(indent + "]\n")
			continue
		case isPattern(st.name):
			w = append(w, optName(st.name), "'"+strings.ReplaceAll(st.value, "'", `'\''`)+"'")
		case st.name == "all":
			w = append(w, "--all")
		default:
			w = append(w, "--"+st.name, st.value)
		}
		out.WriteString(indent + strings.Join(w, " ") + "\n")
	}
}

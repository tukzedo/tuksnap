package main

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Groups joined by one kind of --and or --or. See Filters in design.md.
type filterExpr struct {
	op     string // "and" or "or", or "" with fewer than 2 groups
	groups [][]filterItem
}

type filterItem struct {
	widen      bool
	not        bool
	name       string // canonical, such as inc-glob, or "[" for a bracket
	value      string
	ignoreCase bool        // patterns only
	inner      *filterExpr // brackets only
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
		if !isAmount(v, func(u string) bool { return ageUnits[u] != "" }) {
			return fmt.Errorf("%q isn't an age, such as 36h or 6mon. The units are min, h, d, w, mon, and y", v)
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
	}
	return nil
}

type filterBuilder struct {
	args       []filterArg
	pos        int
	ignoreCase bool
}

// Builds the tree from the filter options in order. A line with only --explain or -i gives an empty tree.
func buildFilters(args []filterArg) (tree *filterExpr, explain bool, err error) {
	b := filterBuilder{}
	for _, a := range args {
		if a.Name == "explain" {
			explain = true
		} else {
			b.args = append(b.args, a)
		}
	}
	tree, err = b.expr(false)
	if err == nil && b.pos < len(b.args) {
		err = errors.New("a ] or --end-group doesn't have a [ before it")
	}
	return tree, explain, err
}

func (b *filterBuilder) expr(inBracket bool) (*filterExpr, error) {
	e := &filterExpr{}
	var group []filterItem
loop:
	for b.pos < len(b.args) {
		a := b.args[b.pos]
		switch a.Name {
		case "ignore-case", "no-ignore-case":
			b.ignoreCase = a.Name == "ignore-case"
			b.pos++
		case "and", "or":
			if len(group) == 0 {
				return nil, fmt.Errorf("--%s needs filters before it", a.Name)
			}
			if e.op != "" && e.op != a.Name {
				return nil, errors.New("--and and --or can't go together unless brackets say which goes first")
			}
			e.op, e.groups, group = a.Name, append(e.groups, group), nil
			b.pos++
		case "]":
			if !inBracket {
				return nil, errors.New("a ] or --end-group doesn't have a [ before it")
			}
			break loop
		default:
			item, err := b.item(len(group) == 0)
			if err != nil {
				return nil, err
			}
			group = append(group, item)
		}
	}
	switch {
	case len(group) > 0:
		e.groups = append(e.groups, group)
	case e.op != "":
		return nil, fmt.Errorf("--%s needs filters after it", e.op)
	case inBracket:
		return nil, errors.New("a [ ] has nothing in it")
	}
	return e, nil
}

func (b *filterBuilder) item(first bool) (filterItem, error) {
	var it filterItem
	next := func(after string) (filterArg, error) {
		b.pos++
		if b.pos >= len(b.args) {
			return filterArg{}, fmt.Errorf("--%s needs a filter option or [ after it", after)
		}
		return b.args[b.pos], nil
	}
	a := b.args[b.pos]
	var err error
	if a.Name == "widen" {
		if first {
			return it, errors.New("--widen can't be first in its group, since nothing has been dropped yet")
		}
		it.widen = true
		if a, err = next("widen"); err != nil {
			return it, err
		}
	}
	if a.Name == "not" {
		it.not = true
		if a, err = next("not"); err != nil {
			return it, err
		}
		if a.Name == "widen" {
			return it, errors.New("--widen goes before --not")
		}
	}
	switch a.Name {
	case "[":
		b.pos++
		inner, err := b.expr(true)
		if err != nil {
			return it, err
		}
		if b.pos >= len(b.args) {
			return it, errors.New("a [ or --begin-group doesn't have a ] after it")
		}
		b.pos++
		it.name, it.inner = "[", inner
	case "inc-glob", "exc-glob", "inc-regex", "exc-regex", "older-than", "newer-than", "larger-than", "smaller-than":
		b.pos++
		it.name, it.value = a.Name, a.Value
		it.ignoreCase = b.ignoreCase && isPattern(a.Name)
	default:
		prefix := "not"
		if !it.not {
			prefix = "widen"
		}
		return it, fmt.Errorf("--%s needs a filter option or [ after it", prefix)
	}
	return it, nil
}

func isPattern(name string) bool {
	return strings.HasSuffix(name, "-glob") || strings.HasSuffix(name, "-regex")
}

var explainNames = map[string]string{"inc-glob": "--inc", "exc-glob": "--exc"}

// Puts a bracket pair around every group, one top-level group to a line, and -i or -ni wherever the case of the next pattern changes.
func explainText(tree *filterExpr) string {
	if tree == nil || len(tree.groups) == 0 {
		return "No filters.\n\n"
	}
	var out strings.Builder
	ignoreCase := false
	for k, g := range tree.groups {
		if k > 0 {
			out.WriteString("--" + tree.op + " ")
		}
		out.WriteString("[ " + explainGroup(g, &ignoreCase) + " ]\n")
	}
	out.WriteString("\n")
	return out.String()
}

func explainGroup(g []filterItem, ignoreCase *bool) string {
	words := make([]string, 0, len(g))
	for _, it := range g {
		var w []string
		if isPattern(it.name) && it.ignoreCase != *ignoreCase {
			*ignoreCase = it.ignoreCase
			if it.ignoreCase {
				w = append(w, "-i")
			} else {
				w = append(w, "-ni")
			}
		}
		if it.widen {
			w = append(w, "--widen")
		}
		if it.not {
			w = append(w, "--not")
		}
		switch {
		case it.inner != nil && len(it.inner.groups) == 1:
			w = append(w, "[ "+explainGroup(it.inner.groups[0], ignoreCase)+" ]")
		case it.inner != nil:
			parts := make([]string, len(it.inner.groups))
			for k, ig := range it.inner.groups {
				parts[k] = "[ " + explainGroup(ig, ignoreCase) + " ]"
			}
			w = append(w, "[ "+strings.Join(parts, " --"+it.inner.op+" ")+" ]")
		case isPattern(it.name):
			name := explainNames[it.name]
			if name == "" {
				name = "--" + it.name
			}
			w = append(w, name, "'"+strings.ReplaceAll(it.value, "'", `'\''`)+"'")
		default:
			w = append(w, "--"+it.name, it.value)
		}
		words = append(words, strings.Join(w, " "))
	}
	return strings.Join(words, " ")
}

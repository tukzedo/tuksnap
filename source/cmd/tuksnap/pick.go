package main

import (
	"fmt"
	"math/big"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A filter step made ready to test, so each pattern compiles once however many snapshots there are.
type pickStep struct {
	filterStep
	re     *regexp.Regexp
	onPath bool
	span   time.Duration
	limit  *big.Rat
	steps  []pickStep // a bracket's inner, compiled
}

// Exact, so 1.5GB is 1500000000 and a huge size can't overflow.
func sizeBytes(v string) (*big.Rat, error) {
	m := amount.FindStringSubmatch(v)
	if m == nil {
		return nil, fmt.Errorf("%q isn't a size", v)
	}
	power, ok := sizeUnits[strings.ToLower(m[2])]
	if !ok {
		return nil, fmt.Errorf("%q isn't a size", v)
	}
	n, ok := new(big.Rat).SetString(m[1])
	if !ok {
		return nil, fmt.Errorf("%q isn't a size", v)
	}
	base := int64(1000)
	if strings.HasSuffix(strings.ToLower(m[2]), "ib") {
		base = 1024
	}
	unit := new(big.Int).Exp(big.NewInt(base), big.NewInt(int64(power)), nil)
	return n.Mul(n, new(big.Rat).SetInt(unit)), nil
}

func compileSteps(steps []filterStep) ([]pickStep, error) {
	out := make([]pickStep, 0, len(steps))
	for _, st := range steps {
		ps := pickStep{filterStep: st}
		var err error
		switch st.name {
		case "[":
			ps.steps, err = compileSteps(st.inner)
		case "inc-glob", "exc-glob":
			// A wildcard that starts with / is a path, as a target is.
			ps.onPath = st.matchPath || strings.HasPrefix(st.value, "/")
			var expr string
			if expr, err = globRegexp(st.value, st.ignoreCase); err == nil {
				ps.re, err = regexp.Compile(expr)
			}
		case "inc-regex", "exc-regex":
			ps.onPath = st.matchPath
			expr := st.value
			if st.ignoreCase {
				expr = "(?i)" + expr
			}
			ps.re, err = regexp.Compile(expr)
		case "older-than", "newer-than":
			ps.span, err = ageDuration(st.value)
		case "larger-than", "smaller-than":
			ps.limit, err = sizeBytes(st.value)
		}
		if err != nil {
			// The parser already checked each value, so this is a bug rather than a bad line.
			return nil, fmt.Errorf("%s %q can't be used: %v", st.shown(), st.value, err)
		}
		out = append(out, ps)
	}
	return out, nil
}

// Works on the steps in order, as Filters in design.md says. Keeps the order snaps came in.
func pick(steps []filterStep, snaps []snapshot, now time.Time) ([]snapshot, error) {
	cs, err := compileSteps(steps)
	if err != nil {
		return nil, err
	}
	in, _, err := applySteps(cs, snaps, nil, now)
	if err != nil {
		return nil, err
	}
	var out []snapshot
	for i, s := range snaps {
		if in[i] {
			out = append(out, s)
		}
	}
	return out, nil
}

// A line starts empty, inside a bracket too. add tests what isn't in the list yet, and keep and remove test what is. scope is what the step containing a bracket tests, so a size inside one is no error on a snapshot an earlier step left out. nil is every snapshot. unknown is what a step couldn't test, a snapshot without a path under a path pattern. That step leaves it out, whatever it does, and to the step containing the bracket it's unknown too, so --not can't put it back. Only a later add that matches it brings it in. So a line never picks what it can't test, and an --exc path keeps what it was meant to while the dataset isn't mounted. See Filters in design.md.
func applySteps(steps []pickStep, snaps []snapshot, scope []bool, now time.Time) (in, unknown []bool, err error) {
	in = make([]bool, len(snaps))
	unknown = make([]bool, len(snaps))
	for _, st := range steps {
		tested := make([]bool, len(snaps))
		for i := range snaps {
			tested[i] = (scope == nil || scope[i]) && in[i] != (st.action == "add")
		}
		var bracket, bracketUnknown []bool
		if st.name == "[" {
			if bracket, bracketUnknown, err = applySteps(st.steps, snaps, tested, now); err != nil {
				return nil, nil, err
			}
		}
		for i := range snaps {
			if !tested[i] {
				continue
			}
			m, known, err := st.matches(&snaps[i], now, bracket, bracketUnknown, i)
			if err != nil {
				return nil, nil, err
			}
			if !known {
				in[i], unknown[i] = false, true
				continue
			}
			in[i] = m != (st.action == "remove")
			unknown[i] = unknown[i] && !in[i]
		}
	}
	return in, unknown, nil
}

// --type is tested outside --not, so --type zfs --not --older-than 1d never picks a Btrfs snapshot. known is false when the step can't tell, as applySteps says.
func (st *pickStep) matches(s *snapshot, now time.Time, bracket, bracketUnknown []bool, i int) (m, known bool, err error) {
	if st.fsType != "" && st.fsType != "all" && st.fsType != s.fsType {
		return false, true, nil
	}
	switch st.name {
	case "[":
		if bracketUnknown[i] {
			return false, false, nil
		}
		m = bracket[i]
	case "all":
		m = true
	case "inc-glob", "exc-glob", "inc-regex", "exc-regex":
		subject := s.name
		if st.onPath {
			subject = s.path
		}
		if subject == "" {
			return false, false, nil
		}
		m = st.re.MatchString(subject)
	case "older-than":
		m = now.Sub(s.created) > st.span
	case "newer-than":
		m = now.Sub(s.created) < st.span
	case "larger-than", "smaller-than":
		if s.size < 0 {
			return false, true, fmt.Errorf("%s can't tell the size of %s, since Btrfs knows a snapshot's size only with full quotas on, rather than simple ones, and not while they wait for a rescan or while one runs. Quotas make sizes known, but they slow every write, and with many snapshots a create or a delete can hang the system. Use --type zfs to leave Btrfs out", st.shown(), s.name)
		}
		c := new(big.Rat).SetInt64(s.size).Cmp(st.limit)
		m = (c > 0 && st.name == "larger-than") || (c < 0 && st.name == "smaller-than")
	}
	return m != st.not, true, nil
}

// One kind of file system when every target and filter names the same one, so list doesn't read the other.
func kindsNeeded(p parsed) string {
	kind := ""
	mixed := false
	note := func(t string) {
		if kind == "" {
			kind = t
		} else if kind != t {
			mixed = true
		}
	}
	for _, t := range p.targets {
		note(t.fsType)
	}
	var walk func([]filterStep)
	walk = func(steps []filterStep) {
		for _, st := range steps {
			if st.name == "[" {
				walk(st.inner)
			} else {
				note(st.fsType)
			}
		}
	}
	walk(p.steps)
	if mixed || kind == "" {
		return "all"
	}
	return kind
}

// "a and b", or "a, b, and c", as the scope errors say it.
func joinAnd(names []string) string {
	if len(names) < 3 {
		return strings.Join(names, " and ")
	}
	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}

// The datasets and snapshots one target names, of the kind its --type allows, with each snapshot as its place in snaps, since 2 Btrfs snapshots can share a name. list and create both read a target this way. A Btrfs name can leave off its label, and then picking 2 is the usual error.
func matchTarget(sets []dataset, snaps []snapshot, t target) (foundSets []dataset, foundSnaps []int) {
	kindOK := func(fsType string) bool { return t.fsType == "all" || t.fsType == fsType }
	isPath := strings.HasPrefix(t.name, "/")
	// Tab completion types /tank/home/, and the kernel reads it as /tank/home. Still not a pattern, and errors quote it as typed.
	where := t.name
	if isPath {
		where = filepath.Clean(where)
	}
	for _, d := range sets {
		byPath := slices.Contains(d.paths, where)
		byName := d.name == t.name || (d.bare != "" && d.bare == t.name)
		if kindOK(d.fsType) && ((isPath && byPath) || (!isPath && byName)) {
			foundSets = append(foundSets, d)
		}
	}
	for i, s := range snaps {
		byName := s.name == t.name || (s.bare != "" && s.bare == t.name)
		if kindOK(s.fsType) && ((!isPath && byName) || (isPath && s.path == where)) {
			foundSnaps = append(foundSnaps, i)
		}
	}
	return foundSets, foundSnaps
}

// A name that comes up twice, such as a snapshot outside bsnaps named as a bsnaps one is, gets its path where it has one, so the error says which is which. Without a path, a snapshot gets its source and whether it's outside bsnaps. A dataset gets its file system type and its first path.
func foundNames(sets []dataset, snaps []snapshot, found []int) []string {
	var out, tells []string
	for _, d := range sets {
		tell := " (" + d.fsType + ")"
		if len(d.paths) > 0 {
			tell += " at " + d.paths[0]
		}
		out, tells = append(out, d.name), append(tells, tell)
	}
	for _, i := range found {
		s, tell := snaps[i], ""
		switch {
		case s.path != "":
			tell = " at " + s.path
		case s.source != "":
			tell = " from " + s.source
		}
		if s.path == "" && s.outside {
			tell += " outside bsnaps"
		}
		out, tells = append(out, s.name), append(tells, tell)
	}
	seen := map[string]int{}
	for _, n := range out {
		seen[n]++
	}
	for i, n := range out {
		if seen[n] > 1 {
			out[i] = n + tells[i]
		}
	}
	return out
}

// Whether c is under d for -r. On ZFS it's a child. On Btrfs it's a subvolume inside d, or one seen under where d is mounted on the same file system, as fstab sets up a flat layout. See Targets in design.md.
func setUnder(c, d dataset) bool {
	if c.fsType != d.fsType || c.fsID != d.fsID || c.name == d.name {
		return false
	}
	if c.fsType == "zfs" {
		return strings.HasPrefix(c.name, d.name+"/")
	}
	if d.topLevel() || strings.HasPrefix(c.bare, d.bare+"/") {
		return true
	}
	for _, p := range c.paths {
		for _, q := range d.paths {
			if p != q && underPath(p, q) {
				return true
			}
		}
	}
	return false
}

// Names alone can clash across 2 Btrfs file systems without labels. A dataset's name is unique on its own file system, but a snapshot's isn't, so snapshots are tracked by their place in snaps.
func fsKey(fsID, name string) string { return fsID + "\x00" + name }

// Each target names one dataset or snapshot, read as typed. -r takes in what's under each one. No target is every snapshot. A Btrfs snapshot belongs to the subvolume Btrfs recorded as its source, wherever it is. See Targets in design.md.
func resolveTargets(sets []dataset, snaps []snapshot, targets []target, recurse bool) ([]snapshot, error) {
	if len(targets) == 0 {
		return snaps, nil
	}
	byKey := map[string]dataset{}
	for _, d := range sets {
		byKey[fsKey(d.fsID, d.name)] = d
	}
	pickedSets := map[string]bool{}
	pickedSnaps := make([]bool, len(snaps))
	wholeFS := map[string]bool{}
	for _, t := range targets {
		foundSets, foundSnaps := matchTarget(sets, snaps, t)
		found := foundNames(foundSets, snaps, foundSnaps)
		switch {
		case len(found) == 0 && strings.ContainsAny(t.name, "*?["):
			return nil, fmt.Errorf("nothing is named %q. A target is read as typed, so use --inc for a pattern", t.name)
		case len(found) == 0:
			return nil, fmt.Errorf("nothing is named %q", t.name)
		case len(found) > 1:
			return nil, fmt.Errorf("%q picks more than one: %s", t.name, joinAnd(found))
		}
		for _, d := range foundSets {
			// -r on a top level is every snapshot on the file system, as on a ZFS pool, those without a known source too.
			if d.topLevel() {
				wholeFS[d.fsID] = wholeFS[d.fsID] || recurse
				continue
			}
			pickedSets[fsKey(d.fsID, d.name)] = true
			if recurse {
				for _, c := range sets {
					if !c.topLevel() && setUnder(c, d) {
						pickedSets[fsKey(c.fsID, c.name)] = true
					}
				}
			}
		}
		for _, ni := range foundSnaps {
			n := snaps[ni]
			pickedSnaps[ni] = true
			// As zfs destroy -r does, the same snapshot of each dataset or subvolume under it. A Btrfs snapshot outside bsnaps has no such name, even one called @@manual.
			snapName, ok := strings.CutPrefix(n.name, n.source+"@")
			if !recurse || n.source == "" || !ok || n.outside {
				continue
			}
			src, known := byKey[fsKey(n.fsID, n.source)]
			for i, s := range snaps {
				if s.outside || s.fsType != n.fsType || s.fsID != n.fsID || s.name != s.source+"@"+snapName {
					continue
				}
				zfsChild := s.fsType == "zfs" && strings.HasPrefix(s.source, n.source+"/")
				c, ok := byKey[fsKey(s.fsID, s.source)]
				if zfsChild || (known && ok && setUnder(c, src)) {
					pickedSnaps[i] = true
				}
			}
		}
	}
	var out []snapshot
	for i, s := range snaps {
		if (s.fsType == "btrfs" && wholeFS[s.fsID]) || pickedSets[fsKey(s.fsID, s.source)] || pickedSnaps[i] {
			out = append(out, s)
		}
	}
	return out, nil
}

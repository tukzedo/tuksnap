package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var commands = map[string]bool{"auto": true, "create": true, "list": true, "delete": true, "prune": true, "rollback": true, "install": true, "uninstall": true}

type scope int

const (
	anyCommand scope = iota
	rollbackOnly
	createOnly
	listOnly
	filterCommands     // ages and sizes, which describe snapshots
	nameFilterCommands // the filters that work on names, the modes, and -r
	explainCommands
)

var scopeCommands = map[scope][]string{
	rollbackOnly:       {"rollback"},
	createOnly:         {"create"},
	listOnly:           {"list"},
	filterCommands:     {"list", "delete"},
	nameFilterCommands: {"create", "list", "delete"},
	explainCommands:    {"create", "list", "delete", "prune"},
}

func (s scope) takes(command string) bool {
	return s == anyCommand || slices.Contains(scopeCommands[s], command)
}

// "list and delete", or "create, list, and delete".
func (s scope) String() string {
	return joinAnd(scopeCommands[s])
}

type optSpec struct {
	name  string // canonical, without dashes
	value string // what the value is called in an error, or "" for a flag
	scope scope
}

// Every spelling, without its dashes. One dash or two both work, so -h, --h, -help, and --help are all the same.
var options = func() map[string]optSpec {
	m := map[string]optSpec{}
	add := func(spec optSpec, spellings ...string) {
		for _, s := range spellings {
			m[s] = spec
		}
	}
	add(optSpec{name: "help"}, "h", "help")
	add(optSpec{name: "version"}, "version")
	add(optSpec{name: "about"}, "about")
	add(optSpec{name: "donate"}, "donate")
	add(optSpec{name: "yes"}, "y", "yes")
	add(optSpec{name: "dry-run"}, "n", "dry-run")
	add(optSpec{name: "quiet"}, "quiet")
	add(optSpec{name: "verbose"}, "v", "verbose")
	add(optSpec{name: "vv"}, "vv")
	add(optSpec{name: "config", value: "a file name"}, "config")
	add(optSpec{name: "force", scope: rollbackOnly}, "force")
	add(optSpec{name: "no-save-current", scope: rollbackOnly}, "no-save-current")
	add(optSpec{name: "recursive", scope: nameFilterCommands}, "r", "recursive")
	add(optSpec{name: "names", scope: listOnly}, "names")
	add(optSpec{name: "json", scope: listOnly}, "json")
	add(optSpec{name: "no-headers", scope: listOnly}, "H", "no-headers")
	add(optSpec{name: "desc", value: "a description", scope: createOnly}, "desc", "description")

	// --inc[lude][-g[lob]] and the rest, spelled out.
	for _, verb := range [][2]string{{"inc", "include"}, {"exc", "exclude"}} {
		for _, kind := range [][3]string{{"glob", "-g", "-glob"}, {"regex", "-r", "-regex"}} {
			spec := optSpec{name: verb[0] + "-" + kind[0], value: "a pattern", scope: nameFilterCommands}
			for _, v := range verb {
				add(spec, v+kind[1], v+kind[2])
				if kind[0] == "glob" {
					add(spec, v)
				}
			}
		}
	}
	for _, s := range []string{"older-than", "newer-than"} {
		add(optSpec{name: s, value: "an age", scope: filterCommands}, s)
	}
	for _, s := range []string{"larger-than", "smaller-than"} {
		add(optSpec{name: s, value: "a size", scope: filterCommands}, s)
	}
	add(optSpec{name: "ignore-case", scope: nameFilterCommands}, "i", "ignore-case")
	add(optSpec{name: "no-ignore-case", scope: nameFilterCommands}, "ni", "no-ignore-case")
	add(optSpec{name: "[", scope: nameFilterCommands}, "begin-grp", "begin-group")
	add(optSpec{name: "]", scope: nameFilterCommands}, "end-grp", "end-group")
	for _, s := range []string{"and", "or", "not", "all"} {
		add(optSpec{name: s, scope: nameFilterCommands}, s)
	}
	add(optSpec{name: "or", scope: nameFilterCommands}, "o")
	add(optSpec{name: "and", scope: nameFilterCommands}, "a")
	add(optSpec{name: "type", value: "zfs, btrfs, or all", scope: nameFilterCommands}, "type")
	add(optSpec{name: "match", value: "name or path", scope: nameFilterCommands}, "match")
	add(optSpec{name: "explain", scope: explainCommands}, "explain")
	return m
}()

// One filter option or bracket, in the order given. Name is canonical, so --include-g and -inc are both inc-glob, and --begin-group is [.
type filterArg struct {
	Name  string
	Value string
	Typed string // as typed, for errors
}

type target struct {
	name   string
	fsType string // the last --type before it, or all
}

type parsed struct {
	info     string // the first info option on the line, which wins over any error
	command  string
	hasCmd   bool // an empty command is still one
	targets  []target
	yes      bool
	dryRun   bool
	force    bool
	level    string // quiet, verbose, or vv; "" means verbose
	levelArg string // as typed, for the error
	config   string
	hasConf  bool
	desc     string
	hasDesc  bool
	typed    map[string]string // each option's first spelling, as typed, for errors
	filters  []filterArg
	steps    []filterStep // built from filters once the line passes
	explain  bool
	recurse  bool
	names    bool
	json     bool
	noHeads  bool
	noSave   bool // --no-save-current
	err      error
}

func (p *parsed) fail(format string, a ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, a...)
	}
}

// Goes on past an error, so an info option later on the line still wins, as getopt programs do.
func parseArgs(args []string) parsed {
	var p parsed
	// Options that only some commands take, as typed. Checked once the command is known.
	type scopedArg struct {
		typed string
		scope scope
	}
	var scoped []scopedArg
	endOfOptions := false
	fsType := "all"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endOfOptions && arg == "--" {
			endOfOptions = true
			continue
		}
		if !endOfOptions && (arg == "[" || arg == "]") {
			p.filters = append(p.filters, filterArg{Name: arg, Typed: arg})
			scoped = append(scoped, scopedArg{arg, nameFilterCommands})
			continue
		}
		if endOfOptions || !strings.HasPrefix(arg, "-") {
			if !p.hasCmd {
				p.command, p.hasCmd = arg, true
			} else {
				p.targets = append(p.targets, target{arg, fsType})
			}
			continue
		}

		typed, value, hasValue := strings.Cut(arg, "=")
		spec, known := options[strings.TrimPrefix(typed[1:], "-")]
		if !known {
			p.fail("%s isn't an option", typed)
			continue
		}
		if spec.value == "" {
			if hasValue {
				p.fail("%s doesn't take a value", typed)
				continue
			}
		} else if !hasValue {
			// The next argument is the value even when it starts with a dash, so --config --help reads --help as the file.
			if i+1 >= len(args) {
				p.fail("%s needs %s after it", typed, spec.value)
				continue
			}
			i++
			value = args[i]
		}
		if spec.value != "" && value == "" {
			p.fail("%s needs %s after it", typed, spec.value)
			continue
		}
		if spec.scope != anyCommand {
			scoped = append(scoped, scopedArg{typed, spec.scope})
		}
		if _, seen := p.typed[spec.name]; !seen {
			if p.typed == nil {
				p.typed = map[string]string{}
			}
			p.typed[spec.name] = typed
		}

		switch spec.name {
		case "help", "version", "about", "donate":
			if p.info == "" {
				p.info = spec.name
			}
		case "yes":
			p.yes = true
		case "dry-run":
			p.dryRun = true
		case "explain":
			p.explain = true
		case "recursive":
			p.recurse = true
		case "names":
			p.names = true
		case "json":
			p.json = true
		case "no-headers":
			p.noHeads = true
		case "no-save-current":
			p.noSave = true
		case "force":
			p.force = true
		case "quiet", "verbose", "vv":
			if p.level != "" && p.level != spec.name {
				p.fail("%s and %s can't go together", p.levelArg, typed)
				continue
			}
			p.level, p.levelArg = spec.name, typed
		case "config":
			if p.hasConf {
				p.fail("%s is given twice", typed)
				continue
			}
			p.config, p.hasConf = value, true
		case "desc":
			if p.hasDesc {
				p.fail("%s is given twice", typed)
				continue
			}
			p.desc, p.hasDesc = value, true
		default:
			if err := checkFilterValue(spec.name, value); err != nil {
				p.fail("%s %s", typed, err)
				continue
			}
			if spec.name == "type" {
				fsType = value
			}
			p.filters = append(p.filters, filterArg{Name: spec.name, Value: value, Typed: typed})
		}
	}

	switch {
	case !p.hasCmd:
		p.fail("no command was given. Run tuksnap --help for the list")
	case !commands[p.command]:
		p.fail("%q isn't a command. Run tuksnap --help for the list", p.command)
	default:
		for _, a := range scoped {
			if !a.scope.takes(p.command) {
				p.fail("%s only goes with %s", a.typed, a.scope)
			}
		}
		checkCommand(&p)
	}
	if p.err == nil {
		var err error
		if p.steps, err = buildFilters(p.filters); err != nil {
			p.fail("%s", err)
		} else {
			checkStart(&p)
		}
		// create works on its targets, so a --type or -i before them isn't a filter.
		if p.command == "create" && len(p.targets) > 0 {
			p.steps = nil
		}
	}
	return p
}

// The key, time, and offset in front of a description take 33 bytes, which leaves this much of the 255 that ZFS and Btrfs both allow. A ZFS dataset's name counts too, but that can't be checked until the target is known.
const maxDescLen = 255 - len("0s7kf0g_20261101-010000_utcm0800_")

// What each command needs from the line. Only the line is checked, never the system, so refusing to roll back the running root comes in a later step.
func checkCommand(p *parsed) {
	for _, t := range p.targets {
		if t.name == "" {
			p.fail("a target can't be empty")
			return
		}
	}
	switch p.command {
	case "auto", "prune":
		if len(p.targets) > 0 {
			p.fail("%s takes its targets from the config, so %q can't go here", p.command, p.targets[0].name)
		}
	case "install", "uninstall":
		if len(p.targets) > 0 {
			p.fail("%s doesn't take a target, so %q can't go here", p.command, p.targets[0].name)
		}
	case "create":
		if p.hasDesc {
			if err := checkDesc(p.desc); err != nil {
				p.fail("%s %s", p.typed["desc"], err)
			}
		}
	case "rollback":
		if n := len(p.targets); n == 0 {
			p.fail("rollback needs the snapshot to go back to")
		} else if n > 1 {
			p.fail("rollback takes one snapshot, but got %d", n)
		}
	case "list":
		if p.names && p.json {
			p.fail("%s and %s can't go together", p.typed["names"], p.typed["json"])
		}
	case "delete":
		for _, f := range p.filters {
			if picksSnapshots(f.Name) {
				return
			}
		}
		p.fail("delete needs a filter, such as --inc or --older-than")
	}
}

// After the filters are built, so a mistake in them is the error printed. See Filters in design.md for the start rule.
func checkStart(p *parsed) {
	if p.command != "create" && p.command != "delete" {
		return
	}
	if p.command == "create" && len(p.targets) > 0 {
		for _, f := range p.filters {
			if !isMode(f.Name) {
				p.fail("create takes targets or filters, but not both")
				return
			}
		}
	}
	if len(p.targets) == 0 && p.steps[0].implicit {
		p.fail("%s needs a target, or a first filter that's an --inc, an --all, or a [ that starts with one", p.command)
	} else if len(p.targets) == 0 && p.recurse {
		p.fail("%s takes in what's under each target, so %s needs a target with it", p.typed["recursive"], p.command)
	}
}

// Changes how the filters after it work, but isn't a step itself.
func isMode(name string) bool {
	return name == "ignore-case" || name == "no-ignore-case" || name == "type" || name == "match"
}

// -i, --type, a bracket, or --explain alone doesn't pick anything, so it can't stand in for a filter.
func picksSnapshots(name string) bool {
	return filterKind(name) != "keep" || strings.HasSuffix(name, "-than")
}

// Only what ZFS, Btrfs, and LVM all take in a name, without ZFS's space, so one description works on every target.
func checkDesc(d string) error {
	if strings.HasPrefix(strings.ToLower(d), "tuksnap_") {
		return errors.New("can't start with tuksnap_, since those are the automatic snapshots")
	}
	for _, c := range d {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("_-.", c) {
			return fmt.Errorf("can't have %q, only letters, digits, and the marks in \"_-.\"", c)
		}
	}
	if len(d) > maxDescLen {
		return fmt.Errorf("can be at most %d characters, and this one has %d", maxDescLen, len(d))
	}
	return nil
}

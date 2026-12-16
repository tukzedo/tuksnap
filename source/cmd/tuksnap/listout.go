package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	noSnapshotsText = "No snapshots.\n\n"
	dryRunHead      = "Would run these commands, which only read:\n\n"
	dryRunNoneText  = "Wouldn't run any commands, since there's no ZFS or mounted Btrfs to read.\n\n"
	dryRunNoZFS     = "Wouldn't run any commands, since there's no ZFS to read.\n\n"
	dryRunNoBtrfs   = "Wouldn't run any commands, since there's no mounted Btrfs to read.\n\n"
)

// What list reads, for a run or a dry run. The kind comes from --type, so --type btrfs never calls zfs.
func listCommands(sys *system, fsType string, mounts []mount) []command {
	var cmds []command
	if fsType != "btrfs" {
		if _, ok := sys.look("zfs"); ok {
			cmds = append(cmds, zfsListCmd)
		}
	}
	if fsType != "zfs" {
		if _, ok := sys.look("btrfs"); ok {
			for _, fsys := range btrfsFileSystems(mounts) {
				cmds = append(append(cmds, btrfsCommands(fsys)...), btrfsSizeCommands(fsys)...)
			}
		}
	}
	return cmds
}

// A program that isn't found is left out, since it wouldn't run. With nothing to run, dryRunText says only what fsType had listCommands look for.
func dryRunText(cmds []command, fsType string) string {
	if len(cmds) == 0 {
		switch fsType {
		case "zfs":
			return dryRunNoZFS
		case "btrfs":
			return dryRunNoBtrfs
		}
		return dryRunNoneText
	}
	var b strings.Builder
	b.WriteString(dryRunHead)
	for _, c := range cmds {
		b.WriteString(c.String() + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// Returns the exit code. A file system that can't be read is a warning, and the rest still prints, as find does with a folder it can't read. A target or a size that can't be tested is exit 2, after the warnings.
func runList(sys *system, p parsed, stdout, stderr io.Writer) (int, error) {
	kind := kindsNeeded(p)
	var warnings []string
	// ZFS without them takes its paths from zfs, so only Btrfs needs the warning.
	mounts, err := readMounts(sys)
	if err != nil && kind != "zfs" {
		warnings = append(warnings, fmt.Sprintf("tuksnap: can't read the mounts: %s.\n", err))
	}
	code := 0
	warn := func() {
		if len(warnings) > 0 {
			code = 1
			// stdout still gets the rest, so a stderr that can't take this changes nothing.
			_, _ = fmt.Fprint(stderr, strings.Join(warnings, "")+"\n")
		}
	}
	if p.dryRun {
		warn()
		_, err := fmt.Fprint(stdout, dryRunText(listCommands(sys, kind, mounts), kind))
		return code, err
	}
	var sets []dataset
	var snaps []snapshot
	if kind != "btrfs" {
		zd, zs, err := listZFS(sys, mounts)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("tuksnap: can't read the ZFS snapshots: %s.\n", err))
		}
		sets, snaps = append(sets, zd...), append(snaps, zs...)
	}
	if kind != "zfs" {
		bd, bs, bw := listBtrfs(sys, mounts)
		sets, snaps, warnings = append(sets, bd...), append(snaps, bs...), append(warnings, bw...)
	}
	warn()
	snaps, err = resolveTargets(sets, snaps, p.targets, p.recurse)
	if err == nil {
		snaps, err = pick(p.steps, snaps, sys.now)
	}
	if err != nil {
		// Already failing with 2, so a stderr that can't take the message changes nothing.
		_, _ = fmt.Fprintf(stderr, "tuksnap: %s.\n\n", err)
		return 2, nil
	}
	sortSnapshots(snaps)
	var out string
	switch {
	case p.json:
		out = listJSON(snaps, sys.loc)
	case p.names:
		out = listNames(snaps, !p.noHeads)
	default:
		out = listTable(snaps, sys.loc, !p.noHeads)
	}
	_, err = fmt.Fprint(stdout, out)
	return code, err
}

// By source, then oldest first, then name. See Output in design.md.
func sortSnapshots(snaps []snapshot) {
	slices.SortStableFunc(snaps, func(a, b snapshot) int {
		if c := compareParts(a.source, b.source); c != 0 {
			return c
		}
		if c := a.created.Compare(b.created); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
}

// One / part at a time, so tank/home/user comes right after tank/home, ahead of tank/home-old, as zfs list has it.
func compareParts(a, b string) int {
	for {
		pa, ra, moreA := strings.Cut(a, "/")
		pb, rb, moreB := strings.Cut(b, "/")
		if c := strings.Compare(pa, pb); c != 0 {
			return c
		}
		switch {
		case !moreA && !moreB:
			return 0
		case !moreA:
			return -1
		case !moreB:
			return 1
		}
		a, b = ra, rb
	}
}

// IEC units with 3 significant figures, as 1.23 GiB, 12.3 MiB, and 123 KiB. Under 1024 is plain bytes.
func formatSize(n int64) string {
	if n < 0 {
		return "-"
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	v := float64(n) / 1024
	u := 0
	for v >= 1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	// Rounding can carry into the next digit, so 9.999 is 10.0 rather than 10.00.
	s := fmt.Sprintf("%.2f", v)
	if v >= 100 || s == "100.00" {
		s = fmt.Sprintf("%.0f", v)
		if s == "1024" && u < len(units)-1 {
			s, u = "1.00", u+1
		}
	} else if v >= 10 || s == "10.00" {
		s = fmt.Sprintf("%.1f", v)
		if s == "100.0" {
			s = "100"
		}
	}
	return s + " " + units[u]
}

func notes(s snapshot) string {
	var n []string
	if s.held {
		n = append(n, "held")
	}
	if s.cloned {
		n = append(n, "cloned")
	}
	return strings.Join(n, ", ")
}

const createdLayout = "2006-01-02 15:04:05"

func listTable(snaps []snapshot, loc *time.Location, header bool) string {
	if len(snaps) == 0 {
		return noSnapshotsText
	}
	rows := make([][4]string, 0, len(snaps)+1)
	if header {
		rows = append(rows, [4]string{"NAME", "CREATED", "SIZE", "NOTES"})
	}
	for _, s := range snaps {
		created := "-"
		if !s.created.IsZero() {
			created = s.created.In(loc).Format(createdLayout)
		}
		rows = append(rows, [4]string{s.name, created, formatSize(s.size), notes(s)})
	}
	var w [3]int
	for _, r := range rows {
		for i := range w {
			w[i] = max(w[i], utf8.RuneCountInString(r[i]))
		}
	}
	var b strings.Builder
	for _, r := range rows {
		line := pad(r[0], w[0], false) + "  " + pad(r[1], w[1], false) + "  " + pad(r[2], w[2], true) + "  " + r[3]
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

func pad(s string, width int, right bool) string {
	fill := strings.Repeat(" ", max(0, width-utf8.RuneCountInString(s)))
	if right {
		return fill + s
	}
	return s + fill
}

func listNames(snaps []snapshot, header bool) string {
	var b strings.Builder
	if header {
		b.WriteString("NAME\n")
	}
	for _, s := range snaps {
		b.WriteString(s.name + "\n")
	}
	return b.String()
}

// The format number lets fields be added later. See Output in design.md.
type jsonList struct {
	Format    int            `json:"format"`
	Snapshots []jsonSnapshot `json:"snapshots"`
}

type jsonSnapshot struct {
	Name    string  `json:"name"`
	Type    string  `json:"type"`
	Source  *string `json:"source"`
	Path    *string `json:"path"`
	Created *string `json:"created"`
	Size    *int64  `json:"size"`
	Held    bool    `json:"held"`
	Cloned  bool    `json:"cloned"`
}

func listJSON(snaps []snapshot, loc *time.Location) string {
	doc := jsonList{Format: 1, Snapshots: make([]jsonSnapshot, 0, len(snaps))}
	for _, s := range snaps {
		j := jsonSnapshot{Name: s.name, Type: s.fsType, Held: s.held, Cloned: s.cloned}
		// A Btrfs made by an old kernel didn't record when.
		if !s.created.IsZero() {
			created := s.created.In(loc).Format(time.RFC3339)
			j.Created = &created
		}
		if s.source != "" {
			j.Source = &s.source
		}
		if s.path != "" {
			j.Path = &s.path
		}
		if s.size >= 0 {
			j.Size = &s.size
		}
		doc.Snapshots = append(doc.Snapshots, j)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	// Only plain strings, numbers, and bools, which can't fail to encode.
	_ = enc.Encode(doc)
	return b.String()
}

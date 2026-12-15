package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ZFS takes a dataset or snapshot name of at most 255 bytes, the 256 of ZFS_MAX_DATASET_NAME_LEN less the NUL.
const maxZFSNameLen = 255

const notZFSTail = ". Only ZFS datasets work so far, by name or by where they're mounted, since Btrfs and other paths aren't built yet"

var (
	keyEpoch = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	errEarly = errors.New("the clock says it's before 2000, so no snapshot is taken")
)

// Lower-case Crockford base 32 of the seconds since 2000, padded to 7, so names sort in the order they were taken across a DST change. See Snapshot names in design.md.
func snapshotKey(t time.Time) (string, error) {
	n := t.Unix() - keyEpoch.Unix()
	if n < 0 {
		return "", errEarly
	}
	const digits = "0123456789abcdefghjkmnpqrstvwxyz"
	var b []byte
	for ; n > 0; n /= 32 {
		b = append([]byte{digits[n%32]}, b...)
	}
	for len(b) < 7 {
		b = append([]byte{'0'}, b...)
	}
	return string(b), nil
}

// <key>_<local date and time>_utc<m|p><HHMM>, then _<desc> when there is one.
func snapshotName(now time.Time, loc *time.Location, desc string) (string, error) {
	key, err := snapshotKey(now)
	if err != nil {
		return "", err
	}
	t := now.In(loc)
	_, off := t.Zone()
	sign := 'p'
	if off < 0 {
		sign, off = 'm', -off
	}
	name := fmt.Sprintf("%s_%s_utc%c%02d%02d", key, t.Format("20060102-150405"), sign, off/3600, off%3600/60)
	if desc != "" {
		name += "_" + desc
	}
	return name, nil
}

// The datasets the targets name, in the order given, as Targets in design.md reads them. Under -r, one under another target is left out, since zfs snapshot -r takes it in anyway.
func createDatasets(sets []dataset, snaps []snapshot, targets []target, recurse bool) ([]string, error) {
	var picked []string
	for _, t := range targets {
		if t.fsType == "btrfs" {
			return nil, fmt.Errorf("%q comes after --type btrfs%s", t.name, notZFSTail)
		}
		foundSets, foundSnaps := matchTarget(sets, snaps, t)
		found := foundNames(foundSets, snaps, foundSnaps)
		switch {
		case len(found) == 0 && strings.HasPrefix(t.name, "/"):
			return nil, fmt.Errorf("no ZFS dataset is mounted at %q%s", t.name, notZFSTail)
		case len(found) == 0:
			return nil, fmt.Errorf("no ZFS dataset is named %q%s", t.name, notZFSTail)
		case len(found) > 1:
			return nil, fmt.Errorf("%q picks more than one: %s", t.name, joinAnd(found))
		case len(foundSnaps) == 1:
			return nil, fmt.Errorf("%q is a snapshot, and create takes the dataset to snapshot", t.name)
		}
		picked = append(picked, foundSets[0].name)
	}
	var out []string
	for i, n := range picked {
		keep := true
		for j, other := range picked {
			if (n == other && j < i) || (recurse && strings.HasPrefix(n, other+"/")) {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, n)
		}
	}
	return out, nil
}

// One zfs snapshot per pool, in the order the pools first appear, since ZFS refuses one call that spans pools. Each pool's targets share a call, so they're taken at the same moment. Its errors are exit 2, as list's target errors are.
func createCommands(sets []dataset, snaps []snapshot, p parsed, name string) ([]command, error) {
	picked, err := createDatasets(sets, snaps, p.targets, p.recurse)
	if err != nil {
		return nil, err
	}
	// The description's own limit leaves out the dataset, which only now is known. -r makes a snapshot on every child too.
	for _, d := range sets {
		for _, top := range picked {
			if d.name == top || (p.recurse && strings.HasPrefix(d.name, top+"/")) {
				if full := d.name + "@" + name; len(full) > maxZFSNameLen {
					return nil, fmt.Errorf("%s would be %d characters, and ZFS takes at most %d", full, len(full), maxZFSNameLen)
				}
			}
		}
	}
	var cmds []command
	at := map[string]int{}
	for _, d := range picked {
		pool, _, _ := strings.Cut(d, "/")
		i, ok := at[pool]
		if !ok {
			args := []string{"snapshot"}
			if p.recurse {
				args = append(args, "-r")
			}
			i = len(cmds)
			at[pool] = i
			cmds = append(cmds, command{"zfs", args})
		}
		cmds[i].args = append(cmds[i].args, d+"@"+name)
	}
	return cmds, nil
}

// Only the dry run on ZFS targets is built. One read-only zfs list checks that each target is a ZFS dataset, and nothing is snapshotted.
func runCreate(sys *system, p parsed, stdout, stderr io.Writer) (int, error) {
	if !p.dryRun || len(p.targets) == 0 {
		_, err := fmt.Fprint(stdout, notYetText)
		return 0, err
	}
	// Already failing, so a stderr that can't take the message changes nothing.
	name, err := snapshotName(sys.now, sys.loc, p.desc)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tuksnap: %s.\n\n", err)
		return 1, nil
	}
	// Mounts that can't be read leave the paths to what zfs says.
	mounts, _ := readMounts(sys)
	sets, snaps, err := listZFS(sys, mounts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tuksnap: can't read the ZFS datasets: %s.\n\n", err)
		return 1, nil
	}
	cmds, err := createCommands(sets, snaps, p, name)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tuksnap: %s.\n\n", err)
		return 2, nil
	}
	head := "Would run this command:\n\n"
	if len(cmds) > 1 {
		head = "Would run these commands, one per pool:\n\n"
	}
	var b strings.Builder
	b.WriteString(head)
	for _, c := range cmds {
		b.WriteString(c.String() + "\n")
	}
	_, err = fmt.Fprint(stdout, b.String()+"\n")
	return 0, err
}

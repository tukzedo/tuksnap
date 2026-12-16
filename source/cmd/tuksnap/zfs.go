package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// One record per snapshot, whichever file system it's on. See Logical code structure in design.md.
type snapshot struct {
	fsType  string
	name    string
	path    string // "" when unknown
	source  string // "" when unknown
	created time.Time
	size    int64 // -1 when unknown
	held    bool
	cloned  bool
	fsID    string // Btrfs only, the file system's major:minor, since 2 without labels can share names
	bare    string // Btrfs only, the name without its label
	outside bool   // Btrfs only, outside bsnaps, so named by its own path even when that has an @
}

// What a target can name.
type dataset struct {
	fsType     string
	name       string
	mountpoint string
	mounted    bool
	fsID       string   // Btrfs only, as for a snapshot
	bare       string   // Btrfs only, the path inside the file system, which is the name without its label
	paths      []string // everywhere it can be seen through the mounts
}

// A snapshot never names a Btrfs top level as its source. Btrfs doesn't list the top level's uuid, and without a label the top level's name is "".
func (d dataset) topLevel() bool { return d.fsType == "btrfs" && d.bare == "" }

// One call for every snapshot, since a pool can have thousands. See Constraints and assumptions in design.md.
var zfsListCmd = command{"zfs", []string{"list", "-H", "-p", "-t", "filesystem,volume,snapshot", "-o", "name,type,creation,used,userrefs,clones,mounted,mountpoint"}}

// zfs not being installed isn't an error, since a box may have only Btrfs. Without mounts, a legacy path is unknown, and the rest are where zfs says.
func listZFS(sys *system, mounts []mount) ([]dataset, []snapshot, error) {
	out, err := sys.output(zfsListCmd)
	if errors.Is(err, errNotInstalled) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	sets, snaps, err := parseZFSList(out, sys.loc)
	if err != nil {
		return nil, nil, err
	}
	legacyMounts(sets, mounts)
	zfsPaths(sets, mounts)
	snapshotPaths(sets, snaps)
	return sets, snaps, nil
}

// This sets each snapshot's path under one of the paths where its dataset can be seen. It sets none when a mount hides the dataset or the dataset isn't mounted. The mount point zfs reports is used when it's one of those paths.
func snapshotPaths(sets []dataset, snaps []snapshot) {
	at := map[string]string{}
	for _, d := range sets {
		if len(d.paths) > 0 {
			at[d.name] = d.paths[0]
			if slices.Contains(d.paths, d.mountpoint) {
				at[d.name] = d.mountpoint
			}
		}
	}
	for i := range snaps {
		s := &snaps[i]
		if dir, ok := at[s.source]; ok {
			_, snapName, _ := strings.Cut(s.name, "@")
			s.path = strings.TrimSuffix(dir, "/") + "/.zfs/snapshot/" + snapName
		}
	}
}

// Where a path target finds each dataset: every mount of the whole dataset that nothing hides, so a Btrfs mounted over it takes the path. Only one of 2 boot environments with mountpoint=/ is mounted, so it's the only one there.
func zfsPaths(sets []dataset, mounts []mount) {
	bySource := map[string][]mount{}
	for _, m := range mounts {
		if m.fsType == "zfs" && m.root == "/" {
			bySource[m.source] = append(bySource[m.source], m)
		}
	}
	for i := range sets {
		d := &sets[i]
		if len(mounts) == 0 {
			if d.mounted && strings.HasPrefix(d.mountpoint, "/") {
				d.paths = []string{d.mountpoint}
			}
			continue
		}
		for _, m := range bySource[d.name] {
			if top, ok := topMount(mounts, m.point); ok && top == m && !slices.Contains(d.paths, m.point) {
				d.paths = append(d.paths, m.point)
			}
		}
	}
}

// A legacy mount point is set in fstab rather than in ZFS, so it comes from mountinfo. The first mount of the whole dataset wins. zfs can report a dataset as mounted when mountinfo doesn't show it, and then its path is unknown.
func legacyMounts(sets []dataset, mounts []mount) {
	for i := range sets {
		d := &sets[i]
		if d.mountpoint != "legacy" {
			continue
		}
		for _, m := range mounts {
			if m.fsType == "zfs" && m.source == d.name && m.root == "/" {
				d.mountpoint, d.mounted = m.point, true
				break
			}
		}
	}
}

// A line that can't be read fails the whole listing, rather than dropping a snapshot without a word.
func parseZFSList(out string, loc *time.Location) ([]dataset, []snapshot, error) {
	var sets []dataset
	var snaps []snapshot
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		// A mount point can have a tab, so its field is the last one.
		f := strings.SplitN(line, "\t", 8)
		if len(f) != 8 {
			return nil, nil, fmt.Errorf("a line from zfs list has %d fields, not 8: %q", len(f), line)
		}
		if f[1] != "snapshot" {
			sets = append(sets, dataset{fsType: "zfs", name: f[0], mountpoint: f[7], mounted: f[6] == "yes"})
			continue
		}
		created, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return nil, nil, fmt.Errorf("a line from zfs list has a bad creation time: %q", line)
		}
		size, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil || size < 0 {
			return nil, nil, fmt.Errorf("a line from zfs list has a bad size: %q", line)
		}
		refs, err := strconv.ParseInt(f[4], 10, 64)
		if err != nil {
			return nil, nil, fmt.Errorf("a line from zfs list has a bad hold count: %q", line)
		}
		source, _, ok := strings.Cut(f[0], "@")
		if !ok {
			return nil, nil, fmt.Errorf("a snapshot from zfs list doesn't have an @: %q", line)
		}
		snaps = append(snaps, snapshot{fsType: "zfs", name: f[0], source: source, created: time.Unix(created, 0).In(loc), size: size, held: refs > 0, cloned: f[5] != "-" && f[5] != ""})
	}
	return sets, snaps, nil
}

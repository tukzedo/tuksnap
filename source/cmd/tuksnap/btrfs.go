package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Every mount of one Btrfs file system, in mountinfo's order. all is every mount on the box, to tell what another mount hides.
type btrfsFS struct {
	dev    string
	mounts []mount
	all    []mount
}

func btrfsFileSystems(mounts []mount) []btrfsFS {
	var out []btrfsFS
	at := map[string]int{}
	for _, m := range mounts {
		if m.fsType != "btrfs" {
			continue
		}
		i, ok := at[m.dev]
		if !ok {
			i = len(out)
			at[m.dev] = i
			out = append(out, btrfsFS{dev: m.dev, all: mounts})
		}
		out[i].mounts = append(out[i].mounts, m)
	}
	return out
}

// 3 reads per file system, on its first mount. -a prints every path from the top of the file system, where without it a path under the mounted subvolume is printed from there.
func btrfsCommands(fsys btrfsFS) []command {
	mnt := fsys.mounts[0].point
	return []command{
		// Only ever one argument, since a second one sets the label.
		{"btrfs", []string{"filesystem", "label", mnt}},
		{"btrfs", []string{"subvolume", "list", "-a", "-u", mnt}},
		{"btrfs", []string{"subvolume", "list", "-a", "-s", "-u", "-q", mnt}},
	}
}

// In the order they run. The rest run only when quota status says full quotas are on, but a dry run lists all 4. rescan -s takes no other option, since -w starts a rescan.
func btrfsSizeCommands(fsys btrfsFS) []command {
	mnt := fsys.mounts[0].point
	rescan := command{"btrfs", []string{"quota", "rescan", "-s", mnt}}
	return []command{
		{"btrfs", []string{"quota", "status", mnt}},
		rescan,
		{"btrfs", []string{"qgroup", "show", "--raw", mnt}},
		rescan,
	}
}

// A snapshot's size is its qgroup's exclusive bytes, as ZFS's used is. nil is unknown: quotas off, simple quotas, or quotas waiting on a rescan or in one, none of them a warning. Simple quotas count an extent against the subvolume that first wrote it, so their count doesn't show what deleting a snapshot frees.
func btrfsSizes(sys *system, fsys btrfsFS) (map[string]int64, error) {
	cmds := btrfsSizeCommands(fsys)
	status, err := sys.output(cmds[0])
	full := err == nil && fullQuotas(status)
	if err != nil {
		// Most btrfs-progs don't have quota status yet. It reads sysfs too.
		full = sysfsFullQuotas(sys, fsys)
	}
	if !full {
		return nil, nil
	}
	// A rescan on quotas that were up to date zeroes every count and leaves Inconsistent at no, so quota status can't show it. Asked before and after qgroup show, since one that ends or starts in between leaves the partial counts it read. One that starts after the first and ends before the second still gets by.
	if ok, err := rescanDone(sys, cmds[1]); !ok {
		return nil, err
	}
	out, err := sys.output(cmds[2])
	if err != nil {
		return nil, err
	}
	sizes, err := parseQgroups(out)
	if err != nil {
		return nil, err
	}
	if ok, err := rescanDone(sys, cmds[3]); !ok {
		return nil, err
	}
	return sizes, nil
}

// A failed rescan -s is an error, since partial counts can't be ruled out.
func rescanDone(sys *system, c command) (bool, error) {
	out, err := sys.output(c)
	if err != nil {
		return false, err
	}
	return noRescan(out), nil
}

// What quota status reads: no qgroups folder is quotas off, and no mode file a kernel from before simple quotas. Anything that can't be read is unknown.
func sysfsFullQuotas(sys *system, fsys btrfsFS) bool {
	dir, ok := btrfsSysfsDir(sys, fsys.mounts[0].source)
	if !ok {
		return false
	}
	q := filepath.Join(dir, "qgroups")
	mode := "qgroup"
	if b, err := os.ReadFile(filepath.Join(q, "mode")); err == nil {
		mode = strings.TrimSpace(string(b))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	b, err := os.ReadFile(filepath.Join(q, "inconsistent"))
	return err == nil && mode == "qgroup" && strings.TrimSpace(string(b)) == "0"
}

// The file system's folder is named by its fsid, which mountinfo doesn't give, so it's the one whose devices folder contains the device it's mounted from, by the kernel's name, such as dm-0 for a /dev/mapper link. A source that isn't there, as in a container, is tried by its own name.
func btrfsSysfsDir(sys *system, source string) (string, bool) {
	if sys.sysfs == "" || !filepath.IsAbs(source) {
		return "", false
	}
	if p, err := filepath.EvalSymlinks(source); err == nil {
		source = p
	}
	name := filepath.Base(source)
	if name == "/" || name == "." || name == ".." {
		return "", false
	}
	entries, err := os.ReadDir(sys.sysfs)
	if err != nil {
		return "", false
	}
	var found []string
	for _, e := range entries {
		d := filepath.Join(sys.sysfs, e.Name())
		if _, err := os.Lstat(filepath.Join(d, "devices", name)); err == nil {
			found = append(found, d)
		}
	}
	// A device is in one file system only, but a wrong folder would pass off another one's quota state.
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// quota rescan -s prints "no rescan operation in progress", or "rescan operation running (current key N)". Anything else counts as running, since partial counts would pass for sizes.
func noRescan(out string) bool {
	return strings.TrimSpace(out) == "no rescan operation in progress"
}

// quota status prints "Quotas on <path>:", then indented "Key: value" lines. Mode is "qgroup (full accounting)" or "squota (simplified accounting)", and Inconsistent "yes (rescan needed)" until a rescan.
func fullQuotas(out string) bool {
	vals := map[string]string{}
	// A later key wins, so a path in the header can't set one.
	for line := range strings.Lines(out) {
		if k, v, ok := strings.Cut(line, ":"); ok {
			vals[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	mode, _, _ := strings.Cut(vals["Mode"], " ")
	return vals["Enabled"] == "yes" && mode == "qgroup" && vals["Inconsistent"] == "no"
}

// qgroup show --raw: a header, a line of dashes, then a row per qgroup as "<level>/<id> <referenced> <exclusive> [path]". Only level 0 is a subvolume's own. A row that can't be read fails the sizes, rather than giving a wrong one.
func parseQgroups(out string) (map[string]int64, error) {
	sizes := map[string]int64{}
	rows := false
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if !rows {
			rows = strings.Trim(f[0], "-") == ""
			continue
		}
		level, id, excl, ok := parseQgroupRow(f)
		if !ok {
			return nil, fmt.Errorf("a line from btrfs qgroup show can't be read: %q", strings.TrimSuffix(line, "\n"))
		}
		if level == "0" {
			sizes[id] = excl
		}
	}
	if !rows {
		return nil, errors.New("btrfs qgroup show didn't print a table")
	}
	return sizes, nil
}

func parseQgroupRow(f []string) (level, id string, excl int64, ok bool) {
	if len(f) < 3 {
		return "", "", 0, false
	}
	if level, id, ok = strings.Cut(f[0], "/"); !ok {
		return "", "", 0, false
	}
	_, errL := strconv.ParseUint(level, 10, 16)
	_, errID := strconv.ParseUint(id, 10, 64)
	excl, errX := strconv.ParseInt(f[2], 10, 64)
	return level, id, excl, errL == nil && errID == nil && errX == nil && excl >= 0
}

// One line of btrfs subvolume list. Empty fields weren't printed, and a "-" uuid or otime wasn't set.
type subvolLine struct {
	id, topLevel, otime, uuid, parentUUID, path string
}

var subvolKeys = map[string]int{"ID": 1, "gen": 1, "cgen": 1, "parent": 1, "top level": 1, "otime": 2, "parent_uuid": 1, "received_uuid": 1, "uuid": 1}

// By key rather than by place, since the options pick the columns. A uuid that isn't set is padded out to 36 with spaces.
func parseSubvolLine(line string) (subvolLine, error) {
	var sl subvolLine
	rest := line
	for {
		rest = strings.TrimLeft(rest, " ")
		if p, ok := strings.CutPrefix(rest, "path "); ok {
			sl.path = p
			break
		}
		key := ""
		if r, ok := strings.CutPrefix(rest, "top level "); ok {
			key, rest = "top level", r
		} else {
			key, rest, _ = strings.Cut(rest, " ")
		}
		words, ok := subvolKeys[key]
		if !ok {
			return sl, fmt.Errorf("a line from btrfs subvolume list can't be read: %q", line)
		}
		rest = strings.TrimLeft(rest, " ")
		if key == "otime" && (rest == "-" || strings.HasPrefix(rest, "- ")) {
			words = 1
		}
		var val []string
		for range words {
			var w string
			w, rest, _ = strings.Cut(rest, " ")
			val = append(val, w)
		}
		v := strings.Join(val, " ")
		switch key {
		case "ID":
			sl.id = v
		case "top level":
			sl.topLevel = v
		case "otime":
			sl.otime = v
		case "uuid":
			sl.uuid = v
		case "parent_uuid":
			sl.parentUUID = v
		}
	}
	if sl.id == "" || sl.path == "" {
		return sl, fmt.Errorf("a line from btrfs subvolume list can't be read: %q", line)
	}
	// -a marks a path that isn't under the mounted subvolume, and it's still from the top.
	sl.path = strings.TrimPrefix(sl.path, "<FS_TREE>/")
	return sl, nil
}

// A line that can't be read fails the file system, rather than dropping a snapshot without a word.
func parseSubvolList(out string) ([]subvolLine, error) {
	var lines []subvolLine
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		sl, err := parseSubvolLine(line)
		if err != nil {
			return nil, err
		}
		lines = append(lines, sl)
	}
	return lines, nil
}

// btrfs not being installed is no warning, as with zfs. A file system that can't be read is one warning, and the rest are still listed.
func listBtrfs(sys *system, mounts []mount) ([]dataset, []snapshot, []string) {
	if _, ok := sys.look("btrfs"); !ok {
		return nil, nil, nil
	}
	var sets []dataset
	var snaps []snapshot
	var warnings []string
	for _, fsys := range btrfsFileSystems(mounts) {
		var outs []string
		var err error
		for _, c := range btrfsCommands(fsys) {
			var out string
			if out, err = sys.output(c); err != nil {
				break
			}
			outs = append(outs, out)
		}
		var fsSets []dataset
		var fsSnaps []snapshot
		var sizeErr error
		if err == nil {
			var sizes map[string]int64
			sizes, sizeErr = btrfsSizes(sys, fsys)
			fsSets, fsSnaps, err = btrfsSnapshots(fsys, outs[0], outs[1], outs[2], sizes, sys.loc)
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("tuksnap: can't read the Btrfs file system mounted at %s: %s.\n", fsys.mounts[0].point, err))
			continue
		}
		// Still listed, with the sizes unknown.
		if sizeErr != nil {
			warnings = append(warnings, fmt.Sprintf("tuksnap: can't read the snapshot sizes of the Btrfs file system mounted at %s: %s.\n", fsys.mounts[0].point, sizeErr))
		}
		sets, snaps = append(sets, fsSets...), append(snaps, fsSnaps...)
	}
	return sets, snaps, warnings
}

// Names follow Filters in design.md. A bsnaps snapshot's subvolume is the one Btrfs recorded as its source, and the folder's name only when that's gone, since a subvolume such as @etc~opt can have a ~ of its own.
func btrfsSnapshots(fsys btrfsFS, labelOut, allOut, snapOut string, sizes map[string]int64, loc *time.Location) ([]dataset, []snapshot, error) {
	all, err := parseSubvolList(allOut)
	if err != nil {
		return nil, nil, err
	}
	snapLines, err := parseSubvolList(snapOut)
	if err != nil {
		return nil, nil, err
	}
	prefix := ""
	if label := strings.TrimSuffix(labelOut, "\n"); label != "" {
		prefix = label + "/"
	}
	mountedAt := map[string]bool{}
	for _, m := range fsys.mounts {
		mountedAt[strings.TrimPrefix(m.root, "/")] = true
	}
	isSnap := map[string]bool{}
	var kept []subvolLine
	for _, sl := range snapLines {
		// A mounted one is in use, such as a root a rollback made from a snapshot, so it's a source a target can name.
		if mountedAt[sl.path] {
			continue
		}
		isSnap[sl.id] = true
		kept = append(kept, sl)
	}
	snapLines = kept
	byUUID := map[string]string{}
	// subvolume list never prints the top level. It's named by the label alone, as a ZFS pool's top dataset is by the pool, and by its path alone without a label.
	sets := []dataset{{fsType: "btrfs", name: strings.TrimSuffix(prefix, "/"), fsID: fsys.dev, paths: seenAt(fsys, "")}}
	for _, m := range fsys.mounts {
		if m.root == "/" {
			sets[0].mountpoint, sets[0].mounted = m.point, true
			break
		}
	}
	for _, sl := range all {
		if sl.uuid != "" && sl.uuid != "-" {
			byUUID[sl.uuid] = sl.path
		}
		if isSnap[sl.id] {
			continue
		}
		d := dataset{fsType: "btrfs", name: prefix + sl.path, fsID: fsys.dev, bare: sl.path, paths: seenAt(fsys, sl.path)}
		for _, m := range fsys.mounts {
			if m.root == "/"+sl.path {
				d.mountpoint, d.mounted = m.point, true
				break
			}
		}
		sets = append(sets, d)
	}
	bsnaps := bsnapsFolders(fsys)
	var snaps []snapshot
	for _, sl := range snapLines {
		s := snapshot{fsType: "btrfs", name: prefix + sl.path, path: btrfsPath(fsys, sl.path), size: -1, fsID: fsys.dev}
		if size, ok := sizes[sl.id]; ok {
			s.size = size
		}
		if sl.otime != "" && sl.otime != "-" {
			if s.created, err = time.ParseInLocation(createdLayout, sl.otime, loc); err != nil {
				return nil, nil, fmt.Errorf("a line from btrfs subvolume list has a bad otime: %q", sl.otime)
			}
		}
		srcPath, known := byUUID[sl.parentUUID]
		if known {
			s.source = prefix + srcPath
		}
		dir := path.Dir(sl.path)
		if bsnaps[path.Dir(dir)] && dir != "." {
			if !known {
				srcPath = strings.ReplaceAll(path.Base(dir), "~", "/")
				s.source = prefix + srcPath
			}
			s.name = prefix + srcPath + "@" + path.Base(sl.path)
		} else {
			s.outside = true
		}
		s.bare = strings.TrimPrefix(s.name, prefix)
		snaps = append(snaps, s)
	}
	return sets, snaps, nil
}

// The bsnaps folders as paths inside the file system. See Automatic snapshots in design.md.
func bsnapsFolders(fsys btrfsFS) map[string]bool {
	var folders []string
	for _, m := range fsys.mounts {
		if m.point == "/" {
			folders = []string{"/opt/bsnaps"}
			break
		}
		folders = append(folders, path.Join(m.point, "bsnaps"))
	}
	out := map[string]bool{}
	for _, f := range folders {
		// Through the longest mount that contains it, so a bsnaps that's its own subvolume, mounted at /opt/bsnaps, is found there.
		best := -1
		for i, m := range fsys.mounts {
			if underPath(f, m.point) && (best < 0 || len(m.point) > len(fsys.mounts[best].point)) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		m := fsys.mounts[best]
		out[strings.Trim(path.Join(m.root, strings.TrimPrefix(f, m.point)), "/")] = true
	}
	return out
}

// Where a snapshot is seen, through the mount with the longest root that contains it, of those nothing hides it under. "" when there's none, as for a subvolume a mount hides at every path it has.
func btrfsPath(fsys btrfsFS, inside string) string {
	full := "/" + inside
	best, out := -1, ""
	for i, m := range fsys.mounts {
		if p, ok := seenThrough(fsys, m, full); ok && (best < 0 || len(m.root) > len(fsys.mounts[best].root)) {
			best, out = i, p
		}
	}
	return out
}

// Every path a subvolume can be reached at, one per mount that contains it, less those a later or deeper mount hides. A path target picks the subvolume this way, and -r follows the mounts by it.
func seenAt(fsys btrfsFS, inside string) []string {
	full := "/" + inside
	var out []string
	for _, m := range fsys.mounts {
		if p, ok := seenThrough(fsys, m, full); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Where m shows full, a path inside the file system, and whether that's what a lookup there finds rather than something mounted over it.
func seenThrough(fsys btrfsFS, m mount, full string) (string, bool) {
	if !underPath(full, m.root) {
		return "", false
	}
	p := path.Join(m.point, strings.TrimPrefix(full, strings.TrimSuffix(m.root, "/")))
	top, ok := topMount(fsys.all, p)
	return p, ok && top.dev == fsys.dev && path.Join(top.root, strings.TrimPrefix(p, strings.TrimSuffix(top.point, "/"))) == full
}

// The mount that shows what's at p, found the way a path lookup goes: from the root, into the first mount on the way down, and on into whatever is mounted on that one. So a mount at /srv/a/b is hidden by one made later at /srv/a, whose parent is the root too, and the longest mount point isn't always it.
func topMount(mounts []mount, p string) (mount, bool) {
	ids := map[string]bool{}
	for _, m := range mounts {
		ids[m.id] = true
	}
	cur := -1
	been := map[int]bool{}
	for {
		next := -1
		for i, m := range mounts {
			onCur := cur < 0 && (!ids[m.parent] || m.parent == m.id) || cur >= 0 && m.parent == mounts[cur].id
			// 2 on the same point and parent: the later one is on top.
			if onCur && !been[i] && underPath(p, m.point) && (next < 0 || len(m.point) <= len(mounts[next].point)) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		cur = next
		been[cur] = true
	}
	if cur < 0 {
		return mount{}, false
	}
	return mounts[cur], true
}

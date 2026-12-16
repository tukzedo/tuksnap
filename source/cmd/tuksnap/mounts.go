package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// One line of /proc/self/mountinfo. dev is the file system's major:minor, which every mount of one Btrfs shares, whatever its subvolume.
type mount struct {
	id       string
	parent   string // the mount this one is mounted on, which tells what hides what
	dev      string
	root     string // what's mounted, as a path inside the file system
	point    string
	fsType   string
	source   string
	subvolID string // Btrfs only, "" when the kernel doesn't say
}

// A file that isn't there reads as no mounts, as on macOS later.
func readMounts(sys *system) ([]mount, error) {
	if sys.mountinfo == "" {
		return nil, nil
	}
	b, err := os.ReadFile(sys.mountinfo)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseMountinfo(string(b))
}

// See proc(5). The optional fields end at a lone "-".
func parseMountinfo(text string) ([]mount, error) {
	var mounts []mount
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		f := strings.Split(line, " ")
		dash := -1
		for i := 6; i < len(f); i++ {
			if f[i] == "-" {
				dash = i
				break
			}
		}
		if len(f) < 6 || dash < 0 || len(f) < dash+3 {
			return nil, fmt.Errorf("a line in mountinfo can't be read: %q", line)
		}
		m := mount{id: f[0], parent: f[1], dev: f[2], root: unmangle(f[3]), point: unmangle(f[4]), fsType: f[dash+1], source: unmangle(f[dash+2])}
		if len(f) > dash+3 {
			for opt := range strings.SplitSeq(f[dash+3], ",") {
				if id, ok := strings.CutPrefix(opt, "subvolid="); ok {
					m.subvolID = id
				}
			}
		}
		mounts = append(mounts, m)
	}
	return mounts, nil
}

// The kernel writes a space, tab, newline, and backslash as 3 octal digits.
func unmangle(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Whether p is dir or under it, by whole path parts.
func underPath(p, dir string) bool {
	return dir == "/" || p == dir || strings.HasPrefix(p, dir+"/")
}

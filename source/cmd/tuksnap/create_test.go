package main

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testSnapName is the name testNow gets in testZone.
const testSnapName = "0s7z760_20261105-120000_utcm0800"

// [dgmkd] Snapshot names come out as design.md's examples, across a DST change and any offset.
func TestSnapshotName(t *testing.T) {
	examples := []string{
		"0s7gkkg_20261031-000000_utcm0700_tuksnap_daily",
		"0s7k7zg_20261101-000000_utcm0700_tuksnap_monthly",
		"0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly",
		"0s7ke4c_20261101-014500_utcm0700_tuksnap_frequent",
		"0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly",
		"0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade",
	}
	form := regexp.MustCompile(`^[0-9a-z]{7}_(\d{8}-\d{6})_utc([mp])(\d\d)(\d\d)_(.+)$`)
	for _, ex := range examples {
		m := form.FindStringSubmatch(ex)
		if m == nil {
			t.Fatalf("%s doesn't parse", ex)
		}
		// Use Atoi, since Sscan reads 08 as octal.
		h, _ := strconv.Atoi(m[3])
		mi, _ := strconv.Atoi(m[4])
		off := h*3600 + mi*60
		if m[2] == "m" {
			off = -off
		}
		loc := time.FixedZone("x", off)
		at, err := time.ParseInLocation("20060102-150405", m[1], loc)
		if err != nil {
			t.Fatal(err)
		}
		// The time is passed in UTC, so only the zone given to snapshotName sets the date and offset.
		if got, err := snapshotName(at.UTC(), loc, m[5]); err != nil || got != ex {
			t.Errorf("got %q, %v, want %q", got, err, ex)
		}
	}
	// The 01:45 snapshot sorts before the second 01:00 one, as design.md says.
	if examples[3] >= examples[4] {
		t.Error("the DST examples don't sort by when they were taken")
	}
	if la, err := time.LoadLocation("America/Los_Angeles"); err == nil {
		first := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
		for at, want := range map[time.Time]string{first: examples[2], first.Add(time.Hour): examples[4]} {
			if got, _ := snapshotName(at, la, "tuksnap_hourly"); got != want {
				t.Errorf("Los Angeles: got %q, want %q", got, want)
			}
		}
	}

	epoch := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		at   time.Time
		loc  *time.Location
		desc string
		want string
	}{
		{epoch, time.UTC, "", "0000000_20000101-000000_utcp0000"},
		{epoch.Add(31 * time.Second), time.UTC, "x", "000000z_20000101-000031_utcp0000_x"},
		{epoch.Add(32 * time.Second), time.FixedZone("IST", 5*3600+1800), "", "0000010_20000101-053032_utcp0530"},
		{epoch, time.FixedZone("NST", -(3*3600 + 1800)), "", "0000000_19991231-203000_utcm0330"},
		{testNow, testZone, "", testSnapName},
	} {
		if got, err := snapshotName(c.at, c.loc, c.desc); err != nil || got != c.want {
			t.Errorf("%s in %s: got %q, %v, want %q", c.at, c.loc, got, err, c.want)
		}
	}
	// Past the year 3088 the key grows a digit.
	if got, err := snapshotKey(time.Unix(epoch.Unix()+1<<35, 0)); err != nil || got != "10000000" {
		t.Errorf("1<<35 seconds: got %q, %v", got, err)
	}
	if got, err := snapshotName(epoch.Add(-time.Second), time.UTC, ""); !errors.Is(err, errEarly) {
		t.Errorf("before 2000: got %q, %v", got, err)
	}
}

// [dgmke] create --dry-run on one pool prints one zfs snapshot that names every target, after one zfs list, and takes nothing.
func TestCreateDryRun(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture())
	head := "Would run this command:\n\n"
	for _, c := range []struct{ line, want string }{
		{"create -n tank", "zfs snapshot tank@" + testSnapName},
		{"create --dry-run tank", "zfs snapshot tank@" + testSnapName},
		{"create -n --quiet tank", "zfs snapshot tank@" + testSnapName},
		{"--dry-run create --type zfs tank", "zfs snapshot tank@" + testSnapName},
		{"create -n tank --desc before-upgrade", "zfs snapshot tank@" + testSnapName + "_before-upgrade"},
		{"create -n tank/home tank", "zfs snapshot tank/home@" + testSnapName + " tank@" + testSnapName},
		{"create -n tank /tank tank", "zfs snapshot tank@" + testSnapName},
		{"create -n -r tank", "zfs snapshot -r tank@" + testSnapName},
		{"create -n --recursive tank/home tank tank/vol", "zfs snapshot -r tank@" + testSnapName},
		{"create -n -r tank/home tank/vol", "zfs snapshot -r tank/home@" + testSnapName + " tank/vol@" + testSnapName},
		{"create -n /tank/home", "zfs snapshot tank/home@" + testSnapName},
		{"create -n /mnt/a b", "zfs snapshot tank/sp@" + testSnapName},
		{"create -n tank/vol tank/legacy", "zfs snapshot tank/vol@" + testSnapName + " tank/legacy@" + testSnapName},
	} {
		args := strings.Fields(c.line)
		if c.line == "create -n /mnt/a b" {
			args = []string{"create", "-n", "/mnt/a b"}
		}
		before := len(s.log())
		code, stdout, stderr := s.run(args...)
		if want := head + c.want + "\n\n"; code != 0 || stderr != "" || stdout != want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr, stdout, want)
		}
		checkSpacing(t, c.line, stdout, false)
		if got := s.log()[before:]; len(got) != 1 || got[0] != zfsListCmd.String() {
			t.Errorf("%q: calls %q, want the one zfs list", c.line, got)
		}
	}
	if got := s.refused(); len(got) != 0 {
		t.Errorf("refused %q", got)
	}

	tail := `. Only ZFS datasets work so far, by name or by where they're mounted. Btrfs and path targets aren't supported yet.` + "\n\n"
	for line, want := range map[string]string{
		"create -n nope":                        `no ZFS dataset is named "nope"` + tail,
		"create -n tank nope":                   `no ZFS dataset is named "nope"` + tail,
		"create -n tank/*":                      `no ZFS dataset is named "tank/*"` + tail,
		"create -n /mnt/bf7":                    `no ZFS dataset is mounted at "/mnt/bf7"` + tail,
		"create -n legacy":                      `no ZFS dataset is named "legacy"` + tail,
		"create -n --type btrfs tank":           `"tank" comes after --type btrfs` + tail,
		"create -n tank --type btrfs tank/home": `"tank/home" comes after --type btrfs` + tail,
		"create -n tank@a":                      `"tank@a" is a snapshot, but create takes the dataset to snapshot.` + "\n\n",
		"create -n /tank/.zfs/snapshot/a":       `"/tank/.zfs/snapshot/a" is a snapshot, but create takes the dataset to snapshot.` + "\n\n",
	} {
		code, stdout, stderr := s.run(strings.Fields(line)...)
		if code != 2 || stdout != "" || stderr != "tuksnap: "+want {
			t.Errorf("%q: exit %d, stdout %q, got\n%s\nwant\n%s", line, code, stdout, stderr, "tuksnap: "+want)
		}
	}

	// A path that 2 mounted datasets share is an error, as on list.
	s.set(zfsListCmd.String(), "a\tfilesystem\t1\t1\t-\t-\tyes\t/m\nb\tfilesystem\t1\t1\t-\t-\tyes\t/m\nc\tfilesystem\t1\t1\t-\t-\tno\t/m\n")
	if code, _, stderr := s.run("create", "-n", "/m"); code != 2 || stderr != "tuksnap: \"/m\" picks more than one name: a and b.\n\n" {
		t.Errorf("shared path: exit %d, stderr %q", code, stderr)
	}

	s.fail(zfsListCmd.String(), "cannot open 'tank': Permission denied\n", 1)
	if code, stdout, stderr := s.run("create", "-n", "tank"); code != 1 || stdout != "" || stderr != "tuksnap: can't read the ZFS datasets: cannot open 'tank': Permission denied.\n\n" {
		t.Errorf("failed zfs list: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	s.drop("zfs")
	if code, _, stderr := s.run("create", "-n", "tank"); code != 2 || stderr != `tuksnap: no ZFS dataset is named "tank"`+tail {
		t.Errorf("no zfs: exit %d, stderr %q", code, stderr)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"create", "-n", "tank"}, &stdout, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), `tuksnap: no ZFS dataset is named "tank"`) {
		t.Errorf("empty system: exit %d, stderr %q", code, stderr.String())
	}
	if code := runOn(newStandinWithZFS(t), []string{"create", "-n", "tank"}, failWriter{}, &bytes.Buffer{}); code != 1 {
		t.Errorf("full stdout: exit %d, want 1", code)
	}
}

func newStandinWithZFS(t *testing.T) *system {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture())
	return s.sys
}

// [dgmkf] create without --dry-run, or with filters, still isn't built, and reads nothing.
func TestCreateNotBuilt(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture())
	for line, want := range map[string]string{
		"create tank":                     notYetText,
		"create -r tank --desc x":         notYetText,
		"create --yes tank":               notYetText,
		"create -n --all":                 notYetText,
		"create -n --inc tank*":           notYetText,
		"create --dry-run [ --inc t* ]":   notYetText,
		"create -n tank --explain":        "No filters.\n\n",
		"create -n --inc tank* --explain": "add     --inc 'tank*'\n\n",
	} {
		code, stdout, stderr := s.run(strings.Fields(line)...)
		if code != 0 || stderr != "" || stdout != want {
			t.Errorf("%q: exit %d, stderr %q, got %q, want %q", line, code, stderr, stdout, want)
		}
	}
	if got := s.log(); len(got) != 0 {
		t.Errorf("ran %q", got)
	}
}

// [dgmkg] The whole name has to fit in ZFS's 255, on every child -r takes in too, and nothing is taken before 2000.
func TestCreateNameLimits(t *testing.T) {
	s := newStandin(t)
	// fits@<name>_<short> is exactly 255, inside the description's own limit.
	fits := strings.Repeat("p", 100)
	short := strings.Repeat("d", maxZFSNameLen-len(fits)-len("@"+testSnapName+"_"))
	if len(short) > maxDescLen {
		t.Fatal("the description is over its own limit")
	}
	long := fits + "/c"
	s.set(zfsListCmd.String(), strings.Join([]string{
		fits + "\tfilesystem\t1\t1\t-\t-\tyes\t/p",
		long + "\tfilesystem\t1\t1\t-\t-\tyes\t/p/c",
	}, "\n")+"\n")
	if code, stdout, stderr := s.run("create", "-n", fits, "--desc", short); code != 0 || !strings.HasPrefix(stdout, "Would run") {
		t.Errorf("255 exactly: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	tooLong := func(name string) string {
		return fmt.Sprintf("tuksnap: %s would be %d characters, but ZFS takes at most 255.\n\n", name, len(name))
	}
	if code, _, stderr := s.run("create", "-n", fits, "--desc", short+"d"); code != 2 || stderr != tooLong(fits+"@"+testSnapName+"_"+short+"d") {
		t.Errorf("256: exit %d, stderr %q", code, stderr)
	}
	// The child's name is 2 characters longer, so only -r pushes the name over the limit.
	if code, _, stderr := s.run("create", "-n", fits, "--desc", short[1:]); code != 0 || stderr != "" {
		t.Errorf("child left out: exit %d, stderr %q", code, stderr)
	}
	if code, _, stderr := s.run("create", "-n", "-r", fits, "--desc", short[1:]); code != 2 || stderr != tooLong(long+"@"+testSnapName+"_"+short[1:]) {
		t.Errorf("-r child: exit %d, stderr %q", code, stderr)
	}

	s.sys.now = time.Date(1999, 12, 31, 23, 59, 59, 0, time.UTC)
	if code, stdout, stderr := s.run("create", "-n", fits); code != 1 || stdout != "" || stderr != "tuksnap: the clock says it's before 2000, so no snapshot is taken.\n\n" {
		t.Errorf("before 2000: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := s.log(); len(got) != 4 {
		t.Errorf("calls %q, want 4 zfs lists and none before 2000", got)
	}
}

// [dgmkk] ZFS refuses one zfs snapshot that spans pools, with EXDEV, so each pool gets its own, and all of one pool's targets stay in one call.
func TestCreateOneCallPerPool(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture()+"zf2\tfilesystem\t1\t1\t-\t-\tyes\t/zf2\nzf2/data\tfilesystem\t1\t1\t-\t-\tyes\t/zf2/data\n")
	for _, c := range []struct {
		line string
		want []string
	}{
		{"create -n tank zf2", []string{"tank", "zf2"}},
		{"create -n tank zf2/data tank/home", []string{"tank", "zf2/data", "tank/home"}},
		{"create -n -r tank/home zf2 tank /zf2/data", []string{"zf2", "tank"}},
	} {
		code, stdout, stderr := s.run(strings.Fields(c.line)...)
		if code != 0 || stderr != "" {
			t.Errorf("%q: exit %d, stderr %q", c.line, code, stderr)
			continue
		}
		recurse := strings.Contains(c.line, " -r ")
		seen := map[string]int{}
		poolLine := map[string]int{}
		calls := 0
		for _, l := range strings.Split(stdout, "\n") {
			if !strings.HasPrefix(l, "zfs snapshot ") {
				continue
			}
			calls++
			args := strings.Fields(strings.TrimPrefix(l, "zfs snapshot "))
			if recurse != (len(args) > 0 && args[0] == "-r") {
				t.Errorf("%q: -r on %q", c.line, l)
			}
			pools := map[string]bool{}
			for _, a := range args {
				if a == "-r" {
					continue
				}
				ds, name, _ := strings.Cut(a, "@")
				if name != testSnapName {
					t.Errorf("%q: %q has the wrong name", c.line, a)
				}
				seen[ds]++
				pool, _, _ := strings.Cut(ds, "/")
				pools[pool] = true
				if prev, ok := poolLine[pool]; ok && prev != calls {
					t.Errorf("%q: pool %s is split over 2 calls, so its targets aren't taken at once", c.line, pool)
				}
				poolLine[pool] = calls
			}
			if len(pools) > 1 {
				t.Errorf("%q: %q spans pools, which zfs snapshot refuses", c.line, l)
			}
		}
		if calls == 0 {
			t.Errorf("%q: no zfs snapshot in\n%s", c.line, stdout)
		}
		for _, ds := range c.want {
			if seen[ds] != 1 {
				t.Errorf("%q: %s named %d times, want once", c.line, ds, seen[ds])
			}
		}
		if len(seen) != len(c.want) {
			t.Errorf("%q: named %v, want %v", c.line, seen, c.want)
		}
	}
	if got := s.log(); len(got) != 3 {
		t.Errorf("calls %q, want one zfs list per line", got)
	}
	if got := s.refused(); len(got) != 0 {
		t.Errorf("refused %q", got)
	}
	// The pools go in the order they first appear, after -r drops the targets under another.
	want := "Would run these commands, one per pool:\n\nzfs snapshot -r zf2@" + testSnapName + "\nzfs snapshot -r tank@" + testSnapName + "\n\n"
	if code, stdout, stderr := s.run("create", "-n", "-r", "tank/home", "zf2", "tank", "/zf2/data"); code != 0 || stdout != want {
		t.Errorf("pool order: exit %d, stderr %q, got\n%s\nwant\n%s", code, stderr, stdout, want)
	} else {
		checkSpacing(t, "pool order", stdout, false)
	}
	// A pool whose name starts with another's is its own pool, and isn't under the other with -r.
	s.set(zfsListCmd.String(), zfsFixture()+"tank2\tfilesystem\t1\t1\t-\t-\tyes\t/tank2\ntank2/x\tfilesystem\t1\t1\t-\t-\tyes\t/tank2/x\n")
	for _, c := range []struct{ line, want string }{
		{"create -n tank tank2 tank/home", "zfs snapshot tank@" + testSnapName + " tank/home@" + testSnapName + "\nzfs snapshot tank2@" + testSnapName},
		{"create -n -r tank tank2/x tank2", "zfs snapshot -r tank@" + testSnapName + "\nzfs snapshot -r tank2@" + testSnapName},
	} {
		want := "Would run these commands, one per pool:\n\n" + c.want + "\n\n"
		if code, stdout, stderr := s.run(strings.Fields(c.line)...); code != 0 || stdout != want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr, stdout, want)
		}
	}
}

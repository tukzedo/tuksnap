package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	testNow  = time.Date(2026, 11, 5, 20, 0, 0, 0, time.UTC)
	testZone = time.FixedZone("UTC-8", -8*3600)
)

// No test runs the real zfs or btrfs, since the empty system finds no commands.
func TestMain(m *testing.M) {
	newSystem = func() *system { return &system{now: testNow, loc: testZone} }
	os.Exit(m.Run())
}

// standin is a stand-in zfs and btrfs that prints the output of fixtures. See testdata/standin.bash.
type standin struct {
	t   *testing.T
	bin string
	dir string
	sys *system
}

func newStandin(t *testing.T) *standin {
	t.Helper()
	root := t.TempDir()
	s := &standin{t: t, bin: filepath.Join(root, "bin"), dir: filepath.Join(root, "fixtures")}
	script, err := os.ReadFile("testdata/standin.bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{s.bin, s.dir} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"zfs", "btrfs"} {
		if err := os.WriteFile(filepath.Join(s.bin, name), script, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mountinfo := filepath.Join(root, "mountinfo")
	if err := os.WriteFile(mountinfo, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s.sys = &system{dirs: []string{s.bin}, env: []string{"TUKSNAP_STANDIN=" + s.dir}, mountinfo: mountinfo, sysfs: filepath.Join(root, "sysfs"), now: testNow, loc: testZone}
	return s
}

func (s *standin) fixture(line string) string {
	return filepath.Join(s.dir, strings.ReplaceAll(line, "/", "%"))
}

func (s *standin) write(path, text string) {
	s.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *standin) set(line, out string) {
	s.write(s.fixture(line)+".out", out)
}

// setUntil makes the stand-in print before for line until call has been made, and after that the output of line's own fixture.
func (s *standin) setUntil(line, call, before string) {
	s.write(s.fixture(line)+".until", call+"\n")
	s.write(s.fixture(line)+".until.out", before)
}

func (s *standin) fail(line, stderr string, rc int) {
	s.write(s.fixture(line)+".out", "")
	s.write(s.fixture(line)+".err", stderr)
	s.write(s.fixture(line)+".rc", strconv.Itoa(rc))
}

func (s *standin) mounts(lines ...string) {
	s.write(s.sys.mountinfo, strings.Join(lines, "\n")+"\n")
}

// drop makes the program look not installed.
func (s *standin) drop(name string) {
	s.t.Helper()
	if err := os.Remove(filepath.Join(s.bin, name)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *standin) log() []string {
	b, err := os.ReadFile(filepath.Join(s.dir, "calls"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		s.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// clearCalls removes the call log, so an earlier run's calls don't count toward a later run or its .until fixtures.
func (s *standin) clearCalls() {
	s.t.Helper()
	if err := os.Remove(filepath.Join(s.dir, "calls")); err != nil && !os.IsNotExist(err) {
		s.t.Fatal(err)
	}
}

func (s *standin) calls() []string {
	var c []string
	for _, l := range s.log() {
		if !strings.HasPrefix(l, "REFUSED ") {
			c = append(c, l)
		}
	}
	return c
}

func (s *standin) refused() []string {
	var c []string
	for _, l := range s.log() {
		if r, ok := strings.CutPrefix(l, "REFUSED "); ok {
			c = append(c, r)
		}
	}
	return c
}

func (s *standin) run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runOn(s.sys, args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// emptyListText returns what a passing list line prints on the empty system TestMain sets, from constants rather than the printer.
func emptyListText(args []string) string {
	p := parseArgs(args)
	if p.explain {
		return explainText(p.steps)
	}
	switch {
	case p.dryRun && kindsNeeded(p) == "zfs":
		return "Wouldn't run any commands, since there's no ZFS to read.\n\n"
	case p.dryRun && kindsNeeded(p) == "btrfs":
		return "Wouldn't run any commands, since there's no mounted Btrfs to read.\n\n"
	case p.dryRun:
		return "Wouldn't run any commands, since there's no ZFS or mounted Btrfs to read.\n\n"
	case p.json:
		return "{\n  \"format\": 1,\n  \"snapshots\": []\n}\n"
	case p.names && p.noHeads:
		return ""
	case p.names:
		return "NAME\n"
	}
	return "No snapshots.\n\n"
}

// [dgmjv] The stand-in refuses anything that writes, and the empty system finds nothing.
func TestStandinRefusesWrites(t *testing.T) {
	if _, ok := newSystem().look("zfs"); ok {
		t.Fatal("the test system finds a zfs")
	}
	if _, ok := newSystem().look("btrfs"); ok {
		t.Fatal("the test system finds a btrfs")
	}
	s := newStandin(t)
	writes := []command{
		{"zfs", []string{"snapshot", "tank@x"}},
		{"zfs", []string{"destroy", "tank@x"}},
		{"zfs", []string{"rollback", "tank@x"}},
		{"btrfs", []string{"filesystem", "label", "/", "x"}},
		{"btrfs", []string{"subvolume", "snapshot", "/", "/x"}},
		{"btrfs", []string{"subvolume", "delete", "/x"}},
		{"btrfs", []string{"property", "set", "/", "ro", "false"}},
		{"btrfs", []string{"quota", "enable", "/"}},
		{"btrfs", []string{"quota", "rescan", "/"}},
		{"btrfs", []string{"quota", "rescan", "-w", "/"}},
		{"btrfs", []string{"quota", "rescan", "-s", "-w", "/"}},
		{"btrfs", []string{"qgroup", "create", "1/100", "/"}},
	}
	for _, c := range writes {
		if _, err := s.sys.output(c); err == nil || !strings.Contains(err.Error(), "refuses") {
			t.Errorf("%s: err %v, want refused", c, err)
		}
	}
	if got := s.refused(); len(got) != len(writes) {
		t.Errorf("refused %q, want all %d", got, len(writes))
	}
	if _, err := s.sys.output(command{"zfs", []string{"list", "-H"}}); err == nil || !strings.Contains(err.Error(), "no fixture") {
		t.Errorf("a read without a fixture: err %v", err)
	}
	s.set("btrfs filesystem label /mnt/a b", "lbl\n")
	if out, err := s.sys.output(command{"btrfs", []string{"filesystem", "label", "/mnt/a b"}}); err != nil || out != "lbl\n" {
		t.Errorf("label read: %q, %v", out, err)
	}
	s.drop("zfs")
	if _, err := s.sys.output(zfsListCmd); !errors.Is(err, errNotInstalled) {
		t.Errorf("a dropped zfs: err %v, want errNotInstalled", err)
	}
}

// [dgmpp] A relative folder in PATH is skipped, so a zfs there neither runs nor sends exec to the real PATH.
func TestLookSkipsRelativeDirs(t *testing.T) {
	s := newStandin(t)
	// A bare name must not be looked up in PATH, so an empty PATH keeps exec from running a real zfs.
	t.Setenv("PATH", "")
	t.Chdir(filepath.Dir(s.bin))
	for _, dirs := range [][]string{{"bin"}, {"./bin"}, {"bin/"}, {""}} {
		sys := &system{dirs: dirs, env: s.sys.env, mountinfo: s.sys.mountinfo, now: testNow, loc: testZone}
		if p, ok := sys.look("zfs"); ok {
			t.Errorf("dirs %q: found %q", dirs, p)
		}
	}
	t.Chdir(s.bin)
	for _, dirs := range [][]string{{"."}, {"./"}} {
		sys := &system{dirs: dirs, env: s.sys.env, mountinfo: s.sys.mountinfo, now: testNow, loc: testZone}
		if p, ok := sys.look("zfs"); ok {
			t.Errorf("dirs %q: found %q", dirs, p)
		}
		if _, err := sys.output(zfsListCmd); !errors.Is(err, errNotInstalled) {
			t.Errorf("dirs %q: err %v, want errNotInstalled", dirs, err)
		}
	}
	sys := &system{dirs: []string{".", s.bin}, env: s.sys.env, mountinfo: s.sys.mountinfo, now: testNow, loc: testZone}
	if p, ok := sys.look("zfs"); !ok || p != filepath.Join(s.bin, "zfs") {
		t.Errorf("an absolute folder after a relative one: %q, %v", p, ok)
	}
}

// zfsFixture returns one pool with what a listing has to handle: a hold, a clone, a legacy mount point, a volume, and a mount point with a space.
func zfsFixture() string {
	at := func(y int, mo time.Month, d, h, mi, s int) string {
		return strconv.FormatInt(time.Date(y, mo, d, h, mi, s, 0, testZone).Unix(), 10)
	}
	rows := [][]string{
		{"tank", "filesystem", at(2026, 1, 1, 0, 0, 0), "5000000000", "-", "-", "yes", "/tank"},
		{"tank/home", "filesystem", at(2026, 1, 1, 0, 0, 0), "4000000000", "-", "-", "yes", "/tank/home"},
		{"tank/legacy", "filesystem", at(2026, 1, 1, 0, 0, 0), "1000", "-", "-", "no", "legacy"},
		{"tank/vol", "volume", at(2026, 1, 1, 0, 0, 0), "1000", "-", "-", "-", "-"},
		{"tank/sp", "filesystem", at(2026, 1, 1, 0, 0, 0), "1000", "-", "-", "yes", "/mnt/a b"},
		{"tank/home@0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade", "snapshot", at(2026, 11, 3, 11, 42, 7), "12900000", "0", "-", "-", "-"},
		{"tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly", "snapshot", at(2026, 11, 1, 1, 0, 0), "1320702443", "1", "tank/clone", "-", "-"},
		{"tank@a", "snapshot", at(2026, 10, 1, 0, 0, 0), "512", "0", "-", "-", "-"},
		{"tank/legacy@b", "snapshot", at(2026, 10, 2, 0, 0, 0), "0", "2", "", "-", "-"},
		{"tank/vol@c", "snapshot", at(2026, 10, 3, 0, 0, 0), "2048", "0", "tank/v2", "-", "-"},
		{"tank/sp@d", "snapshot", at(2026, 10, 4, 0, 0, 0), "1023999", "0", "-", "-", "-"},
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join(r, "\t") + "\n")
	}
	return b.String()
}

// [dgmjr] One zfs list call gives every snapshot, with its path, size, hold and clone.
func TestListZFS(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture())
	code, stdout, stderr := s.run("list")
	want := "" +
		"NAME                                                              CREATED                  SIZE  NOTES\n" +
		"tank@a                                                            2026-10-01 00:00:00     512 B\n" +
		"tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly         2026-11-01 01:00:00  1.23 GiB  held, cloned\n" +
		"tank/home@0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade  2026-11-03 11:42:07  12.3 MiB\n" +
		"tank/legacy@b                                                     2026-10-02 00:00:00       0 B  held\n" +
		"tank/sp@d                                                         2026-10-04 00:00:00  1000 KiB\n" +
		"tank/vol@c                                                        2026-10-03 00:00:00  2.00 KiB  cloned\n" +
		"\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stderr %q, got\n%s\nwant\n%s", code, stderr, stdout, want)
	}
	checkSpacing(t, "list", stdout, false)
	if got := s.calls(); len(got) != 1 || got[0] != zfsListCmd.String() {
		t.Errorf("calls %q, want the one zfs list", got)
	}

	mounts, err := readMounts(s.sys)
	if err != nil {
		t.Fatal(err)
	}
	_, snaps, err := listZFS(s.sys, mounts)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	for _, sn := range snaps {
		paths[sn.name] = sn.path
		if sn.fsType != "zfs" || sn.source != strings.SplitN(sn.name, "@", 2)[0] {
			t.Errorf("%s: type %q, source %q", sn.name, sn.fsType, sn.source)
		}
	}
	wantPaths := map[string]string{
		"tank@a":        "/tank/.zfs/snapshot/a",
		"tank/legacy@b": "", // this path is read from mountinfo, with the Btrfs mounts
		"tank/vol@c":    "",
		"tank/sp@d":     "/mnt/a b/.zfs/snapshot/d",
		"tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly": "/tank/home/.zfs/snapshot/0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly",
	}
	for name, p := range wantPaths {
		if paths[name] != p {
			t.Errorf("%s: path %q, want %q", name, paths[name], p)
		}
	}

	// A line that can't be read fails the listing rather than being dropped.
	for _, bad := range []string{
		"tank@x\tsnapshot\t1\t2\t0\t-\t-\n",
		"tank@x\tsnapshot\tsoon\t2\t0\t-\t-\t-\n",
		"tank@x\tsnapshot\t1\t-\t0\t-\t-\t-\n",
		"tank@x\tsnapshot\t1\t-5\t0\t-\t-\t-\n",
		"tank@x\tsnapshot\t1\t2\t-\t-\t-\t-\n",
		"tank\tsnapshot\t1\t2\t0\t-\t-\t-\n",
	} {
		if _, _, err := parseZFSList(bad, testZone); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// [dgmjs] --names, --json and -H, and what picking nothing prints.
func TestListFormats(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank@b\tsnapshot\t1793000000\t5\t0\t-\t-\t-",
		"tank@a\tsnapshot\t1792000000\t2000\t3\tt/c1,t/c2\t-\t-",
		"tank/v\tvolume\t1\t1\t-\t-\t-\t-",
		"tank/v@<&>\tsnapshot\t1792000000\t0\t0\t-\t-\t-",
	}, "\n")+"\n")
	jsonWant := `{
  "format": 1,
  "snapshots": [
    {
      "name": "tank@a",
      "type": "zfs",
      "source": "tank",
      "path": "/tank/.zfs/snapshot/a",
      "created": "2026-10-14T09:46:40-08:00",
      "size": 2000,
      "held": true,
      "cloned": true
    },
    {
      "name": "tank@b",
      "type": "zfs",
      "source": "tank",
      "path": "/tank/.zfs/snapshot/b",
      "created": "2026-10-25T23:33:20-08:00",
      "size": 5,
      "held": false,
      "cloned": false
    },
    {
      "name": "tank/v@<&>",
      "type": "zfs",
      "source": "tank/v",
      "path": null,
      "created": "2026-10-14T09:46:40-08:00",
      "size": 0,
      "held": false,
      "cloned": false
    }
  ]
}
`
	table := "tank@a      2026-10-14 09:46:40  1.95 KiB  held, cloned\n" +
		"tank@b      2026-10-25 23:33:20       5 B\n" +
		"tank/v@<&>  2026-10-14 09:46:40       0 B\n\n"
	cases := []struct {
		line string
		want string
	}{
		{"list --names", "NAME\ntank@a\ntank@b\ntank/v@<&>\n"},
		{"list --names -H", "tank@a\ntank@b\ntank/v@<&>\n"},
		{"list --names --no-headers", "tank@a\ntank@b\ntank/v@<&>\n"},
		{"list --json", jsonWant},
		{"list --json -H", jsonWant},
		{"list -H", table},
		{"list --type all", "NAME        CREATED                  SIZE  NOTES\n" + table},
		{"list --type zfs --names", "NAME\ntank@a\ntank@b\ntank/v@<&>\n"},
		{"list --type btrfs", "No snapshots.\n\n"},
		{"list --type btrfs -H", "No snapshots.\n\n"},
		{"list --type btrfs --names", "NAME\n"},
		{"list --type btrfs --names -H", ""},
		{"list --type btrfs --json", "{\n  \"format\": 1,\n  \"snapshots\": []\n}\n"},
		{"list --quiet --names", "NAME\ntank@a\ntank@b\ntank/v@<&>\n"},
		{"list -r", "NAME        CREATED                  SIZE  NOTES\n" + table},
	}
	for _, c := range cases {
		code, stdout, stderr := s.run(strings.Fields(c.line)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr, stdout, c.want)
		}
		if !strings.Contains(c.line, "--names") && !strings.Contains(c.line, "--json") {
			checkSpacing(t, c.line, stdout, false)
		}
	}
	// The empty system's text matches the printer's.
	for _, line := range []string{"list", "list -H", "list --names", "list --names -H", "list --json", "list -n", "list --dry-run --json"} {
		var stdout, stderr bytes.Buffer
		if code := run(strings.Fields(line), &stdout, &stderr); code != 0 || stdout.String() != emptyListText(strings.Fields(line)) {
			t.Errorf("%q on no system: exit %d, got %q", line, code, stdout.String())
		}
	}
}

// [dgmjt] --dry-run prints the commands and runs none.
func TestListDryRun(t *testing.T) {
	s := newStandin(t)
	want := "Would run these commands, which only read:\n\n" +
		"zfs list -H -p -t filesystem,volume,snapshot -o name,type,creation,used,userrefs,clones,mounted,mountpoint\n\n"
	none := "Wouldn't run any commands, since there's no ZFS or mounted Btrfs to read.\n\n"
	noBtrfs := "Wouldn't run any commands, since there's no mounted Btrfs to read.\n\n"
	for _, c := range []struct{ line, want string }{
		{"list --dry-run", want},
		{"list -n", want},
		{"list -n --quiet", want},
		{"list -n --json", want},
		{"list -n --type zfs", want},
		{"list -n --type btrfs", noBtrfs},
		{"list -n --explain", "No filters.\n\n"},
	} {
		code, stdout, stderr := s.run(strings.Fields(c.line)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr, stdout, c.want)
		}
		checkSpacing(t, c.line, stdout, false)
	}
	if got := s.log(); len(got) != 0 {
		t.Errorf("a dry run ran %q", got)
	}
	s.drop("zfs")
	if code, stdout, _ := s.run("list", "-n"); code != 0 || stdout != none {
		t.Errorf("no zfs: exit %d, got %q", code, stdout)
	}
	if code, stdout, _ := s.run("list", "-n", "--type", "zfs"); code != 0 || stdout != "Wouldn't run any commands, since there's no ZFS to read.\n\n" {
		t.Errorf("no zfs, --type zfs: exit %d, got %q", code, stdout)
	}
}

// [dgmjw] A listing that fails is a warning and exit 1, and the rest still prints.
func TestListWarnings(t *testing.T) {
	s := newStandin(t)
	s.fail(zfsListCmd.String(), "cannot open 'tank': Permission denied.\nsecond line\n", 1)
	code, stdout, stderr := s.run("list")
	if code != 1 || stdout != "No snapshots.\n\n" || stderr != "tuksnap: can't read the ZFS snapshots: cannot open 'tank': Permission denied.\n\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	checkSpacing(t, "warning", stderr, false)

	s.set(zfsListCmd.String(), "tank@a\tsnapshot\t1\n")
	if err := os.Remove(s.fixture(zfsListCmd.String()) + ".rc"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.fixture(zfsListCmd.String()) + ".err"); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = s.run("list", "--json")
	if code != 1 || !strings.HasPrefix(stderr, "tuksnap: can't read the ZFS snapshots: a line from zfs list has 3 fields") || !strings.Contains(stdout, `"snapshots": []`) {
		t.Errorf("bad line: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// zfs not being there isn't a warning, since a box can have only Btrfs.
	s.drop("zfs")
	if code, stdout, stderr := s.run("list"); code != 0 || stderr != "" || stdout != "No snapshots.\n\n" {
		t.Errorf("no zfs: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code := runOn(s.sys, []string{"list"}, failWriter{}, &bytes.Buffer{}); code != 1 {
		t.Errorf("full stdout: exit %d, want 1", code)
	}
}

// [dgmjx] Sizes and the commands as a shell would read them.
func TestSizeAndCommandText(t *testing.T) {
	for n, want := range map[int64]string{
		-1: "-", 0: "0 B", 1023: "1023 B", 1024: "1.00 KiB", 1536: "1.50 KiB", 10235: "10.0 KiB", 10240: "10.0 KiB",
		102400: "100 KiB", 1048063: "1023 KiB", 1048575: "1.00 MiB", 1 << 20: "1.00 MiB", 1320702443: "1.23 GiB",
		12900000: "12.3 MiB", 1 << 40: "1.00 TiB", 1<<63 - 1: "8.00 EiB", 10229: "9.99 KiB", 10234: "9.99 KiB", 102349: "100 KiB",
	} {
		if got := formatSize(n); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", n, got, want)
		}
	}
	for c, want := range map[*command]string{
		{"btrfs", []string{"filesystem", "label", "/mnt/a b"}}:      "btrfs filesystem label '/mnt/a b'",
		{"btrfs", []string{"filesystem", "label", "/mnt/it's"}}:     `btrfs filesystem label '/mnt/it'\''s'`,
		{"btrfs", []string{"subvolume", "list", "-u", "/"}}:         "btrfs subvolume list -u /",
		{"zfs", []string{"snapshot", "tank@0s7_x", ""}}:             "zfs snapshot tank@0s7_x ''",
		{"zfs", []string{"list", "$HOME", "a*", "~x", "a\tb", "é"}}: `zfs list '$HOME' 'a*' '~x' 'a	b' 'é'`,
	} {
		if got := c.String(); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// passText returns what a line that passes prints on the empty system: the list text for list, and the not-built text for the rest.
func passText(args []string) string {
	if parseArgs(args).command == "list" {
		return emptyListText(args)
	}
	return notYetText
}

// [dgmpq] What's under a dataset follows it, ahead of a sibling whose name starts the same.
func TestSortKeepsChildrenTogether(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var snaps []snapshot
	for _, src := range []string{"tank/home-old", "tank/home/user", "tank", "tank/home", "tank/home/user/a", "tank/home.x", "tank-b", "lbl/@home", "lbl/@", "tank/home/user-2"} {
		snaps = append(snaps, snapshot{name: src + "@x", source: src, created: at})
	}
	snaps = append(snaps, snapshot{name: "tank/home@a", source: "tank/home", created: at.Add(-time.Hour)})
	sortSnapshots(snaps)
	var got []string
	for _, s := range snaps {
		got = append(got, s.name)
	}
	want := []string{"lbl/@@x", "lbl/@home@x", "tank@x", "tank/home@a", "tank/home@x", "tank/home/user@x", "tank/home/user/a@x", "tank/home/user-2@x", "tank/home-old@x", "tank/home.x@x", "tank-b@x"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, c := range []struct {
		a, b string
		want int
	}{{"", "", 0}, {"", "a", -1}, {"a/b", "a/b", 0}, {"a", "a/b", -1}, {"a/b", "a", 1}, {"a/b", "a-b", -1}, {"a/", "a", 1}} {
		if got := compareParts(c.a, c.b); got != c.want {
			t.Errorf("compareParts(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

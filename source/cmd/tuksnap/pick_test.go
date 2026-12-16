package main

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func ago(d time.Duration) time.Time { return testNow.Add(-d) }

const day = 24 * time.Hour

// pickFixture returns ZFS snapshots with sizes and paths, and Btrfs snapshots without either, since a Btrfs without quotas doesn't report them.
func pickFixture() []snapshot {
	return []snapshot{
		{fsType: "zfs", name: "tank/home@a_hourly", source: "tank/home", path: "/tank/home/.zfs/snapshot/a_hourly", created: ago(1 * time.Hour), size: 2_000_000},
		{fsType: "zfs", name: "tank/home@b_hourly", source: "tank/home", path: "/tank/home/.zfs/snapshot/b_hourly", created: ago(5 * day), size: 500},
		{fsType: "zfs", name: "tank/home@c_daily", source: "tank/home", path: "/tank/home/.zfs/snapshot/c_daily", created: ago(10 * day), size: 1_000_000},
		{fsType: "zfs", name: "tank@d_daily", source: "tank", path: "/tank/.zfs/snapshot/d_daily", created: ago(2 * day), size: 1024},
		{fsType: "zfs", name: "tank/vol@e_keep", source: "tank/vol", created: ago(40 * day), size: 0},
		{fsType: "btrfs", name: "bf7/@home@f_hourly", source: "bf7/@home", created: ago(2 * time.Hour), size: -1},
		{fsType: "btrfs", name: "bf7/@home@g_daily", source: "bf7/@home", created: ago(20 * day), size: -1},
	}
}

func pickedNames(t *testing.T, line string, snaps []snapshot) ([]string, error) {
	t.Helper()
	p := parseArgs(append([]string{"list"}, strings.Fields(line)...))
	if p.err != nil {
		t.Fatalf("%q: %v", line, p.err)
	}
	got, err := pick(p.steps, snaps, testNow)
	var names []string
	for _, s := range got {
		names = append(names, strings.SplitN(s.name, "@", 3)[len(strings.SplitN(s.name, "@", 3))-1])
	}
	slices.Sort(names)
	return names, err
}

// [dgmjy] Each step works on the list so far, in order, as Filters in design.md says.
func TestPickSteps(t *testing.T) {
	all := "a_hourly b_hourly c_daily d_daily e_keep f_hourly g_daily"
	cases := []struct{ line, want string }{
		{"", all},
		{"--all", all},
		{"--inc tank/*", "a_hourly b_hourly c_daily e_keep"},
		{"--inc tank*", "a_hourly b_hourly c_daily d_daily e_keep"},
		{"--inc *_hourly --older-than 3d --inc *_daily", "b_hourly c_daily d_daily g_daily"},
		{"--older-than 3d", "b_hourly c_daily e_keep g_daily"},
		{"--newer-than 3d", "a_hourly d_daily f_hourly"},
		{"--not --older-than 3d", "a_hourly d_daily f_hourly"},
		{"--type zfs --not --older-than 3d", "a_hourly d_daily"},
		{"--all --type zfs --not --older-than 3d", "a_hourly d_daily"},
		{"--all --type zfs --or --not --older-than 3d", all},
		{"--inc *_hourly --type zfs --or --not --older-than 3d", "a_hourly b_hourly d_daily f_hourly"},
		{"--type btrfs", "f_hourly g_daily"},
		{"--inc tank* --and --inc *_daily", "c_daily d_daily"},
		{"--inc tank/* --or --inc *_hourly", "a_hourly b_hourly c_daily e_keep f_hourly"},
		{"--exc *_hourly", "c_daily d_daily e_keep g_daily"},
		{"--exc *_hourly --or --newer-than 3d", "a_hourly c_daily d_daily e_keep f_hourly g_daily"},
		{"--inc tank/* [ --inc *_hourly --or --older-than 30d ]", "a_hourly b_hourly e_keep"},
		{"--inc tank/* --not [ --inc *_hourly ]", "c_daily e_keep"},
		{"--inc tank/home@* --or [ --inc *_daily --newer-than 30d ]", "a_hourly b_hourly c_daily d_daily g_daily"},
		{"[ [ --inc *_keep ] ]", "e_keep"},
		{"--type zfs --exc *_hourly", "c_daily d_daily e_keep"},
		{"--inc * --type zfs --exc *_hourly", "c_daily d_daily e_keep f_hourly g_daily"},
		{"--inc-r home", "a_hourly b_hourly c_daily f_hourly g_daily"},
		{"--inc-r ^home", ""},
		{"--inc-r HOME", ""},
		{"-i --inc-r HOME", "a_hourly b_hourly c_daily f_hourly g_daily"},
		{"--inc TANK/*", ""},
		{"-i --inc TANK* -ni --exc *HOURLY", "a_hourly b_hourly c_daily d_daily e_keep"},
		{"--inc /tank/home/*", "a_hourly b_hourly c_daily"},
		{"--inc /tank/*", "a_hourly b_hourly c_daily d_daily"},
		{"--match path --inc-r ^/tank/home/", "a_hourly b_hourly c_daily"},
		{"--match path --inc *", "a_hourly b_hourly c_daily d_daily"},
		{"--match path --inc * --match name --or --inc *_keep", "a_hourly b_hourly c_daily d_daily e_keep"},
		{"--type zfs --larger-than 1MB", "a_hourly"},
		{"--type zfs --larger-than 0.9MB", "a_hourly c_daily"},
		{"--type zfs --larger-than 976KiB", "a_hourly c_daily"},
		{"--type zfs --larger-than 977KiB", "a_hourly"},
		{"--type zfs --smaller-than 1KiB", "b_hourly e_keep"},
		{"--type zfs --not --smaller-than 1kib", "a_hourly c_daily d_daily"},
		{"--inc tank/* --larger-than 1GB", ""},
		{"--type zfs --older-than 292y", ""},
		{"--newer-than 292y", all},
	}
	for _, c := range cases {
		got, err := pickedNames(t, c.line, pickFixture())
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%q: got %q, err %v, want %q", c.line, strings.Join(got, " "), err, c.want)
		}
	}

	// A size filter on a snapshot with no known size is an error, but only where it's tested.
	for _, line := range []string{"--larger-than 1MB", "--not --smaller-than 1MB", "--inc *_hourly --larger-than 1MB", "--inc tank/* --or --larger-than 1MB", "[ --smaller-than 1GB ]"} {
		_, err := pickedNames(t, line, pickFixture())
		opt := "--larger-than"
		if strings.Contains(line, "smaller") {
			opt = "--smaller-than"
		}
		if err == nil || !strings.HasPrefix(err.Error(), opt+" can't tell the size of bf7/@home@") || !strings.Contains(err.Error(), "quotas") || !strings.HasSuffix(err.Error(), "Use --type zfs to leave Btrfs out") {
			t.Errorf("%q: err %v, want the size error", line, err)
		}
	}
}

// [dgmk1] Sizes are exact, and can't overflow.
func TestSizeBytesExact(t *testing.T) {
	for v, want := range map[string]string{
		"1.5GB": "1500000000", "2GiB": "2147483648", "1b": "1", "0.5KiB": "512", "1kb": "1000", "3EiB": "3458764513820540928",
		"99999999999999999999999EiB": "115292150460684697599998847078495393153024",
	} {
		got, err := sizeBytes(v)
		w, _ := new(big.Rat).SetString(want)
		if err != nil || got.Cmp(w) != 0 {
			t.Errorf("sizeBytes(%q) = %v, %v, want %s", v, got, err, want)
		}
	}
	for _, v := range []string{"1", "GB", "1XB", "-1GB", "1.GB"} {
		if _, err := sizeBytes(v); err == nil {
			t.Errorf("sizeBytes(%q): no error", v)
		}
	}
	// A size past int64 still compares.
	snaps := []snapshot{{fsType: "zfs", name: "t@big", size: 1<<63 - 1}}
	if got, _ := pickedNames(t, "--larger-than 99999999999999999999999EiB", snaps); len(got) != 0 {
		t.Errorf("a huge size picked %q", got)
	}
	if got, _ := pickedNames(t, "--larger-than 7EiB", snaps); len(got) != 1 {
		t.Errorf("7EiB didn't pick the 8 EiB snapshot")
	}
}

func resolveFixture() ([]dataset, []snapshot) {
	sets := []dataset{
		{fsType: "zfs", name: "tank", mountpoint: "/tank", mounted: true},
		{fsType: "zfs", name: "tank/home", mountpoint: "/tank/home", mounted: true},
		{fsType: "zfs", name: "tank/home/sub", mountpoint: "/tank/home/sub", mounted: true},
		{fsType: "zfs", name: "tank/homer", mountpoint: "/tank/homer", mounted: true},
		{fsType: "zfs", name: "rpool/be1", mountpoint: "/", mounted: true},
		{fsType: "zfs", name: "rpool/be2", mountpoint: "/", mounted: false},
		{fsType: "zfs", name: "a/x", mountpoint: "/dup", mounted: true},
		{fsType: "zfs", name: "b/x", mountpoint: "/dup", mounted: true},
		{fsType: "zfs", name: "c/x", mountpoint: "/dup", mounted: true},
	}
	// The snapshots are as listZFS gives them without mountinfo.
	zfsPaths(sets, nil)
	var snaps []snapshot
	for _, n := range []string{"tank@x", "tank/home@x", "tank/home@y", "tank/home/sub@x", "tank/home/sub@y", "tank/homer@x", "rpool/be1@x", "rpool/be2@x"} {
		src, sn, _ := strings.Cut(n, "@")
		mp := "/" + src
		if strings.HasPrefix(src, "rpool/") {
			mp = ""
		}
		snaps = append(snaps, snapshot{fsType: "zfs", name: n, source: src, path: mp + "/.zfs/snapshot/" + sn})
	}
	return sets, snaps
}

// [dgmjz] A target names one thing, read as typed, and -r takes in what's under it.
func TestResolveTargets(t *testing.T) {
	sets, snaps := resolveFixture()
	cases := []struct{ line, want string }{
		{"", "tank@x tank/home@x tank/home@y tank/home/sub@x tank/home/sub@y tank/homer@x rpool/be1@x rpool/be2@x"},
		{"tank", "tank@x"},
		{"tank/home", "tank/home@x tank/home@y"},
		{"-r tank/home", "tank/home@x tank/home@y tank/home/sub@x tank/home/sub@y"},
		{"tank/home --recursive", "tank/home@x tank/home@y tank/home/sub@x tank/home/sub@y"},
		{"tank/home@x", "tank/home@x"},
		{"-r tank/home@x", "tank/home@x tank/home/sub@x"},
		{"/", "rpool/be1@x"},
		{"/tank/home", "tank/home@x tank/home@y"},
		{"/tank/home/.zfs/snapshot/y", "tank/home@y"},
		{"tank tank/homer", "tank@x tank/homer@x"},
		{"tank tank", "tank@x"},
		{"--type zfs tank", "tank@x"},
	}
	for _, c := range cases {
		p := parseArgs(append([]string{"list"}, strings.Fields(c.line)...))
		got, err := resolveTargets(sets, snaps, p.targets, p.recurse)
		var names []string
		for _, s := range got {
			names = append(names, s.name)
		}
		if err != nil || strings.Join(names, " ") != c.want {
			t.Errorf("%q: got %q, err %v, want %q", c.line, names, err, c.want)
		}
	}
	for _, c := range []struct{ line, want string }{
		{"tank/hom", `nothing is named "tank/hom"`},
		{"tank/*", `nothing is named "tank/*". A target is read as typed, so use --inc for a pattern`},
		{"tank/home@?", `nothing is named "tank/home@?". A target is read as typed, so use --inc for a pattern`},
		{"--type btrfs tank", `nothing is named "tank"`},
		{"tank --type btrfs tank/home", `nothing is named "tank/home"`},
		{"/tank/nope/", `nothing is named "/tank/nope/"`},
		{"/dup", `"/dup" picks more than one name: a/x, b/x, and c/x`},
	} {
		p := parseArgs(append([]string{"list"}, strings.Fields(c.line)...))
		if _, err := resolveTargets(sets, snaps, p.targets, p.recurse); err == nil || err.Error() != c.want {
			t.Errorf("%q: err %v, want %s", c.line, err, c.want)
		}
	}
	if got := joinAnd([]string{"a", "b"}); got != "a and b" {
		t.Errorf("joinAnd of 2: %q", got)
	}
}

// [dgmk0] Targets and filters through the whole command, with what list reads.
func TestListTargetsAndFilters(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), zfsFixture())
	for _, c := range []struct{ line, want string }{
		{"list tank/home --names -H", "tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly\ntank/home@0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade\n"},
		{"list --names -H --inc *_tuksnap_*", "tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly\n"},
		{"list -H --names /tank --older-than 30d", "tank@a\n"},
		{"list -H --names -r tank --older-than 30d --or --larger-than 1GiB", "tank@a\ntank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly\ntank/legacy@b\ntank/sp@d\ntank/vol@c\n"},
		{"list --type btrfs -H", "No snapshots.\n\n"},
		{"list --inc nothing*", "No snapshots.\n\n"},
	} {
		code, stdout, stderr := s.run(strings.Fields(c.line)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr, stdout, c.want)
		}
	}
	for _, c := range []struct{ line, want string }{
		{"list tank/hom", `tuksnap: nothing is named "tank/hom".` + "\n\n"},
		{"list tank/* --names", `tuksnap: nothing is named "tank/*". A target is read as typed, so use --inc for a pattern.` + "\n\n"},
	} {
		code, stdout, stderr := s.run(strings.Fields(c.line)...)
		if code != 2 || stdout != "" || stderr != c.want {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want %q", c.line, code, stdout, stderr, c.want)
		}
	}
	// --type btrfs never reads ZFS, even through a target or a bracket.
	before := len(s.calls())
	for _, line := range []string{"list --type btrfs", "list --type btrfs [ --older-than 1d ]", "list --type btrfs --inc x --or --larger-than 1GB"} {
		if code, _, _ := s.run(strings.Fields(line)...); code != 0 {
			t.Errorf("%q: exit %d", line, code)
		}
	}
	if got := s.calls(); len(got) != before {
		t.Errorf("--type btrfs ran %q", got[before:])
	}
	// list prints a warning, then a target error, and exits 2.
	s.fail(zfsListCmd.String(), "Permission denied\n", 1)
	if code, stdout, stderr := s.run("list", "tank"); code != 2 || stdout != "" || stderr != "tuksnap: can't read the ZFS snapshots: Permission denied.\n\ntuksnap: nothing is named \"tank\".\n\n" {
		t.Errorf("a warning then a target error: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	for _, c := range []struct{ line, want string }{
		{"list", "all"},
		{"list --type zfs", "zfs"},
		{"list --type btrfs tank", "btrfs"},
		{"list tank --type btrfs", "all"},
		{"list --type zfs --inc a --type btrfs --or --inc b", "all"},
		{"list --type zfs --inc a [ --type btrfs --inc b ]", "all"},
		{"list --type zfs [ --inc a --type btrfs ]", "zfs"},
		{"list --type zfs [ --inc a ] --older-than 1d", "zfs"},
		{"list --type btrfs --inc a --type all", "btrfs"},
		{"list --inc a --type btrfs --or --older-than 1d", "all"},
	} {
		if got := kindsNeeded(parseArgs(strings.Fields(c.line))); got != c.want {
			t.Errorf("kindsNeeded(%q) = %q, want %q", c.line, got, c.want)
		}
	}
	none := "Wouldn't run any commands, since there's no mounted Btrfs to read.\n\n"
	if code, stdout, _ := s.run("list", "-n", "--type", "btrfs", "--inc", "x"); code != 0 || stdout != none {
		t.Errorf("dry run with --type btrfs: exit %d, got %q", code, stdout)
	}
	if code, stdout, _ := s.run("list", "-n", "tank"); code != 0 || !strings.Contains(stdout, "zfs list") {
		t.Errorf("dry run with a target: exit %d, got %q", code, stdout)
	}
}

// [dgmk5] A bracket tests only what the step it's in would test, so a size inside one is no error on a snapshot an earlier step left out.
func TestPickBracketSizeScope(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"--inc tank/* [ --larger-than 1KB ]", "a_hourly c_daily"},
		{"--inc tank/* --not [ --larger-than 1KB ]", "b_hourly e_keep"},
		{"--inc tank/* [ [ --smaller-than 1KB ] ]", "b_hourly e_keep"},
		{"--inc tank/* [ --inc *_hourly --or --larger-than 1KB ]", "a_hourly b_hourly c_daily"},
	} {
		got, err := pickedNames(t, c.line, pickFixture())
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%q: got %q, err %v, want %q", c.line, strings.Join(got, " "), err, c.want)
		}
	}
	// The size error still shows where a bracket's step tests a Btrfs snapshot.
	for _, line := range []string{"--inc *_hourly [ --larger-than 1MB ]", "--inc tank/* --or [ --larger-than 1KB ]"} {
		if _, err := pickedNames(t, line, pickFixture()); err == nil || !strings.HasPrefix(err.Error(), "--larger-than can't tell the size of bf7/@home@") {
			t.Errorf("%q: err %v, want the size error", line, err)
		}
	}
	// The error names the option as typed.
	if _, err := pickedNames(t, "--inc *_hourly -larger-than 1MB", pickFixture()); err == nil || !strings.HasPrefix(err.Error(), "-larger-than can't tell the size of bf7/@home@") {
		t.Errorf("-larger-than: err %v, want it named as typed", err)
	}
}

// [dgmnv] A path pattern can't test a snapshot without a path, so it's left out whatever the step does, and --not on a bracket around it doesn't put it back. So an --exc written to keep a dataset's snapshots keeps them while it isn't mounted.
func TestPathlessSnapshotLeftOut(t *testing.T) {
	snaps := []snapshot{
		{fsType: "zfs", name: "tank@a", source: "tank", path: "/tank/.zfs/snapshot/a", created: ago(day)},
		{fsType: "zfs", name: "tank/secure@s", source: "tank/secure", created: ago(day)},
		{fsType: "zfs", name: "tank/other@o", source: "tank/other", created: ago(day)},
		{fsType: "btrfs", name: "bf7/@home@b", source: "bf7/@home", path: "/home/.snapshots/b", created: ago(day), size: -1},
	}
	for _, c := range []struct{ line, want string }{
		{"--inc tank* --exc /tank/secure/*", "a"},
		{"--exc /tank/secure/*", "a b"},
		{"--match path --exc /tank/secure*", "a b"},
		{"--match path --exc-r ^/tank/secure/", "a b"},
		{"--all --not [ --inc /tank/secure/* ]", "a b"},
		{"--inc zz* --or --not [ --inc /tank/secure/* ]", "a b"},
		{"--all --not [ --all [ --inc /tank/secure/* ] ]", "a b"},
		{"--all --not [ --inc /tank/secure/* --or --inc tank/other@* ]", "a b"},
		{"--all --not [ --inc tank/secure@* ]", "a b o"},
		{"--all --not [ --type btrfs --inc /tank/secure/* ]", "a b o s"},
		{"--all --not [ --inc /tank/secure/* ] --or --inc tank/secure@*", "a b s"},
		{"--inc /tank/* --or --inc tank/other@*", "a o"},
		{"--inc tank* --and --inc /tank/*", "a"},
		{"--inc /tank/* --or --inc tank/other@* --exc /x/*", "a"},
		{"--inc tank* --exc tank/secure@*", "a o"},
		{"--inc tank* --exc /x/* --or --inc tank/other@*", "a o"},
	} {
		got, err := pickedNames(t, c.line, snaps)
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%q: got %q, err %v, want %q", c.line, strings.Join(got, " "), err, c.want)
		}
	}
	// Here tank is mounted, but tank/secure isn't.
	s := newStandin(t)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank/secure\tfilesystem\t1\t1\t-\t-\tno\t/tank/secure",
		"tank@a\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/secure@s\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
	}, "\n")+"\n")
	code, stdout, stderr := s.run("list", "--names", "-H", "--type", "zfs", "--inc", "tank*", "--exc", "/tank/secure/*")
	if code != 0 || stderr != "" || stdout != "tank@a\n" {
		t.Errorf("list: exit %d, stderr %q, got %q", code, stderr, stdout)
	}
}

// [dgmp2] Random lines pick a snapshot without a path only when they'd pick it wherever it was seen, so a delete never takes one that a path filter was meant to keep.
func TestPathlessPickedOnlyIfEverywhere(t *testing.T) {
	where := []string{"", "/tank/secure/.zfs/snapshot/s", "/x/.zfs/snapshot/s", "/srv/s"}
	var snaps []snapshot
	for _, p := range where {
		snaps = append(snaps, snapshot{fsType: "zfs", name: "tank/secure@s", source: "tank/secure", path: p, created: ago(day), size: 100})
	}
	rng := rand.New(rand.NewPCG(3, 5))
	pat := func() string {
		return []string{"tank/secure@*", "tank*", "zz*", "/tank/secure/*", "/x/*", "/*", "*secure*"}[rng.IntN(7)]
	}
	var gen func(depth int) []string
	gen = func(depth int) []string {
		var line []string
		for k, n := 0, 1+rng.IntN(4); k < n; k++ {
			if rng.IntN(4) == 0 {
				line = append(line, "--match", []string{"name", "path"}[rng.IntN(2)])
			}
			join := []string{}
			if k > 0 {
				join = [][]string{{}, {"--or"}, {"--and"}, {"--or", "--not"}, {"--not"}}[rng.IntN(5)]
			}
			line = append(line, join...)
			switch r := rng.IntN(6); {
			case r == 0 && depth < 3:
				line = append(append(append(line, "["), gen(depth+1)...), "]")
			case r == 1:
				line = append(line, "--older-than", "2d")
			case r == 2:
				line = append(line, "--exc-r", []string{"secure", "^/x", "^/tank/"}[rng.IntN(3)])
			case r == 3:
				line = append(line, "--exc", pat())
			default:
				line = append(line, "--inc", pat())
			}
		}
		return line
	}
	ran, pathless, split := 0, 0, 0
	for n := 0; n < 20000; n++ {
		line := append([]string{"list"}, gen(0)...)
		p := parseArgs(line)
		if p.err != nil {
			continue
		}
		got, err := pick(p.steps, snaps, testNow)
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		ran++
		in := map[string]bool{}
		for _, s := range got {
			in[s.path] = true
		}
		if in[""] {
			pathless++
		}
		if in[where[1]] != in[where[2]] || in[where[2]] != in[where[3]] {
			split++
		}
		if in[""] && (!in[where[1]] || !in[where[2]] || !in[where[3]]) {
			t.Errorf("%q picks the snapshot without a path, but not wherever it's seen: %v", line[1:], in)
		}
	}
	// The generator has to make lines that pick it, and lines whose pick turns on the path.
	if ran < 2000 || pathless < 200 || split < 200 {
		t.Errorf("only %d lines ran, %d picked the snapshot without a path, and %d turned on its path", ran, pathless, split)
	}
}

// [dgmpr] 2 things with one name are told apart in the error, by path, or by source and bsnaps when there's no path.
func TestFoundNamesTellApart(t *testing.T) {
	snaps := []snapshot{
		{fsType: "btrfs", name: "@home@x", source: "@home"},
		{fsType: "btrfs", name: "@home@x", source: "@etc~opt", outside: true},
		{fsType: "btrfs", name: "@home@x", path: "/opt/bsnaps/@home/x", source: "@home"},
		{fsType: "btrfs", name: "@home@y", outside: true},
		{fsType: "btrfs", name: "@home@y", source: "@home"},
		{fsType: "zfs", name: "tank@a"},
	}
	sets := []dataset{{fsType: "btrfs", name: "@var", paths: []string{"/var"}}}
	for _, c := range []struct {
		sets  []dataset
		found []int
		want  string
	}{
		{nil, []int{0, 1}, "@home@x from @home and @home@x from @etc~opt outside bsnaps"},
		{nil, []int{2, 1}, "@home@x at /opt/bsnaps/@home/x and @home@x from @etc~opt outside bsnaps"},
		{nil, []int{3, 4}, "@home@y outside bsnaps and @home@y from @home"},
		{nil, []int{0, 5}, "@home@x and tank@a"},
		{sets, []int{5}, "@var and tank@a"},
		{[]dataset{{fsType: "zfs", name: "tank", paths: []string{"/tank"}}, {fsType: "btrfs", name: "tank"}}, nil, "tank (zfs) at /tank and tank (btrfs)"},
	} {
		if got := joinAnd(foundNames(c.sets, snaps, c.found)); got != c.want {
			t.Errorf("%v %v: got %q, want %q", c.sets, c.found, got, c.want)
		}
	}
}

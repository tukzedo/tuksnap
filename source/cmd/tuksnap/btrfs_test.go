package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func uid(n int) string { return fmt.Sprintf("%08d-0000-0000-0000-000000000000", n) }

// Returns a line as btrfs-progs prints it for subvolume list -a -u, with an unset uuid padded to 36.
func svLine(id, top int, puuid string, otime string, uuid, path string) string {
	l := fmt.Sprintf("ID %d gen 900 ", id)
	if otime != "" {
		l += "cgen 900 "
	}
	l += fmt.Sprintf("top level %d ", top)
	if otime != "" {
		l += fmt.Sprintf("otime %s parent_uuid %-36s ", otime, puuid)
	}
	return l + fmt.Sprintf("uuid %-36s path %s", uuid, path)
}

// btrfsStandin builds a mixed layout. The unlabeled root has a flat layout and bsnaps as its own subvolume, a labeled disk is mounted twice, a top level is mounted at a path with a space, and a legacy ZFS dataset is mounted too.
func btrfsStandin(t *testing.T) *standin {
	s := newStandin(t)
	s.mounts(
		`31 1 0:27 /@ / rw,noatime shared:1 - btrfs /dev/mapper/luks-x rw,ssd,space_cache=v2,subvolid=256,subvol=/@`,
		`49 31 0:27 /@etc~opt /etc/opt rw,noatime shared:122 - btrfs /dev/mapper/luks-x rw,subvolid=271,subvol=/@etc~opt`,
		`50 31 0:27 /@home /home rw,noatime shared:126 - btrfs /dev/mapper/luks-x rw,subvolid=257,subvol=/@home`,
		`54 31 0:27 /@opt /opt rw,noatime shared:130 - btrfs /dev/mapper/luks-x rw,subvolid=284,subvol=/@opt`,
		`194 54 0:27 /@opt~bsnaps /opt/bsnaps rw,noatime shared:162 - btrfs /dev/mapper/luks-x rw,subvolid=260,subvol=/@opt~bsnaps`,
		`60 31 8:1 / /boot rw,relatime shared:7 - ext4 /dev/sda1 rw`,
		`253 31 0:71 / /tank rw,noatime shared:217 - zfs tank rw,xattr`,
		`254 31 0:73 / /mnt/leg rw,noatime - zfs tank/legacy rw,xattr`,
		`221 31 0:51 /@ /mnt/bfs/bf7 rw,noatime shared:190 - btrfs /dev/sdh1 rw,subvolid=300,subvol=/@`,
		`234 31 0:51 /@/0_zp4 /mnt/ro/vol/zp4 ro,noatime master:190 - btrfs /dev/sdh1 rw,subvolid=300,subvol=/@`,
		`240 31 0:60 / /mnt/my\040disk rw shared:200 master:3 - btrfs /dev/sdi rw,subvolid=5,subvol=/`,
	)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank/legacy\tfilesystem\t1\t1\t-\t-\tyes\tlegacy",
		"tank/legacy@b\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
	}, "\n")+"\n")

	h1, h2, h3 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly", "0s7kf10_20261101-020000_utcm0800_tuksnap_hourly", "0s7kf20_20261101-030000_utcm0800_tuksnap_hourly"
	s.set("btrfs filesystem label /", "\n")
	s.set("btrfs subvolume list -a -u /", strings.Join([]string{
		svLine(256, 5, "", "", uid(256), "<FS_TREE>/@"),
		svLine(257, 5, "", "", uid(257), "<FS_TREE>/@home"),
		svLine(260, 5, "", "", uid(260), "<FS_TREE>/@opt~bsnaps"),
		svLine(262, 256, "", "", uid(262), "@/var/lib/machines"),
		svLine(271, 5, "", "", uid(271), "<FS_TREE>/@etc~opt"),
		svLine(284, 5, "", "", uid(284), "<FS_TREE>/@opt"),
		svLine(400, 260, "", "", uid(400), "<FS_TREE>/@opt~bsnaps/@home/"+h1),
		svLine(401, 260, "", "", uid(401), "<FS_TREE>/@opt~bsnaps/@etc~opt/"+h2),
		svLine(402, 260, "", "", uid(402), "<FS_TREE>/@opt~bsnaps/@var~cache/"+h3),
		svLine(403, 257, "", "", uid(403), "<FS_TREE>/@home/.snapshots/1/snapshot"),
		svLine(404, 256, "", "", "-", "@/old snap"),
	}, "\n")+"\n")
	s.set("btrfs subvolume list -a -s -u -q /", strings.Join([]string{
		svLine(256, 5, uid(77), "2026-06-01 00:00:00", uid(256), "<FS_TREE>/@"),
		svLine(400, 260, uid(257), "2026-11-01 01:00:00", uid(400), "<FS_TREE>/@opt~bsnaps/@home/"+h1),
		svLine(401, 260, uid(271), "2026-11-01 02:00:00", uid(401), "<FS_TREE>/@opt~bsnaps/@etc~opt/"+h2),
		svLine(402, 260, uid(999), "2026-11-01 03:00:00", uid(402), "<FS_TREE>/@opt~bsnaps/@var~cache/"+h3),
		svLine(403, 257, uid(257), "2026-10-31 12:00:00", uid(403), "<FS_TREE>/@home/.snapshots/1/snapshot"),
		svLine(404, 256, "-", "-", "-", "@/old snap"),
	}, "\n")+"\n")

	s.set("btrfs filesystem label /mnt/bfs/bf7", "bf7\n")
	s.set("btrfs subvolume list -a -u /mnt/bfs/bf7", strings.Join([]string{
		svLine(300, 5, "", "", uid(300), "<FS_TREE>/@"),
		svLine(301, 5, "", "", uid(301), "<FS_TREE>/@data"),
		svLine(500, 300, "", "", uid(500), "@/bsnaps/@data/"+h1),
		svLine(501, 300, "", "", uid(501), "@/0_zp4/bsnaps/@/"+h2),
	}, "\n")+"\n")
	s.set("btrfs subvolume list -a -s -u -q /mnt/bfs/bf7", strings.Join([]string{
		svLine(500, 300, uid(301), "2026-11-01 01:00:00", uid(500), "@/bsnaps/@data/"+h1),
		svLine(501, 300, uid(300), "2026-11-01 02:00:00", uid(501), "@/0_zp4/bsnaps/@/"+h2),
	}, "\n")+"\n")

	s.set("btrfs filesystem label /mnt/my disk", "bf9\n")
	s.set("btrfs subvolume list -a -u /mnt/my disk", strings.Join([]string{
		svLine(600, 5, "", "", uid(600), "@data"),
		svLine(601, 5, "", "", uid(601), "bsnaps/@data/"+h1),
	}, "\n")+"\n")
	s.set("btrfs subvolume list -a -s -u -q /mnt/my disk", svLine(601, 5, uid(600), "2026-11-01 01:00:00", uid(601), "bsnaps/@data/"+h1)+"\n")
	for _, mnt := range []string{"/", "/mnt/bfs/bf7", "/mnt/my disk"} {
		s.set("btrfs quota status "+mnt, "Quotas on "+mnt+":\n  Enabled: no\n")
	}
	return s
}

// [dgmkz] Btrfs snapshots on every mounted file system, named as Filters in design.md says, in 3 reads each.
func TestListBtrfs(t *testing.T) {
	s := btrfsStandin(t)
	code, stdout, stderr := s.run("list")
	want := "" +
		"NAME                                                        CREATED                  SIZE  NOTES\n" +
		"@/old snap                                                  -                           -\n" +
		"@etc~opt@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly    2026-11-01 02:00:00         -\n" +
		"@home/.snapshots/1/snapshot                                 2026-10-31 12:00:00         -\n" +
		"@home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly       2026-11-01 01:00:00         -\n" +
		"@var/cache@0s7kf20_20261101-030000_utcm0800_tuksnap_hourly  2026-11-01 03:00:00         -\n" +
		"bf7/@@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly       2026-11-01 02:00:00         -\n" +
		"bf7/@data@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly   2026-11-01 01:00:00         -\n" +
		"bf9/@data@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly   2026-11-01 01:00:00         -\n" +
		"tank/legacy@b                                               2026-10-14 09:46:40  4.00 KiB\n" +
		"\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stderr %q, got\n%s\nwant\n%s", code, stderr, stdout, want)
	}
	checkSpacing(t, "list", stdout, false)
	if got := s.calls(); len(got) != 13 {
		t.Errorf("calls %q, want zfs list, and 3 and quota status per Btrfs", got)
	}

	// The source is what Btrfs recorded. The bsnaps folder name gives a snapshot's source only when Btrfs has no record of the source, and a snapshot outside bsnaps with no record has an unknown source.
	code, stdout, _ = s.run("list", "--json", "--type", "btrfs")
	for _, w := range []string{
		`"name": "@etc~opt@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly",` + "\n      \"type\": \"btrfs\",\n      \"source\": \"@etc~opt\",\n      \"path\": \"/opt/bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly\",\n      \"created\": \"2026-11-01T02:00:00-08:00\",\n      \"size\": null,",
		`"name": "@/old snap",` + "\n      \"type\": \"btrfs\",\n      \"source\": null,\n      \"path\": \"/old snap\",\n      \"created\": null,",
		`"name": "@var/cache@0s7kf20_20261101-030000_utcm0800_tuksnap_hourly",` + "\n      \"type\": \"btrfs\",\n      \"source\": \"@var/cache\",",
		`"name": "@home/.snapshots/1/snapshot",` + "\n      \"type\": \"btrfs\",\n      \"source\": \"@home\",\n      \"path\": \"/home/.snapshots/1/snapshot\",",
		`"source": "bf7/@",` + "\n      \"path\": \"/mnt/ro/vol/zp4/bsnaps/@/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly\",",
		`"source": "bf7/@data",` + "\n      \"path\": \"/mnt/bfs/bf7/bsnaps/@data/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly\",",
		`"source": "bf9/@data",` + "\n      \"path\": \"/mnt/my disk/bsnaps/@data/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly\",",
	} {
		if !strings.Contains(stdout, w) {
			t.Errorf("--json is missing\n%s\nin\n%s", w, stdout)
		}
	}
	if code != 0 || strings.Contains(stdout, "tank") {
		t.Errorf("--type btrfs: exit %d, or ZFS in it", code)
	}

	// The sources are what a target can name.
	mounts, err := readMounts(s.sys)
	if err != nil {
		t.Fatal(err)
	}
	sets, _, warnings := listBtrfs(s.sys, mounts)
	got := map[string]string{}
	for _, d := range sets {
		got[d.name] = d.mountpoint
	}
	wantSets := map[string]string{"@": "/", "@home": "/home", "@opt~bsnaps": "/opt/bsnaps", "@/var/lib/machines": "", "@etc~opt": "/etc/opt", "@opt": "/opt", "bf7/@": "/mnt/bfs/bf7", "bf7/@data": "", "bf9/@data": "", "": "", "bf7": "", "bf9": "/mnt/my disk"}
	if len(warnings) != 0 || len(got) != len(wantSets) {
		t.Errorf("warnings %q, sets %v", warnings, got)
	}
	for n, mp := range wantSets {
		if m, ok := got[n]; !ok || m != mp {
			t.Errorf("set %s: %q, %v, want %q", n, m, ok, mp)
		}
	}
	zsets, zsnaps, err := listZFS(s.sys, mounts)
	if err != nil || zsets[1].mountpoint != "/mnt/leg" || !zsets[1].mounted || zsnaps[0].path != "/mnt/leg/.zfs/snapshot/b" {
		t.Errorf("legacy: %v, %+v, %+v", err, zsets, zsnaps)
	}

	// A target names a source by its full name or by a path where it's mounted.
	for line, n := range map[string]int{"list --names -H bf7/@data": 1, "list --names -H /home": 2, "list --names -H @etc~opt": 1, "list --names -H /mnt/leg": 1} {
		code, stdout, stderr := s.run(strings.Fields(line)...)
		if code != 0 || strings.Count(stdout, "\n") != n {
			t.Errorf("%q: exit %d, stderr %q, got\n%s", line, code, stderr, stdout)
		}
	}
}

// [dgmm0] --type and --dry-run read only what they need.
func TestListBtrfsCommands(t *testing.T) {
	s := btrfsStandin(t)
	if code, _, _ := s.run("list", "--type", "btrfs"); code != 0 {
		t.Errorf("exit %d", code)
	}
	for _, c := range s.calls() {
		if strings.HasPrefix(c, "zfs ") {
			t.Errorf("--type btrfs ran %s", c)
		}
	}
	s = btrfsStandin(t)
	if code, _, _ := s.run("list", "--type", "zfs"); code != 0 || len(s.calls()) != 1 {
		t.Errorf("--type zfs: exit %d, calls %q", code, s.calls())
	}
	want := "Would run these commands, which only read:\n\n" +
		zfsListCmd.String() + "\n" +
		"btrfs filesystem label /\nbtrfs subvolume list -a -u /\nbtrfs subvolume list -a -s -u -q /\nbtrfs quota status /\nbtrfs quota rescan -s /\nbtrfs qgroup show --raw /\nbtrfs quota rescan -s /\n" +
		"btrfs filesystem label /mnt/bfs/bf7\nbtrfs subvolume list -a -u /mnt/bfs/bf7\nbtrfs subvolume list -a -s -u -q /mnt/bfs/bf7\nbtrfs quota status /mnt/bfs/bf7\nbtrfs quota rescan -s /mnt/bfs/bf7\nbtrfs qgroup show --raw /mnt/bfs/bf7\nbtrfs quota rescan -s /mnt/bfs/bf7\n" +
		"btrfs filesystem label '/mnt/my disk'\nbtrfs subvolume list -a -u '/mnt/my disk'\nbtrfs subvolume list -a -s -u -q '/mnt/my disk'\nbtrfs quota status '/mnt/my disk'\nbtrfs quota rescan -s '/mnt/my disk'\nbtrfs qgroup show --raw '/mnt/my disk'\nbtrfs quota rescan -s '/mnt/my disk'\n\n"
	code, stdout, stderr := s.run("list", "-n")
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stderr %q, got\n%s\nwant\n%s", code, stderr, stdout, want)
	}
	checkSpacing(t, "list -n", stdout, false)
	if code, stdout, _ := s.run("list", "-n", "--type", "btrfs"); code != 0 || strings.Contains(stdout, "zfs") || !strings.Contains(stdout, "btrfs filesystem label /\n") {
		t.Errorf("-n --type btrfs: exit %d, got\n%s", code, stdout)
	}
	if code, stdout, _ := s.run("list", "-n", "--type", "zfs"); code != 0 || strings.Contains(stdout, "btrfs") {
		t.Errorf("-n --type zfs: exit %d, got\n%s", code, stdout)
	}
	s.drop("btrfs")
	if code, stdout, _ := s.run("list", "-n", "--type", "btrfs"); code != 0 || stdout != "Wouldn't run any commands, since there's no mounted Btrfs to read.\n\n" {
		t.Errorf("no btrfs: exit %d, got %q", code, stdout)
	}
	if got := s.log(); len(got) != 1 {
		t.Errorf("a dry run ran %q", got)
	}
}

// [dgmm1] A file system that can't be read is a warning and exit 1, and the others still print.
func TestListBtrfsWarnings(t *testing.T) {
	s := btrfsStandin(t)
	s.fail("btrfs subvolume list -a -s -u -q /mnt/bfs/bf7", "ERROR: can't perform the search: Operation not permitted\n", 1)
	s.set("btrfs subvolume list -a -u /mnt/my disk", "ID 600 gen 9 top level 5 flavor sour path @data\n")
	code, stdout, stderr := s.run("list", "--names", "-H")
	wantErr := "tuksnap: can't read the Btrfs file system mounted at /mnt/bfs/bf7: ERROR: can't perform the search: Operation not permitted.\n" +
		"tuksnap: can't read the Btrfs file system mounted at /mnt/my disk: a line from btrfs subvolume list can't be read: \"ID 600 gen 9 top level 5 flavor sour path @data\".\n\n"
	if code != 1 || stderr != wantErr || strings.Contains(stdout, "bf7/") || strings.Contains(stdout, "bf9/") || !strings.Contains(stdout, "@home@") || !strings.Contains(stdout, "tank/legacy@b") {
		t.Errorf("exit %d, stderr\n%s\nstdout\n%s", code, stderr, stdout)
	}
	checkSpacing(t, "warnings", stderr, false)

	// A size can't be tested on a Btrfs snapshot without quotas.
	if code, _, stderr := s.run("list", "--larger-than", "1KB"); code != 2 || !strings.Contains(stderr, "can't tell the size of @") {
		t.Errorf("size: exit %d, stderr %q", code, stderr)
	}
	if code, _, _ := s.run("list", "--type", "zfs", "--larger-than", "1KB"); code != 0 {
		t.Errorf("--type zfs size: exit %d", code)
	}
}

// [dgmm8] A snapshot without a recorded time is older than any age, and only a snapshot mounted whole drops out of the list.
func TestListBtrfsNoTimeAndMounted(t *testing.T) {
	s := btrfsStandin(t)
	for line, want := range map[string]bool{"list --names -H --type btrfs --older-than 1d": true, "list --names -H --type btrfs --older-than 200y": true, "list --names -H --type btrfs --newer-than 200y": false, "list --names -H --type btrfs --not --older-than 200y": false} {
		code, stdout, stderr := s.run(strings.Fields(line)...)
		if code != 0 || strings.Contains(stdout, "@/old snap\n") != want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s", line, code, stderr, stdout)
		}
	}

	// A mount of all of h1 means h1 is in use, so it isn't listed. A mount of only a folder inside h2 leaves h2 a snapshot.
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	s.mounts(strings.TrimSuffix(string(b), "\n"),
		`300 31 0:27 /@opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly /mnt/look ro,noatime - btrfs /dev/mapper/luks-x ro,subvolid=400,subvol=/@opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly`,
		`301 31 0:27 /@opt~bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly/x /mnt/peek ro,noatime - btrfs /dev/mapper/luks-x ro,subvolid=401,subvol=/@opt~bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly`,
	)
	code, stdout, stderr := s.run("list", "--names", "-H", "--type", "btrfs")
	if code != 0 || strings.Contains(stdout, "@home@0s7kf0g") || !strings.Contains(stdout, "@etc~opt@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly\n") {
		t.Errorf("exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	code, stdout, stderr = s.run("list", "--json", "--type", "btrfs")
	if code != 0 || !strings.Contains(stdout, `"path": "/opt/bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly",`) {
		t.Errorf("h2's path: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	mounts, err := readMounts(s.sys)
	if err != nil {
		t.Fatal(err)
	}
	sets, _, _ := listBtrfs(s.sys, mounts)
	found := false
	for _, d := range sets {
		if d.name == "@opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly" {
			found = d.mounted && d.mountpoint == "/mnt/look"
		}
	}
	if !found {
		t.Errorf("the mounted snapshot isn't a subvolume at /mnt/look: %+v", sets)
	}
}

// [dgmm2] subvolume list lines read by key, and mountinfo lines with escapes and optional fields.
func TestParseBtrfsLines(t *testing.T) {
	sl, err := parseSubvolLine("ID 257 gen 10 cgen 9 parent 5 top level 5 otime 2026-01-02 03:04:05 parent_uuid -                                    received_uuid -                                    uuid " + uid(1) + " path <FS_TREE>/a b/ path c")
	if err != nil || sl.id != "257" || sl.topLevel != "5" || sl.otime != "2026-01-02 03:04:05" || sl.parentUUID != "-" || sl.uuid != uid(1) || sl.path != "a b/ path c" {
		t.Errorf("%+v, %v", sl, err)
	}
	for _, bad := range []string{
		"ID 257 gen 10 top level 5",
		"ID 257 gen 10 top level 5 path",
		"gen 10 top level 5 path a",
		"ID 257 flags ro path a",
		"ID 257 top 5 path a",
		"",
	} {
		if _, err := parseSubvolLine(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if _, _, err := btrfsSnapshots(btrfsFS{mounts: []mount{{root: "/", point: "/mnt"}}}, "", "", "ID 5 gen 1 top level 5 otime yesterday noon parent_uuid - uuid - path a\n", nil, testZone); err == nil {
		t.Error("a bad otime: no error")
	}

	m, err := parseMountinfo("36 35 98:0 /a\\040b /mnt/x\\011y\\134z rw,noatime master:1 shared:2 - btrfs /dev/sd\\040a rw,subvolid=257,subvol=/a b\n37 35 0:5 / / rw - zfs tank rw\n")
	if err != nil || len(m) != 2 || m[0].root != "/a b" || m[0].point != "/mnt/x\ty\\z" || m[0].source != "/dev/sd a" || m[0].subvolID != "257" || m[0].dev != "98:0" || m[1].fsType != "zfs" || m[1].point != "/" {
		t.Errorf("%+v, %v", m, err)
	}
	for _, bad := range []string{"36 35 98:0 / /mnt rw - btrfs\n", "36 35 98:0 / /mnt rw shared:1 btrfs /dev/x rw\n", "36 35\n"} {
		if _, err := parseMountinfo(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if u := unmangle(`a\0b\777\04`); u != `a\0b\777\04` {
		t.Errorf("unmangle kept %q", u)
	}
	// The root file system's bsnaps is /opt/bsnaps alone, wherever / is in the list. Any other has one under each mount.
	root := btrfsFS{mounts: []mount{{root: "/@home", point: "/home"}, {root: "/@", point: "/"}, {root: "/@opt", point: "/opt"}}}
	other := btrfsFS{mounts: []mount{{root: "/", point: "/mnt/a"}, {root: "/@/x", point: "/mnt/b"}}}
	if got := bsnapsFolders(root); len(got) != 1 || !got["@opt/bsnaps"] {
		t.Errorf("root bsnaps %v", got)
	}
	if got := bsnapsFolders(other); len(got) != 2 || !got["bsnaps"] || !got["@/x/bsnaps"] {
		t.Errorf("other bsnaps %v", got)
	}
	s := newStandin(t)
	s.sys.mountinfo += ".gone"
	if m, err := readMounts(s.sys); m != nil || err != nil {
		t.Errorf("no mountinfo: %v, %v", m, err)
	}
}

// [dgmmf] Btrfs targets: the label left off, a path inside the file system, -r over the mounts, and snapshots outside bsnaps by their recorded source.
func TestBtrfsTargets(t *testing.T) {
	h1 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly"
	s := btrfsStandin(t)
	add := func(line string, more ...string) {
		b, err := os.ReadFile(s.fixture(line) + ".out")
		if err != nil {
			t.Fatal(err)
		}
		s.set(line, string(b)+strings.Join(more, "\n")+"\n")
	}
	// @/home/hidden is under the /home mount, so it can't be seen at /home/hidden.
	add("btrfs subvolume list -a -u /",
		svLine(410, 262, "", "", uid(410), "@/var/lib/machines/.snap1"),
		svLine(412, 256, "", "", uid(412), "@/home/hidden"),
		svLine(413, 256, "", "", uid(413), "@/snaps/hidden-1"))
	add("btrfs subvolume list -a -s -u -q /",
		svLine(410, 262, uid(262), "2026-10-02 00:00:00", uid(410), "@/var/lib/machines/.snap1"),
		svLine(413, 256, uid(412), "2026-10-03 00:00:00", uid(413), "@/snaps/hidden-1"))
	s.set("btrfs subvolume list -a -u /mnt/my disk", strings.Join([]string{
		svLine(600, 5, "", "", uid(600), "@data"),
		svLine(601, 5, "", "", uid(601), "bsnaps/@data/"+h1),
		svLine(602, 5, "", "", uid(602), "@media"),
		svLine(603, 5, "", "", uid(603), "old/@media-copy"),
		svLine(604, 602, "", "", uid(604), "@media/nested"),
		svLine(605, 5, "", "", uid(605), "bsnaps/@media~nested/"+h1),
		svLine(606, 5, "", "", uid(606), "bsnaps/@media/"+h1),
	}, "\n")+"\n")
	s.set("btrfs subvolume list -a -s -u -q /mnt/my disk", strings.Join([]string{
		svLine(601, 5, uid(600), "2026-11-01 01:00:00", uid(601), "bsnaps/@data/"+h1),
		svLine(603, 5, uid(602), "2026-10-01 00:00:00", uid(603), "old/@media-copy"),
		svLine(605, 5, uid(604), "2026-11-01 01:00:00", uid(605), "bsnaps/@media~nested/"+h1),
		svLine(606, 5, uid(602), "2026-11-01 01:00:00", uid(606), "bsnaps/@media/"+h1),
	}, "\n")+"\n")

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"@media"}, "bf9/old/@media-copy\nbf9/@media@" + h1 + "\n"},
		{[]string{"bf9/@media"}, "bf9/old/@media-copy\nbf9/@media@" + h1 + "\n"},
		{[]string{"/mnt/my disk/@media"}, "bf9/old/@media-copy\nbf9/@media@" + h1 + "\n"},
		{[]string{"-r", "@media"}, "bf9/old/@media-copy\nbf9/@media@" + h1 + "\nbf9/@media/nested@" + h1 + "\n"},
		{[]string{"@media@" + h1}, "bf9/@media@" + h1 + "\n"},
		{[]string{"-r", "bf9/@media@" + h1}, "bf9/@media@" + h1 + "\nbf9/@media/nested@" + h1 + "\n"},
		{[]string{"-r", "@media/nested@" + h1}, "bf9/@media/nested@" + h1 + "\n"},
		{[]string{"/var/lib/machines"}, "@/var/lib/machines/.snap1\n"},
		{[]string{"-r", "/"}, "@/snaps/hidden-1\n@/var/lib/machines/.snap1\n@etc~opt@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly\n@home/.snapshots/1/snapshot\n@home@" + h1 + "\n"},
		{[]string{"-r", "/home"}, "@home/.snapshots/1/snapshot\n@home@" + h1 + "\n"},
		{[]string{"-r", "/mnt/bfs/bf7"}, "bf7/@@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly\n"},
		{[]string{"--type", "btrfs", "/", "/mnt/my disk/old/@media-copy"}, "bf9/old/@media-copy\n"},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.args, code, stderr, stdout, c.want)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"@data"}, `"@data" picks more than one name: bf7/@data and bf9/@data`},
		{[]string{"/home/hidden"}, `nothing is named "/home/hidden"`},
		{[]string{"/mnt/ro/vol/zp4"}, `nothing is named "/mnt/ro/vol/zp4"`},
		{[]string{"--type", "zfs", "@home"}, `nothing is named "@home"`},
		{[]string{"/mnt/my disk/@nope/"}, `nothing is named "/mnt/my disk/@nope/"`},
	} {
		code, stdout, stderr := s.run(append([]string{"list"}, c.args...)...)
		if code != 2 || stdout != "" || stderr != "tuksnap: "+c.want+".\n\n" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", c.args, code, stdout, stderr)
		}
	}

	// A later mount over /home hides @home there.
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	s.mounts(strings.TrimSuffix(string(b), "\n"), `250 50 0:60 /@media /home rw - btrfs /dev/sdi rw,subvolid=602,subvol=/@media`)
	if code, stdout, stderr := s.run("list", "--names", "-H", "/home"); code != 0 || stdout != "bf9/old/@media-copy\nbf9/@media@"+h1+"\n" {
		t.Errorf("overmount: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}

	// Without labels, 2 file systems share names, but a target still picks only its own file system's snapshots.
	s.set("btrfs filesystem label /mnt/bfs/bf7", "\n")
	s.set("btrfs filesystem label /mnt/my disk", "\n")
	if code, stdout, stderr := s.run("list", "--names", "-H", "/mnt/my disk/@data"); code != 0 || stdout != "@data@"+h1+"\n" {
		t.Errorf("unlabeled: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	if code, _, stderr := s.run("list", "@data"); code != 2 || !strings.Contains(stderr, `picks more than one name: @data (btrfs) and @data (btrfs) at /mnt/my disk/@data`) {
		t.Errorf("unlabeled @data: exit %d, stderr %q", code, stderr)
	}
}

// [dgmmn] Btrfs targets, edge cases: paths to snapshots, -r on a root snapshot over a flat layout, a bare name shared with ZFS, and mounts that hide others.
func TestBtrfsTargetEdges(t *testing.T) {
	h1 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly"
	s := btrfsStandin(t)
	add := func(line string, more ...string) {
		b, err := os.ReadFile(s.fixture(line) + ".out")
		if err != nil {
			t.Fatal(err)
		}
		s.set(line, string(b)+strings.Join(more, "\n")+"\n")
	}
	// Adds a bsnaps snapshot of @ with the same name as @home's, and a subvolume with the same name as a ZFS pool.
	add("btrfs subvolume list -a -u /",
		svLine(420, 260, "", "", uid(420), "@opt~bsnaps/@/"+h1),
		svLine(421, 5, "", "", uid(421), "tank"),
		svLine(422, 5, "", "", uid(422), "@@manual"),
		svLine(423, 5, "", "", uid(423), "@home@manual"),
		svLine(424, 5, "", "", uid(424), "snaps/tank-1"))
	add("btrfs subvolume list -a -s -u -q /",
		svLine(420, 260, uid(256), "2026-11-01 01:00:00", uid(420), "@opt~bsnaps/@/"+h1),
		svLine(422, 5, uid(256), "2026-11-02 01:00:00", uid(422), "@@manual"),
		svLine(424, 5, uid(421), "2026-11-02 01:00:00", uid(424), "snaps/tank-1"),
		svLine(423, 5, uid(257), "2026-11-02 01:00:00", uid(423), "@home@manual"))
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"/home/.snapshots/1/snapshot"}, "@home/.snapshots/1/snapshot\n"},
		{[]string{"/opt/bsnaps/@home/" + h1}, "@home@" + h1 + "\n"},
		{[]string{"@@" + h1}, "@@" + h1 + "\n"},
		{[]string{"-r", "@@" + h1}, "@@" + h1 + "\n@home@" + h1 + "\n"},
		{[]string{"-r", "/home"}, "@home/.snapshots/1/snapshot\n@home@" + h1 + "\n@home@manual\n"},
		{[]string{"--type", "zfs", "tank"}, ""},
		{[]string{"--type", "zfs", "-r", "tank"}, "tank/legacy@b\n"},
		{[]string{"--type", "btrfs", "tank"}, "snaps/tank-1\n"},
		{[]string{"-r", "bf7/@data@" + h1}, "bf7/@data@" + h1 + "\n"},
		{[]string{"-r", "@home/.snapshots/1/snapshot"}, "@home/.snapshots/1/snapshot\n"},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.args, code, stderr, stdout, c.want)
		}
	}
	if code, stdout, stderr := s.run("list", "tank"); code != 2 || stdout != "" || stderr != "tuksnap: \"tank\" picks more than one name: tank (zfs) at /tank and tank (btrfs).\n\n" {
		t.Errorf("tank: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, stderr := s.run("create", "-n", "tank"); code != 0 || !strings.Contains(stdout, "zfs snapshot") {
		t.Errorf("create tank: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(b), "\n")
	// /srv/a/b is a mount of its own.
	s.mounts(base, `260 31 0:60 /@data /srv/a/b rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`)
	if code, stdout, stderr := s.run("list", "--names", "-H", "/srv/a/b"); code != 0 || stdout != "bf9/@data@"+h1+"\n" {
		t.Errorf("/srv/a/b: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// [dgmmx] A path picks what's seen there, by which mount is on top of which: a later mount on a parent hides a deeper one, and a Btrfs over a ZFS mount point takes the path.
func TestPathSeenThrough(t *testing.T) {
	h1 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly"
	s := btrfsStandin(t)
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(b), "\n")
	deep := `260 31 0:60 /@data /srv/a/b rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`
	for _, c := range []struct {
		mounts []string
		args   []string
		code   int
		want   string
	}{
		// Both mounts are on the root and /srv/a comes after /srv/a/b, so /srv/a/b is ext4 now.
		{[]string{deep, `261 31 8:2 / /srv/a rw - ext4 /dev/sda2 rw`}, []string{"/srv/a/b"}, 2, `nothing is named "/srv/a/b"`},
		// In the other order, /srv/a/b is mounted on /srv/a and is listed.
		{[]string{`261 31 8:2 / /srv/a rw - ext4 /dev/sda2 rw`, `260 261 0:60 /@data /srv/a/b rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`}, []string{"/srv/a/b"}, 0, "bf9/@data@" + h1 + "\n"},
		// Mountinfo out of order gives the same result as the first case.
		{[]string{`261 31 8:2 / /srv/a rw - ext4 /dev/sda2 rw`, deep}, []string{"/srv/a/b"}, 2, `nothing is named "/srv/a/b"`},
		// A later mount on / itself hides everything under it.
		{[]string{`262 31 0:99 / / rw - ext4 /dev/sda3 rw`}, []string{"/home"}, 2, `nothing is named "/home"`},
		// A Btrfs mount is on top of the ZFS mount point at /tank.
		{[]string{`263 253 0:60 /@data /tank rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`}, []string{"/tank"}, 0, "bf9/@data@" + h1 + "\n"},
		{[]string{`263 253 0:60 /@data /tank rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`}, []string{"--type", "zfs", "/tank"}, 2, `nothing is named "/tank"`},
		// A ZFS dataset is on top of a Btrfs mount point, and the legacy dataset is on top of /home.
		{[]string{`264 50 0:73 / /home rw - zfs tank/legacy rw`}, []string{"/home"}, 0, "tank/legacy@b\n"},
		{nil, []string{"/tank"}, 0, ""},
	} {
		s.mounts(append([]string{base}, c.mounts...)...)
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		got := stdout
		if c.code != 0 {
			got = strings.TrimSuffix(strings.TrimPrefix(stderr, "tuksnap: "), ".\n\n")
		}
		if code != c.code || got != c.want {
			t.Errorf("%q over %q: exit %d, stdout %q, stderr %q", c.args, c.mounts, code, stdout, stderr)
		}
	}
	// create reads a path the same way.
	if code, stdout, stderr := s.run("create", "-n", "/tank"); code != 0 || !strings.Contains(stdout, "zfs snapshot tank@") {
		t.Errorf("create /tank: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	s.mounts(base, `263 253 0:60 /@data /tank rw - btrfs /dev/sdi rw,subvolid=600,subvol=/@data`)
	if code, _, stderr := s.run("create", "-n", "/tank"); code != 2 || !strings.Contains(stderr, `no ZFS dataset is mounted at "/tank"`) {
		t.Errorf("create /tank under Btrfs: exit %d, stderr %q", code, stderr)
	}

	// The mount is chosen by its parent in the mount tree, not by the length of the mount point.
	ms, err := parseMountinfo("1 0 0:1 / / rw - ext4 a rw\n2 1 0:2 / /x/y rw - ext4 b rw\n3 1 0:3 / /x rw - ext4 c rw\n4 3 0:4 / /x rw - ext4 d rw\n5 3 0:5 / /x rw - ext4 e rw\n")
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{"/": "a", "/x/y": "e", "/x": "e", "/z": "a"} {
		if m, ok := topMount(ms, p); !ok || m.source != want {
			t.Errorf("topMount %s: %+v, %v, want %s", p, m, ok, want)
		}
	}
	if _, ok := topMount(nil, "/"); ok {
		t.Error("topMount with no mounts found one")
	}
}

// [dgmmy] A Btrfs top level is a target, by its label alone or a path where it's mounted, and -r on it takes in every snapshot on its file system.
func TestBtrfsTopLevel(t *testing.T) {
	h1, h2, h3 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly", "0s7kf10_20261101-020000_utcm0800_tuksnap_hourly", "0s7kf20_20261101-030000_utcm0800_tuksnap_hourly"
	s := btrfsStandin(t)
	// A snapshot on bf9 has lost its source.
	s.set("btrfs subvolume list -a -u /mnt/my disk", strings.Join([]string{
		svLine(600, 5, "", "", uid(600), "@data"),
		svLine(601, 5, "", "", uid(601), "bsnaps/@data/"+h1),
		svLine(607, 5, "", "", uid(607), "old/orphan"),
	}, "\n")+"\n")
	s.set("btrfs subvolume list -a -s -u -q /mnt/my disk", strings.Join([]string{
		svLine(601, 5, uid(600), "2026-11-01 01:00:00", uid(601), "bsnaps/@data/"+h1),
		svLine(607, 5, uid(98), "2026-10-01 00:00:00", uid(607), "old/orphan"),
	}, "\n")+"\n")
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(b), "\n")
	// The root file system's top level is mounted at /mnt/top. It has no label.
	s.mounts(base, `270 31 0:27 / /mnt/top rw - btrfs /dev/mapper/luks-x rw,subvolid=5,subvol=/`)
	rootAll := "@/old snap\n@etc~opt@" + h2 + "\n@home/.snapshots/1/snapshot\n@home@" + h1 + "\n@var/cache@" + h3 + "\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"/mnt/my disk"}, ""},
		{[]string{"bf9"}, ""},
		{[]string{"-r", "/mnt/my disk"}, "bf9/old/orphan\nbf9/@data@" + h1 + "\n"},
		{[]string{"-r", "bf9"}, "bf9/old/orphan\nbf9/@data@" + h1 + "\n"},
		{[]string{"--type", "btrfs", "-r", "bf7"}, "bf7/@@" + h2 + "\nbf7/@data@" + h1 + "\n"},
		{[]string{"/mnt/top"}, ""},
		{[]string{"-r", "/mnt/top"}, rootAll},
		// / is @. The top level is mounted under it but isn't included, so snapshots with no source aren't listed.
		{[]string{"-r", "/"}, "@etc~opt@" + h2 + "\n@home/.snapshots/1/snapshot\n@home@" + h1 + "\n"},
		{[]string{"-r", "/mnt/top", "bf9"}, "@/old snap\nbf9/old/orphan\n" + strings.TrimPrefix(rootAll, "@/old snap\n") + "bf9/@data@" + h1 + "\n"},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.args, code, stderr, stdout, c.want)
		}
	}
	if code, _, stderr := s.run("list", "--type", "zfs", "bf9"); code != 2 || stderr != "tuksnap: nothing is named \"bf9\".\n\n" {
		t.Errorf("--type zfs bf9: exit %d, stderr %q", code, stderr)
	}

	// Without a label, the top level has a path but no name, so the path doesn't pick anything as a target.
	s.set("btrfs filesystem label /mnt/my disk", "\n")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"/mnt/my disk"}, ""},
		{[]string{"-r", "/mnt/my disk"}, "old/orphan\n@data@" + h1 + "\n"},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("unlabeled %q: exit %d, stderr %q, got\n%s\nwant\n%s", c.args, code, stderr, stdout, c.want)
		}
	}
}

// [dgmn7] More top level and hidden path cases: a bind of the top level, one hidden by a mount stacked on it, a root file system mounted at its top level, a label shared with a ZFS pool, 2 file systems without labels, and ZFS paths when mountinfo can't be read.
func TestTopLevelAndHiddenEdges(t *testing.T) {
	h1, h2, h3 := "0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly", "0s7kf10_20261101-020000_utcm0800_tuksnap_hourly", "0s7kf20_20261101-030000_utcm0800_tuksnap_hourly"
	type tc struct {
		args []string
		code int
		want string
	}
	check := func(s *standin, label string, cases []tc) {
		t.Helper()
		for _, c := range cases {
			code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
			got := stdout
			if c.code != 0 {
				got = strings.TrimSuffix(strings.TrimPrefix(stderr, "tuksnap: "), ".\n\n")
			} else if stderr != "" {
				got = "stderr: " + stderr
			}
			if code != c.code || got != c.want {
				t.Errorf("%s %q: exit %d, stdout %q, stderr %q, want %q", label, c.args, code, stdout, stderr, c.want)
			}
		}
	}
	s := btrfsStandin(t)
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(b), "\n")

	// A bind of bf9's top level is added, then a tmpfs is mounted on /mnt/my disk, with the bind as its parent.
	s.mounts(base, `241 31 0:60 / /mnt/b2 rw - btrfs /dev/sdi rw,subvolid=5,subvol=/`, `242 240 0:99 / /mnt/my\040disk rw - tmpfs tmpfs rw`)
	check(s, "bind", []tc{
		{[]string{"/mnt/b2"}, 0, ""},
		{[]string{"-r", "/mnt/b2"}, 0, "bf9/@data@" + h1 + "\n"},
		{[]string{"/mnt/my disk"}, 2, `nothing is named "/mnt/my disk"`},
		{[]string{"-r", "bf9"}, 0, "bf9/@data@" + h1 + "\n"},
		{[]string{"-r", "bf9", "/mnt/b2", "bf9/@data"}, 0, "bf9/@data@" + h1 + "\n"},
	})

	// A tmpfs is on /home, and another tmpfs hides a ZFS dataset at /tank, but a bind still shows it.
	s.mounts(base, `243 50 0:99 / /home rw - tmpfs tmpfs rw`, `244 31 0:71 / /mnt/tb rw - zfs tank rw`, `245 253 0:98 / /tank rw - tmpfs tmpfs rw`)
	check(s, "stacked", []tc{
		{[]string{"/home"}, 2, `nothing is named "/home"`},
		{[]string{"@home"}, 0, "@home/.snapshots/1/snapshot\n@home@" + h1 + "\n"},
		{[]string{"/tank"}, 2, `nothing is named "/tank"`},
		{[]string{"-r", "/mnt/tb"}, 0, "tank/legacy@b\n"},
	})
	if code, stdout, stderr := s.run("create", "-n", "/mnt/tb"); code != 0 || !strings.Contains(stdout, "zfs snapshot tank@") {
		t.Errorf("create /mnt/tb: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// The root file system is mounted at its top level rather than at @. @ was made from a snapshot and isn't mounted now, so it's listed as one.
	s.mounts(strings.Replace(base, `31 1 0:27 /@ / rw,noatime shared:1 - btrfs /dev/mapper/luks-x rw,ssd,space_cache=v2,subvolid=256,subvol=/@`, `31 1 0:27 / / rw,noatime shared:1 - btrfs /dev/mapper/luks-x rw,ssd,space_cache=v2,subvolid=5,subvol=/`, 1))
	check(s, "root top level", []tc{
		{[]string{"/"}, 0, ""},
		{[]string{"-r", "/"}, 0, "@/old snap\n@\n@etc~opt@" + h2 + "\n@home/.snapshots/1/snapshot\n@home@" + h1 + "\n@var/cache@" + h3 + "\n"},
		{[]string{"/@home"}, 0, "@home/.snapshots/1/snapshot\n@home@" + h1 + "\n"},
	})

	// A label that's also a ZFS pool's name is an error until --type picks one.
	s.mounts(base)
	s.set("btrfs filesystem label /mnt/my disk", "tank\n")
	check(s, "shared label", []tc{
		{[]string{"tank"}, 2, `"tank" picks more than one name: tank (zfs) at /tank and tank (btrfs) at /mnt/my disk`},
		{[]string{"--type", "btrfs", "-r", "tank"}, 0, "tank/@data@" + h1 + "\n"},
		{[]string{"--type", "zfs", "-r", "tank"}, 0, "tank/legacy@b\n"},
	})
	if code, stdout, stderr := s.run("create", "-n", "tank"); code != 0 || !strings.Contains(stdout, "zfs snapshot tank@") {
		t.Errorf("create tank: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// Without labels, 2 file systems share @data, but -r on one top level lists only that file system's snapshots.
	s.set("btrfs filesystem label /mnt/my disk", "\n")
	s.set("btrfs filesystem label /mnt/bfs/bf7", "\n")
	s.mounts(base, `246 31 0:51 / /mnt/bf7top rw - btrfs /dev/sdh1 rw,subvolid=5,subvol=/`)
	check(s, "unlabeled", []tc{
		{[]string{"-r", "/mnt/my disk"}, 0, "@data@" + h1 + "\n"},
		{[]string{"-r", "/mnt/bf7top"}, 0, "@@" + h2 + "\n@data@" + h1 + "\n"},
		{[]string{"@data"}, 2, `"@data" picks more than one name: @data (btrfs) at /mnt/bf7top/@data and @data (btrfs) at /mnt/my disk/@data`},
	})

	// When mountinfo can't be read, ZFS paths come from zfs list, with no warning for --type zfs.
	s.sys.mountinfo = t.TempDir()
	check(s, "no mountinfo", []tc{
		{[]string{"--type", "zfs", "-r", "/tank"}, 0, "tank/legacy@b\n"},
	})
	if code, stdout, stderr := s.run("create", "-n", "/tank"); code != 0 || !strings.Contains(stdout, "zfs snapshot tank@") {
		t.Errorf("create /tank without mountinfo: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// [dgmm9] A legacy dataset that zfs calls mounted, with no mount in mountinfo, has no path rather than one under "legacy".
func TestLegacyMountUnknown(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank/legacy\tfilesystem\t1\t1\t-\t-\tyes\tlegacy",
		"tank/legacy@b\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
	}, "\n")+"\n")
	if _, snaps, err := listZFS(s.sys, nil); err != nil || len(snaps) != 1 || snaps[0].path != "" {
		t.Errorf("no mounts: %v, %+v", err, snaps)
	}
	// Mountinfo has other mounts, but none for the legacy dataset.
	mounts := []mount{{id: "20", parent: "1", dev: "0:40", root: "/", point: "/tank", fsType: "zfs", source: "tank"}}
	if _, snaps, err := listZFS(s.sys, mounts); err != nil || len(snaps) != 1 || snaps[0].path != "" {
		t.Errorf("other mounts: %v, %+v", err, snaps)
	}
	code, stdout, stderr := s.run("list", "--json")
	if code != 0 || !strings.Contains(stdout, `"path": null,`) || strings.Contains(stdout, `"legacy/`) {
		t.Errorf("exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	s.mounts("20 1 0:40 / /tank rw - zfs tank rw")
	if code, stdout, stderr := s.run("list", "--json"); code != 0 || !strings.Contains(stdout, `"path": null,`) || strings.Contains(stdout, `"legacy/`) {
		t.Errorf("other mounts: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
}

// [dgmnb] -r on a Btrfs snapshot outside bsnaps is only itself, even with a name like a bsnaps one, and -r on a bsnaps snapshot doesn't take in one outside that looks like it.
func TestOutsideSnapshotRecurse(t *testing.T) {
	s := btrfsStandin(t)
	add := func(line string, more ...string) {
		b, err := os.ReadFile(s.fixture(line) + ".out")
		if err != nil {
			t.Fatal(err)
		}
		s.set(line, string(b)+strings.Join(more, "\n")+"\n")
	}
	add("btrfs subvolume list -a -u /",
		svLine(422, 5, "", "", uid(422), "@@manual"),
		svLine(423, 5, "", "", uid(423), "@home@manual"),
		svLine(425, 260, "", "", uid(425), "@opt~bsnaps/@/x"),
		svLine(426, 5, "", "", uid(426), "@home@x"),
		svLine(427, 5, "", "", uid(427), "@@y"),
		svLine(428, 260, "", "", uid(428), "@opt~bsnaps/@home/y"))
	add("btrfs subvolume list -a -s -u -q /",
		svLine(422, 5, uid(256), "2026-11-02 01:00:00", uid(422), "@@manual"),
		svLine(423, 5, uid(257), "2026-11-02 01:00:00", uid(423), "@home@manual"),
		svLine(425, 260, uid(256), "2026-11-02 01:00:00", uid(425), "@opt~bsnaps/@/x"),
		svLine(426, 5, uid(257), "2026-11-02 01:00:00", uid(426), "@home@x"),
		svLine(427, 5, uid(256), "2026-11-02 01:00:00", uid(427), "@@y"),
		svLine(428, 260, uid(257), "2026-11-02 01:00:00", uid(428), "@opt~bsnaps/@home/y"))
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-r", "@@manual"}, "@@manual\n"},
		{[]string{"-r", "@home@manual"}, "@home@manual\n"},
		{[]string{"-r", "/home/.snapshots/1/snapshot"}, "@home/.snapshots/1/snapshot\n"},
		// x is in bsnaps with @home@x outside it, and y is the other way around.
		{[]string{"-r", "@@x"}, "@@x\n"},
		{[]string{"-r", "@@y"}, "@@y\n"},
		// The list is still sorted by source.
		{[]string{"@home"}, "@home/.snapshots/1/snapshot\n@home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly\n@home@manual\n@home@x\n@home@y\n"},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stderr != "" || stdout != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.args, code, stderr, stdout, c.want)
		}
	}
}

// [dgmnc] A snapshot's path is where it's seen, so a mount over its subvolume or dataset moves the path to another mount that shows it, or leaves it unknown, and a path target follows.
func TestSnapshotPathSeen(t *testing.T) {
	h2 := "0s7kf10_20261101-020000_utcm0800_tuksnap_hourly"
	s := btrfsStandin(t)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank/legacy\tfilesystem\t1\t1\t-\t-\tyes\tlegacy",
		"tank/off\tfilesystem\t1\t1\t-\t-\tno\t/tank/off",
		"tank@a\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/legacy@b\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/off@c\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
	}, "\n")+"\n")
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(b), "\n")
	paths := func() map[string]string {
		mounts, err := readMounts(s.sys)
		if err != nil {
			t.Fatal(err)
		}
		_, zs, err := listZFS(s.sys, mounts)
		if err != nil {
			t.Fatal(err)
		}
		_, bs, _ := listBtrfs(s.sys, mounts)
		out := map[string]string{}
		for _, sn := range append(zs, bs...) {
			out[sn.name] = sn.path
		}
		return out
	}
	snapOnRoot, snapOnBf7, zp4, bf7 := "@home/.snapshots/1/snapshot", "bf7/@@"+h2, "/mnt/ro/vol/zp4/bsnaps/@/"+h2, "/mnt/bfs/bf7/0_zp4/bsnaps/@/"+h2
	for _, c := range []struct {
		why    string
		mounts []string
		want   map[string]string
	}{
		{"nothing hidden", nil, map[string]string{snapOnRoot: "/home/.snapshots/1/snapshot", snapOnBf7: zp4, "tank@a": "/tank/.zfs/snapshot/a", "tank/legacy@b": "/mnt/leg/.zfs/snapshot/b", "tank/off@c": ""}},
		// A mount is stacked on /home's own mount, and a later one is on the same point as /tank's.
		{"hidden", []string{`270 50 8:2 / /home rw - ext4 /dev/sda2 rw`, `271 31 0:99 / /tank rw - tmpfs tmpfs rw`, `272 31 0:99 / /mnt/leg rw - tmpfs tmpfs rw`}, map[string]string{snapOnRoot: "", "tank@a": "", "tank/legacy@b": ""}},
		// The snapshot is hidden at the mount with the longer root, so its path is given through the other one.
		{"other mount", []string{`273 31 0:99 / /mnt/ro/vol rw - tmpfs tmpfs rw`}, map[string]string{snapOnBf7: bf7}},
		// The snapshot is hidden at its own mount point, but a bind mount gives its path.
		{"bind", []string{`271 31 0:99 / /tank rw - tmpfs tmpfs rw`, `274 31 0:71 / /mnt/tb rw - zfs tank rw`}, map[string]string{"tank@a": "/mnt/tb/.zfs/snapshot/a"}},
	} {
		s.mounts(append([]string{base}, c.mounts...)...)
		got := paths()
		for name, p := range c.want {
			if got[name] != p {
				t.Errorf("%s: %s at %q, want %q", c.why, name, got[name], p)
			}
		}
	}

	for _, c := range []struct {
		mounts []string
		target string
		want   string
	}{
		{nil, "/home/.snapshots/1/snapshot", "@home/.snapshots/1/snapshot\n"},
		{nil, "/tank/.zfs/snapshot/a", "tank@a\n"},
		{[]string{`270 50 8:2 / /home rw - ext4 /dev/sda2 rw`}, "/home/.snapshots/1/snapshot", ""},
		{[]string{`271 31 0:99 / /tank rw - tmpfs tmpfs rw`}, "/tank/.zfs/snapshot/a", ""},
		{[]string{`273 31 0:99 / /mnt/ro/vol rw - tmpfs tmpfs rw`}, zp4, ""},
		{[]string{`273 31 0:99 / /mnt/ro/vol rw - tmpfs tmpfs rw`}, bf7, snapOnBf7 + "\n"},
	} {
		s.mounts(append([]string{base}, c.mounts...)...)
		code, stdout, stderr := s.run("list", "--names", "-H", c.target)
		if c.want == "" && (code != 2 || !strings.Contains(stderr, "nothing is named")) || c.want != "" && (code != 0 || stdout != c.want) {
			t.Errorf("%s over %q: exit %d, stdout %q, stderr %q", c.target, c.mounts, code, stdout, stderr)
		}
	}
	s.mounts(base, `270 50 8:2 / /home rw - ext4 /dev/sda2 rw`)
	if code, stdout, stderr := s.run("list", "--json", "@home/.snapshots/1/snapshot"); code != 0 || !strings.Contains(stdout, `"path": null,`) {
		t.Errorf("json: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
}

// [dgmnp] A snapshot's path, on verify: where zfs says without mountinfo, none for a dataset that isn't mounted or a volume, a pool at /, a dataset mountinfo shows elsewhere, zfs's mount point over a bind listed first, a snapshot's own automount, mounts in and under a Btrfs snapshot's path, and path patterns.
func TestSnapshotPathEdges(t *testing.T) {
	s := newStandin(t)
	s.set(zfsListCmd.String(), strings.Join([]string{
		"rpool\tfilesystem\t1\t1\t-\t-\tyes\t/",
		"tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank",
		"tank/off\tfilesystem\t1\t1\t-\t-\tno\t/tank/off",
		"tank/moved\tfilesystem\t1\t1\t-\t-\tyes\t/tank/moved",
		"tank/vol\tvolume\t1\t1\t-\t-\t-\t-",
		"rpool@r\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank@a\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/off@c\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/moved@m\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
		"tank/vol@v\tsnapshot\t1792000000\t4096\t0\t-\t-\t-",
	}, "\n")+"\n")
	zpaths := func(mounts []mount) map[string]string {
		_, snaps, err := listZFS(s.sys, mounts)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, sn := range snaps {
			out[sn.name] = sn.path
		}
		return out
	}
	got := zpaths(nil)
	for name, p := range map[string]string{"rpool@r": "/.zfs/snapshot/r", "tank@a": "/tank/.zfs/snapshot/a", "tank/off@c": "", "tank/moved@m": "/tank/moved/.zfs/snapshot/m", "tank/vol@v": ""} {
		if got[name] != p {
			t.Errorf("no mountinfo: %s at %q, want %q", name, got[name], p)
		}
	}
	mounts, err := parseMountinfo(strings.Join([]string{
		`20 1 0:70 / / rw - zfs rpool rw`,
		// A bind comes before the mount where zfs says the dataset is.
		`24 20 0:71 / /mnt/early rw - zfs tank rw`,
		`21 20 0:71 / /tank rw - zfs tank rw`,
		`22 20 0:72 / /srv/moved rw - zfs tank/moved rw`,
		`23 21 0:80 / /tank/.zfs/snapshot/a ro - zfs tank@a ro`,
	}, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	got = zpaths(mounts)
	for name, p := range map[string]string{"rpool@r": "/.zfs/snapshot/r", "tank@a": "/tank/.zfs/snapshot/a", "tank/off@c": "", "tank/moved@m": "/srv/moved/.zfs/snapshot/m", "tank/vol@v": ""} {
		if got[name] != p {
			t.Errorf("mountinfo: %s at %q, want %q", name, got[name], p)
		}
	}

	b := btrfsStandin(t)
	raw, err := os.ReadFile(b.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(string(raw), "\n")
	snap := "@home/.snapshots/1/snapshot"
	b.set(zfsListCmd.String(), "tank\tfilesystem\t1\t1\t-\t-\tyes\t/tank\ntank@a\tsnapshot\t1792000000\t4096\t0\t-\t-\t-\n")
	for _, c := range []struct {
		why   string
		mount string
		want  string
	}{
		{"tmpfs on a folder above it", `300 50 0:99 / /home/.snapshots rw - tmpfs tmpfs rw`, ""},
		{"another subvolume on a folder above it", `301 50 0:27 /@etc~opt /home/.snapshots rw - btrfs /dev/mapper/luks-x rw,subvolid=271,subvol=/@etc~opt`, ""},
		{"tmpfs on it", `302 50 0:99 / /home/.snapshots/1/snapshot rw - tmpfs tmpfs rw`, ""},
		{"tmpfs inside it", `303 50 0:99 / /home/.snapshots/1/snapshot/inner rw - tmpfs tmpfs rw`, "/home/.snapshots/1/snapshot"},
		{"top level mounted, then /home hidden", "304 31 0:27 / /mnt/top rw - btrfs /dev/mapper/luks-x rw,subvolid=5,subvol=/\n270 50 8:2 / /home rw - ext4 /dev/sda2 rw", "/mnt/top/@home/.snapshots/1/snapshot"},
	} {
		b.mounts(base, c.mount)
		ms, err := readMounts(b.sys)
		if err != nil {
			t.Fatal(err)
		}
		_, bs, _ := listBtrfs(b.sys, ms)
		found := false
		for _, sn := range bs {
			if sn.name == snap {
				found = true
				if sn.path != c.want {
					t.Errorf("%s: path %q, want %q", c.why, sn.path, c.want)
				}
			}
		}
		if !found {
			t.Errorf("%s: %s not listed", c.why, snap)
		}
	}

	// A path pattern reads the same path a path target does.
	for _, c := range []struct {
		mounts []string
		args   []string
		want   string
	}{
		{nil, []string{"--inc", "/home/*"}, snap + "\n"},
		{[]string{`270 50 8:2 / /home rw - ext4 /dev/sda2 rw`}, []string{"--inc", "/home/*"}, ""},
		{nil, []string{"--match", "path", "--inc", "/tank/.zfs/*"}, "tank@a\n"},
		{[]string{`271 31 0:99 / /tank rw - tmpfs tmpfs rw`}, []string{"--match", "path", "--inc", "/tank/.zfs/*"}, ""},
		{[]string{`271 31 0:99 / /tank rw - tmpfs tmpfs rw`, `274 31 0:71 / /mnt/tb rw - zfs tank rw`}, []string{"--inc", "/mnt/tb/*"}, "tank@a\n"},
	} {
		b.mounts(append([]string{base}, c.mounts...)...)
		code, stdout, stderr := b.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		if code != 0 || stdout != c.want {
			t.Errorf("%q over %q: exit %d, stdout %q, stderr %q, want %q", c.args, c.mounts, code, stdout, stderr, c.want)
		}
	}
}

// nameClashStandin returns a stand-in with bsnaps snapshots @@x and @home@x. It also has a snapshot of @etc~opt in the top level, outside bsnaps. That snapshot is named like @home@x.
func nameClashStandin(t *testing.T) *standin {
	s := btrfsStandin(t)
	add := func(line string, more ...string) {
		b, err := os.ReadFile(s.fixture(line) + ".out")
		if err != nil {
			t.Fatal(err)
		}
		s.set(line, string(b)+strings.Join(more, "\n")+"\n")
	}
	add("btrfs subvolume list -a -u /",
		svLine(425, 260, "", "", uid(425), "@opt~bsnaps/@/x"),
		svLine(426, 260, "", "", uid(426), "@opt~bsnaps/@home/x"),
		svLine(427, 5, "", "", uid(427), "@home@x"))
	add("btrfs subvolume list -a -s -u -q /",
		svLine(425, 260, uid(256), "2026-11-02 01:00:00", uid(425), "@opt~bsnaps/@/x"),
		svLine(426, 260, uid(257), "2026-11-02 01:00:00", uid(426), "@opt~bsnaps/@home/x"),
		svLine(427, 5, uid(271), "2026-11-02 01:00:00", uid(427), "@home@x"))
	return s
}

// [dgmnq] -r on a bsnaps snapshot doesn't take in a snapshot outside bsnaps that has the same name as one it takes in.
func TestOutsideSnapshotNameClash(t *testing.T) {
	s := nameClashStandin(t)
	code, stdout, stderr := s.run("list", "--json", "-r", "@@x")
	if code != 0 || strings.Count(stdout, `"name":`) != 2 || strings.Contains(stdout, `"source": "@etc~opt"`) {
		t.Errorf("exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
}

// [dgmnt] 2 snapshots with one name are both listed, and a target with that name is the usual error, with their paths to tell them apart.
func TestSnapshotNameClashTarget(t *testing.T) {
	s := nameClashStandin(t)
	code, stdout, stderr := s.run("list", "--names", "-H", "--inc", "*@home@x")
	if code != 0 || stderr != "" || strings.Count(stdout, "@home@x\n") != 2 {
		t.Errorf("list: exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	for _, target := range []string{"@home@x", "-r @home@x"} {
		code, stdout, stderr = s.run(append([]string{"list"}, strings.Fields(target)...)...)
		if code != 2 || stdout != "" || stderr != "tuksnap: \"@home@x\" picks more than one name: @home@x at /opt/bsnaps/@home/x and @home@x from @etc~opt outside bsnaps.\n\n" {
			t.Errorf("%s: exit %d, stdout %q, got %q", target, code, stdout, stderr)
		}
	}
}

// [dgmp1] A path target picks only the snapshot seen there, when another on the file system has its name, and -r through a path takes in only bsnaps ones.
func TestSnapshotNameClashPathTarget(t *testing.T) {
	s := nameClashStandin(t)
	for _, c := range []struct {
		line []string
		want string
	}{
		{[]string{"list", "--json", "/opt/bsnaps/@home/x"}, `"/opt/bsnaps/@home/x"`},
		{[]string{"list", "--json", "-r", "/opt/bsnaps/@/x"}, `"/opt/bsnaps/@/x" "/opt/bsnaps/@home/x"`},
	} {
		code, stdout, stderr := s.run(c.line...)
		var paths []string
		for _, l := range strings.Split(stdout, "\n") {
			if p, ok := strings.CutPrefix(strings.TrimSpace(l), `"path": `); ok {
				paths = append(paths, strings.TrimSuffix(p, ","))
			}
		}
		if code != 0 || stderr != "" || strings.Join(paths, " ") != c.want {
			t.Errorf("%q: exit %d, stderr %q, paths %q, got\n%s", c.line, code, stderr, paths, stdout)
		}
	}
}

func quotaStatus(mnt, mode, inconsistent string) string {
	return "Quotas on " + mnt + ":\n  Enabled:                 yes\n  Mode:                    " + mode + "\n  Inconsistent:            " + inconsistent + "\n  Override limits:         no\n  Drop subtree threshold:  3\n  Total count:             9\n  Level 0:                 8\n"
}

const qgroupHead = "Qgroupid    Referenced    Exclusive   Path \n--------    ----------    ---------   ---- \n"

// [dgmp8] A Btrfs snapshot's size is its qgroup's exclusive bytes, only with full quotas on and up to date.
func TestBtrfsQuotaSizes(t *testing.T) {
	s := btrfsStandin(t)
	s.set("btrfs quota status /", quotaStatus("/", "qgroup (full accounting)", "no"))
	s.set("btrfs qgroup show --raw /", qgroupHead+strings.Join([]string{
		"0/5               16384        16384   <toplevel>",
		"0/256       21474836480      1048576   @",
		"0/400       10737418240      1320702   @opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly",
		"0/401          52428800         4096   @opt~bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly",
		"0/402             16384            0   @opt~bsnaps/@var~cache/0s7kf20_20261101-030000_utcm0800_tuksnap_hourly",
		"0/403           8388608      3145728   @home/.snapshots/1/snapshot",
		"0/999              1000         1000   <stale>",
		"1/403       99999999999  99999999999   <2 member qgroups>",
	}, "\n")+"\n")
	s.set("btrfs quota rescan -s /", "no rescan operation in progress\n")
	// Simple quotas give numbers that aren't a snapshot's size, and so do full ones that wait on a rescan.
	s.set("btrfs quota status /mnt/bfs/bf7", quotaStatus("/mnt/bfs/bf7", "squota (simplified accounting)", "no"))
	s.set("btrfs qgroup show --raw /mnt/bfs/bf7", qgroupHead+"0/500  9000  9000  @/bsnaps/@data/x\n0/501  9000  9000  @/0_zp4/bsnaps/@/x\n")
	s.set("btrfs quota status /mnt/my disk", quotaStatus("/mnt/my disk", "qgroup (full accounting)", "yes (rescan needed)"))
	s.set("btrfs qgroup show --raw /mnt/my disk", qgroupHead+"0/601  9000  9000  bsnaps/@data/x\n")

	code, stdout, stderr := s.run("list", "--type", "btrfs")
	want := "" +
		"NAME                                                        CREATED                  SIZE  NOTES\n" +
		"@/old snap                                                  -                           -\n" +
		"@etc~opt@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly    2026-11-01 02:00:00  4.00 KiB\n" +
		"@home/.snapshots/1/snapshot                                 2026-10-31 12:00:00  3.00 MiB\n" +
		"@home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly       2026-11-01 01:00:00  1.26 MiB\n" +
		"@var/cache@0s7kf20_20261101-030000_utcm0800_tuksnap_hourly  2026-11-01 03:00:00       0 B\n" +
		"bf7/@@0s7kf10_20261101-020000_utcm0800_tuksnap_hourly       2026-11-01 02:00:00         -\n" +
		"bf7/@data@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly   2026-11-01 01:00:00         -\n" +
		"bf9/@data@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly   2026-11-01 01:00:00         -\n" +
		"\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stderr %q, got\n%s\nwant\n%s", code, stderr, stdout, want)
	}
	shows, rescans := 0, 0
	for _, c := range s.calls() {
		if strings.HasPrefix(c, "btrfs qgroup show") {
			shows++
			if c != "btrfs qgroup show --raw /" {
				t.Errorf("ran %s, where quotas aren't full and up to date", c)
			}
		}
		if strings.HasPrefix(c, "btrfs quota rescan") {
			rescans++
			if c != "btrfs quota rescan -s /" {
				t.Errorf("ran %s, where quotas aren't full and up to date", c)
			}
		}
	}
	if shows != 1 || rescans != 2 {
		t.Errorf("qgroup show ran %d times and quota rescan -s %d, want once and twice", shows, rescans)
	}
	if _, stdout, _ := s.run("list", "--json", "@home"); !strings.Contains(stdout, `"size": 1320702,`) || !strings.Contains(stdout, `"size": 3145728,`) {
		t.Errorf("--json sizes:\n%s", stdout)
	}

	// A size option picks snapshots where the size is known, but it's still an error where it isn't.
	if code, stdout, stderr := s.run("list", "--names", "-H", "--larger-than", "2MB", "@home"); code != 0 || stdout != "@home/.snapshots/1/snapshot\n" {
		t.Errorf("--larger-than 2MB @home: exit %d, stderr %q, got %q", code, stderr, stdout)
	}
	if code, stdout, stderr := s.run("list", "--names", "-H", "--inc", "@*@*", "--smaller-than", "4KiB"); code != 0 || stdout != "@var/cache@0s7kf20_20261101-030000_utcm0800_tuksnap_hourly\n" {
		t.Errorf("--smaller-than 4KiB: exit %d, stderr %q, got %q", code, stderr, stdout)
	}
	if code, _, stderr := s.run("list", "--inc", "bf7/*", "--larger-than", "1MB"); code != 2 || !strings.Contains(stderr, "can't tell the size of bf7/") || !strings.Contains(stderr, "full quotas") {
		t.Errorf("unknown size: exit %d, stderr %q", code, stderr)
	}
}

// [dgmp9] Sizes that can't be read are a warning, and the snapshots still list. A btrfs-progs without quota status, where sysfs can't say either, leaves them unknown, with no warning.
func TestBtrfsQuotaWarnings(t *testing.T) {
	s := btrfsStandin(t)
	s.set("btrfs quota status /", quotaStatus("/", "qgroup (full accounting)", "no"))
	s.fail("btrfs qgroup show --raw /", "ERROR: can't list qgroups: Operation not permitted\n", 1)
	s.set("btrfs quota status /mnt/bfs/bf7", quotaStatus("/mnt/bfs/bf7", "qgroup (full accounting)", "no"))
	s.set("btrfs qgroup show --raw /mnt/bfs/bf7", qgroupHead+"0/500  9000  9000  @/bsnaps/@data/x\n0/501  9000  lots  @/0_zp4/bsnaps/@/x\n")
	s.fail("btrfs quota status /mnt/my disk", "btrfs quota: unknown token 'status'\n", 1)
	s.set("btrfs qgroup show --raw /mnt/my disk", qgroupHead+"0/601  9000  9000  bsnaps/@data/x\n")
	for _, mnt := range []string{"/", "/mnt/bfs/bf7"} {
		s.set("btrfs quota rescan -s "+mnt, "no rescan operation in progress\n")
	}

	code, stdout, stderr := s.run("list", "--type", "btrfs")
	wantErr := "tuksnap: can't read the snapshot sizes of the Btrfs file system mounted at /: ERROR: can't list qgroups: Operation not permitted.\n" +
		"tuksnap: can't read the snapshot sizes of the Btrfs file system mounted at /mnt/bfs/bf7: a line from btrfs qgroup show can't be read: \"0/501  9000  lots  @/0_zp4/bsnaps/@/x\".\n\n"
	if code != 1 || stderr != wantErr || strings.Count(stdout, "\n") != 10 || strings.Count(stdout, "  -\n") != 8 {
		t.Errorf("exit %d, stderr\n%s\nstdout\n%s", code, stderr, stdout)
	}
	checkSpacing(t, "warnings", stderr, false)
	// Only a rescan -s before qgroup show is expected, and only on / and bf7.
	rescans := map[string]int{}
	for _, c := range s.calls() {
		if c == "btrfs qgroup show --raw /mnt/my disk" {
			t.Error("qgroup show ran where quota status failed")
		}
		if strings.HasPrefix(c, "btrfs quota rescan") {
			rescans[c]++
		}
	}
	if len(rescans) != 2 || rescans["btrfs quota rescan -s /"] != 1 || rescans["btrfs quota rescan -s /mnt/bfs/bf7"] != 1 {
		t.Errorf("rescan -s ran %v, want once on / and bf7, where qgroup show failed or couldn't be read", rescans)
	}

	// Without the rescan status, partial counts can't be told from sizes. That's true whether the status is read before qgroup show or after.
	s.set("btrfs qgroup show --raw /mnt/bfs/bf7", qgroupHead+"0/500  9000  9000  @/bsnaps/@data/x\n")
	s.fail("btrfs quota rescan -s /mnt/bfs/bf7", "ERROR: could not obtain quota rescan status: Operation not permitted\n", 1)
	for _, when := range []string{"before", "after"} {
		if when == "after" {
			s.setUntil("btrfs quota rescan -s /mnt/bfs/bf7", "btrfs qgroup show --raw /mnt/bfs/bf7", "no rescan operation in progress\n")
		}
		s.clearCalls()
		code, stdout, stderr = s.run("list", "--type", "btrfs")
		if code != 1 || !strings.Contains(stderr, "tuksnap: can't read the snapshot sizes of the Btrfs file system mounted at /mnt/bfs/bf7: ERROR: could not obtain quota rescan status: Operation not permitted.\n") || strings.Count(stdout, "  -\n") != 8 {
			t.Errorf("rescan -s failed %s qgroup show: exit %d, stderr\n%s\nstdout\n%s", when, code, stderr, stdout)
		}
		if shown := slices.Contains(s.calls(), "btrfs qgroup show --raw /mnt/bfs/bf7"); shown != (when == "after") {
			t.Errorf("rescan -s failed %s qgroup show, and qgroup show ran: %v", when, shown)
		}
	}
}

// [dgmpa] quota status, qgroup show --raw and quota rescan -s read as btrfs-progs prints them, old and new.
func TestParseQuotas(t *testing.T) {
	for out, want := range map[string]bool{
		quotaStatus("/", "qgroup (full accounting)", "no"):                                                          true,
		quotaStatus("/", "squota (simplified accounting)", "no"):                                                    false,
		quotaStatus("/", "qgroup (full accounting)", "yes (rescan needed)"):                                         false,
		quotaStatus("/", "unknown (unknown mode)", "no"):                                                            false,
		"Quotas on /:\n  Enabled: no\n":                                                                             false,
		"Quotas on /x\n  Enabled: yes\n  Mode: qgroup (full accounting)\n  Inconsistent: no\n  y:\n  Enabled: no\n": false,
		"  Enabled: yes\n  Inconsistent: no\n":                                                                      false,
		"":                                                                                                          false,
	} {
		if got := fullQuotas(out); got != want {
			t.Errorf("%q: %v, want %v", out, got, want)
		}
	}

	for out, want := range map[string]bool{
		"no rescan operation in progress\n":             true,
		"rescan operation running (current key 1234)\n": false,
		"": false,
		"ERROR: could not obtain quota rescan status\n":               false,
		"no rescan operation in progress\nrescan operation running\n": false,
	} {
		if got := noRescan(out); got != want {
			t.Errorf("rescan -s %q: %v, want %v", out, got, want)
		}
	}

	got, err := parseQgroups("\nqgroupid         rfer         excl \n--------         ----         ---- \n0/5             16384        16384 \n\n0/257          1048576        4096 \n1/257     5 5\n")
	if err != nil || len(got) != 2 || got["5"] != 16384 || got["257"] != 4096 {
		t.Errorf("old form: %v, %v", got, err)
	}
	for _, bad := range []string{"", "Qgroupid Referenced Exclusive Path\n", qgroupHead + "0/x 1 2\n", qgroupHead + "0/5 1\n", qgroupHead + "0/5 1 -2\n", qgroupHead + "5 1 2\n", qgroupHead + "0/5 1 2.5\n", qgroupHead + "a/5 1 2\n"} {
		if got, err := parseQgroups(bad); err == nil {
			t.Errorf("%q: %v, no error", bad, got)
		}
	}
}

// [dgmpf] A rescan started on quotas that were up to date zeroes every count and leaves Inconsistent at no, so sizes are unknown while it runs. qgroup show warns on stderr, and quota rescan -s says it's running.
func TestBtrfsQuotaRescanRunning(t *testing.T) {
	s := btrfsStandin(t)
	s.set("btrfs quota status /", quotaStatus("/", "qgroup (full accounting)", "no"))
	s.set("btrfs qgroup show --raw /", qgroupHead+strings.Join([]string{
		"0/5               16384        16384   <toplevel>",
		"0/256              4096         4096   @",
		"0/400                 0            0   @opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly",
		"0/401                 0            0   @opt~bsnaps/@etc~opt/0s7kf10_20261101-020000_utcm0800_tuksnap_hourly",
		"0/402                 0            0   @opt~bsnaps/@var~cache/0s7kf20_20261101-030000_utcm0800_tuksnap_hourly",
		"0/403             12288        12288   @home/.snapshots/1/snapshot",
	}, "\n")+"\n")
	s.write(s.fixture("btrfs qgroup show --raw /")+".err", "WARNING: rescan is running, qgroup data may be incorrect\n")
	s.set("btrfs quota rescan -s /", "rescan operation running (current key 1234)\n")

	code, stdout, stderr := s.run("list", "--type", "btrfs")
	if code != 0 || stderr != "" || strings.Count(stdout, "\n") != 10 || strings.Count(stdout, "  -\n") != 8 {
		t.Errorf("exit %d, stderr %q, got\n%s", code, stderr, stdout)
	}
	if _, stdout, _ := s.run("list", "--json", "@home"); strings.Count(stdout, `"size": null,`) != 2 {
		t.Errorf("--json sizes:\n%s", stdout)
	}
	if code, _, stderr := s.run("list", "--inc", "@home*", "--smaller-than", "1MB"); code != 2 || !strings.Contains(stderr, "can't tell the size of @home") {
		t.Errorf("--smaller-than during a rescan: exit %d, stderr %q", code, stderr)
	}
	for _, c := range s.calls() {
		if strings.HasPrefix(c, "btrfs qgroup show") {
			t.Error("qgroup show ran during a rescan")
		}
	}
}

// [dgmq9] Without quota status, the quota state comes from the file system's qgroups folder in sysfs, found by the device it's mounted from.
func TestBtrfsQuotaSysfs(t *testing.T) {
	s := btrfsStandin(t)
	root := filepath.Dir(s.sys.mountinfo)
	// / is mounted from a /dev/mapper link, which sysfs names by what it points to.
	if err := os.MkdirAll(filepath.Join(root, "dev", "mapper"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(root, "dev", "dm-0"), "")
	if err := os.Symlink("../dm-0", filepath.Join(root, "dev", "mapper", "luks-x")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	s.write(s.sys.mountinfo, strings.ReplaceAll(string(b), " /dev/mapper/luks-x ", " "+root+"/dev/mapper/luks-x "))

	sysfs := func(fsid string, files map[string]string) {
		t.Helper()
		for name, text := range files {
			p := filepath.Join(s.sys.sysfs, fsid, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			s.write(p, text)
		}
	}
	// A kernel from before simple quotas has no mode file. bf7 has 2 devices, and is mounted from the first.
	sysfs("f8341606-9710-4d69-a6cc-58574750fb99", map[string]string{"devices/dm-0": "", "qgroups/inconsistent": "0\n", "qgroups/enabled": "1\n"})
	sysfs("366abd9f-19a3-4b73-bcf5-8c41c3066779", map[string]string{"devices/sdh1": "", "devices/sdj": "", "qgroups/mode": "squota\n", "qgroups/inconsistent": "0\n"})
	sysfs("0f0f0f0f-0000-0000-0000-000000000000", map[string]string{"devices/sdi": "", "qgroups/mode": "qgroup\n", "qgroups/inconsistent": "1\n"})
	sysfs("features", map[string]string{"simple_quota": "0\n"})
	for _, mnt := range []string{"/", "/mnt/bfs/bf7", "/mnt/my disk"} {
		s.fail("btrfs quota status "+mnt, "btrfs quota: unknown token 'status'\n", 1)
		s.set("btrfs quota rescan -s "+mnt, "no rescan operation in progress\n")
	}
	s.set("btrfs qgroup show --raw /", qgroupHead+"0/400  10737418240  1320702  @opt~bsnaps/@home/x\n0/403  8388608  3145728  @home/.snapshots/1/snapshot\n")
	s.set("btrfs qgroup show --raw /mnt/bfs/bf7", qgroupHead+"0/500  9000  9000  @/bsnaps/@data/x\n")
	s.set("btrfs qgroup show --raw /mnt/my disk", qgroupHead+"0/601  9000  9000  bsnaps/@data/x\n")

	shown := func(name string, wantMnts ...string) {
		t.Helper()
		s.clearCalls()
		code, stdout, stderr := s.run("list", "--type", "btrfs")
		var got []string
		for _, c := range s.calls() {
			if m, ok := strings.CutPrefix(c, "btrfs qgroup show --raw "); ok {
				got = append(got, m)
			}
		}
		if code != 0 || stderr != "" || strings.Join(got, ",") != strings.Join(wantMnts, ",") {
			t.Errorf("%s: exit %d, stderr %q, qgroup show ran on %q, want %q, got\n%s", name, code, stderr, got, wantMnts, stdout)
		}
		if want := slices.Contains(wantMnts, "/"); strings.Contains(stdout, "  1.26 MiB\n") != want || strings.Contains(stdout, "  3.00 MiB\n") != want {
			t.Errorf("%s: / sizes shown %v, got\n%s", name, !want, stdout)
		}
		if want := slices.Contains(wantMnts, "/mnt/my disk"); strings.Contains(stdout, "  8.79 KiB\n") != want {
			t.Errorf("%s: bf9 size shown %v, got\n%s", name, !want, stdout)
		}
	}
	// The sizes are unknown for simple quotas, and for full ones that wait on a rescan.
	shown("no mode file, squota, inconsistent", "/")
	s.write(filepath.Join(s.sys.sysfs, "0f0f0f0f-0000-0000-0000-000000000000", "qgroups", "inconsistent"), "0\n")
	shown("rescan done", "/", "/mnt/my disk")
	// Two sysfs folders list the device, so neither can be picked.
	sysfs("366abd9f-19a3-4b73-bcf5-8c41c3066779", map[string]string{"devices/sdi": ""})
	shown("2 folders with sdi", "/")
	if err := os.RemoveAll(filepath.Join(s.sys.sysfs, "366abd9f-19a3-4b73-bcf5-8c41c3066779")); err != nil {
		t.Fatal(err)
	}
	// Quotas are off where the kernel has no qgroups folder.
	if err := os.RemoveAll(filepath.Join(s.sys.sysfs, "0f0f0f0f-0000-0000-0000-000000000000", "qgroups")); err != nil {
		t.Fatal(err)
	}
	shown("quotas off", "/")
	// No folder has the mount source's device when the device link is missing.
	if err := os.Remove(filepath.Join(root, "dev", "dm-0")); err != nil {
		t.Fatal(err)
	}
	shown("no folder for the source")
	// Only a device's own name matches. The devices folder itself never does, even with one file system that any name would match.
	one := &system{sysfs: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(one.sysfs, "0f0f", "devices", "sdi"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"/", "/dev/..", "sdi", "", "/dev/sdi/..", "/dev/sdj"} {
		if dir, ok := btrfsSysfsDir(one, src); ok {
			t.Errorf("source %q gave %s", src, dir)
		}
	}
	if dir, ok := btrfsSysfsDir(one, "/dev/sdi"); !ok || dir != filepath.Join(one.sysfs, "0f0f") {
		t.Errorf("source /dev/sdi gave %q, %v", dir, ok)
	}

	// A quota status that runs wins over sysfs.
	s.set("btrfs quota status /", "Quotas on /:\n  Enabled: no\n")
	if err := os.Remove(s.fixture("btrfs quota status /") + ".rc"); err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(root, "dev", "dm-0"), "")
	shown("quota status says off")
	// There's no sysfs, as on the empty test system and off Linux.
	s.fail("btrfs quota status /", "btrfs quota: unknown token 'status'\n", 1)
	s.sys.sysfs = ""
	shown("no sysfs")
}

// [dgmq8] A rescan that ends while qgroup show runs, or starts then, leaves the partial counts qgroup show read, so sizes stay unknown.
func TestBtrfsQuotaRescanEnds(t *testing.T) {
	show := "btrfs qgroup show --raw /"
	running, none := "rescan operation running (current key 1234)\n", "no rescan operation in progress\n"
	for _, c := range []struct{ name, before, after string }{
		{"ends", running, none},
		{"starts", none, running},
	} {
		s := btrfsStandin(t)
		s.set("btrfs quota status /", quotaStatus("/", "qgroup (full accounting)", "no"))
		s.set(show, qgroupHead+"0/5  16384  16384  <toplevel>\n0/400  0  0  @opt~bsnaps/@home/0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly\n0/403  12288  12288  @home/.snapshots/1/snapshot\n")
		s.set("btrfs quota rescan -s /", c.after)
		s.setUntil("btrfs quota rescan -s /", show, c.before)
		code, stdout, stderr := s.run("list", "--json", "@home")
		if code != 0 || stderr != "" || strings.Count(stdout, `"size": null,`) != 2 {
			t.Errorf("a rescan that %s during qgroup show: exit %d, stderr %q, got\n%s", c.name, code, stderr, stdout)
		}
	}
}

// [dgmqj] The sysfs read on an old btrfs-progs: a mode it doesn't know or an inconsistent flag it can't read is unknown, a source link with an escaped space is followed, and full quotas still need rescan -s, so without root it's the usual warning.
func TestBtrfsQuotaSysfsEdges(t *testing.T) {
	s := btrfsStandin(t)
	root := filepath.Dir(s.sys.mountinfo)
	if err := os.MkdirAll(filepath.Join(root, "dev", "disk", "by-label"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(root, "dev", "sdh1"), "")
	if err := os.Symlink("../../sdh1", filepath.Join(root, "dev", "disk", "by-label", "bf 7")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(s.sys.mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	s.write(s.sys.mountinfo, strings.ReplaceAll(string(b), " /dev/sdh1 ", " "+root+`/dev/disk/by-label/bf\0407 `))

	sysfs := func(fsid, name, text string) {
		t.Helper()
		p := filepath.Join(s.sys.sysfs, fsid, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		s.write(p, text)
	}
	// / isn't there, so it's tried by its own name.
	sysfs("aaaa", "devices/luks-x", "")
	sysfs("aaaa", "qgroups/mode", "qgroup\n")
	sysfs("aaaa", "qgroups/inconsistent", "0\n")
	sysfs("bbbb", "devices/sdh1", "")
	sysfs("bbbb", "qgroups/mode", "disabled\n")
	sysfs("bbbb", "qgroups/inconsistent", "0\n")
	sysfs("cccc", "devices/sdi", "")
	sysfs("cccc", "qgroups/mode", "qgroup\n")
	sysfs("cccc", "qgroups/inconsistent", "no\n")
	for _, mnt := range []string{"/", "/mnt/bfs/bf7", "/mnt/my disk"} {
		s.fail("btrfs quota status "+mnt, "btrfs quota: unknown token 'status'\n", 1)
	}
	s.fail("btrfs quota rescan -s /", "ERROR: could not obtain quota rescan status: Operation not permitted\n", 1)

	code, _, stderr := s.run("list", "--type", "btrfs")
	if code != 1 || strings.TrimRight(stderr, "\n") != "tuksnap: can't read the snapshot sizes of the Btrfs file system mounted at /: ERROR: could not obtain quota rescan status: Operation not permitted." {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	var rescans []string
	for _, c := range s.calls() {
		if strings.HasPrefix(c, "btrfs qgroup show") {
			t.Errorf("ran %s", c)
		}
		if m, ok := strings.CutPrefix(c, "btrfs quota rescan -s "); ok {
			rescans = append(rescans, m)
		}
	}
	if strings.Join(rescans, ",") != "/" {
		t.Errorf("rescan -s ran on %q, want only /", rescans)
	}

	// bf7's link is followed, so its sysfs folder shows full quotas once its mode file contains qgroup.
	sysfs("bbbb", "qgroups/mode", "qgroup\n")
	s.set("btrfs quota rescan -s /mnt/bfs/bf7", "rescan operation running (current key 7)\n")
	s.clearCalls()
	s.run("list", "--type", "btrfs")
	if !slices.Contains(s.calls(), "btrfs quota rescan -s /mnt/bfs/bf7") {
		t.Errorf("bf7's source link wasn't followed, calls:\n%s", strings.Join(s.calls(), "\n"))
	}
}

// [dgmrr] A path target with a trailing or doubled slash picks what the clean path does, on list and create, and an error still quotes it as typed.
func TestPathTargetCleaned(t *testing.T) {
	s := btrfsStandin(t)
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		// tank has no snapshots, so list with it as the target exits cleanly and doesn't list anything.
		{[]string{"/tank/"}, 0, ""},
		{[]string{"//tank"}, 0, ""},
		{[]string{"/mnt/leg/"}, 0, "tank/legacy@b\n"},
		{[]string{"/mnt//leg/."}, 0, "tank/legacy@b\n"},
		{[]string{"/mnt/leg/.zfs/snapshot/b/"}, 0, "tank/legacy@b\n"},
		{[]string{"/home//.snapshots/1/snapshot/"}, 0, "@home/.snapshots/1/snapshot\n"},
		{[]string{"-r", "/home/.snapshots/1/snapshot//"}, 0, "@home/.snapshots/1/snapshot\n"},
		{[]string{"/nowhere/"}, 2, `nothing is named "/nowhere/"`},
		// A name isn't a path, so its slash stays.
		{[]string{"tank/"}, 2, `nothing is named "tank/"`},
	} {
		code, stdout, stderr := s.run(append([]string{"list", "--names", "-H"}, c.args...)...)
		got := stdout
		if c.code != 0 {
			got = strings.TrimSuffix(strings.TrimPrefix(stderr, "tuksnap: "), ".\n\n")
		}
		if code != c.code || got != c.want {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", c.args, code, stdout, stderr)
		}
	}
	for _, p := range []string{"/tank/", "//tank", "/tank//"} {
		if code, stdout, stderr := s.run("create", "-n", p); code != 0 || !strings.Contains(stdout, "zfs snapshot tank@") {
			t.Errorf("create %s: exit %d, stdout %q, stderr %q", p, code, stdout, stderr)
		}
	}
	if code, _, stderr := s.run("create", "-n", "/nowhere//"); code != 2 || !strings.Contains(stderr, `no ZFS dataset is mounted at "/nowhere//"`) {
		t.Errorf("create /nowhere//: exit %d, stderr %q", code, stderr)
	}
}

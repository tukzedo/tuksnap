package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tukzedo/tuksnap/internal/kit/buildinfo"
)

func vcsInfo(rfc3339 string) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "36749bc"}, {Key: "vcs.time", Value: rfc3339}}}
}

// [dgk5t]
func TestVersionLine(t *testing.T) {
	pst := time.FixedZone("UTC-8", -8*3600)
	// 36749bc's commit time, worked out by hand: 2026-12-13 16:45:17 in UTC-8.
	const stamp = "1797209117"
	cases := []struct {
		name, ver, stamp string
		info             *debug.BuildInfo
		release          bool
		want             string
	}{
		{"prerelease", "1.0.0-alpha.1", stamp, nil, false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"prerelease stamped as release keeps the date", "1.0.0-alpha.1", stamp, nil, true, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"release drops the date", "1.0.0", stamp, nil, true, "tuksnap v1.0.0 build dgk5d"},
		{"unstamped release version keeps the date", "1.0.0", stamp, nil, false, "tuksnap v1.0.0 build dgk5d (2026-12-13)"},
		{"no time at all", "1.0.0-alpha.1", "", nil, false, "tuksnap v1.0.0-alpha.1"},
		{"no time, empty info", "1.0.0-alpha.1", "", &debug.BuildInfo{}, false, "tuksnap v1.0.0-alpha.1"},
		{"vcs.time when no stamp", "1.0.0-alpha.1", "", vcsInfo("2026-12-14T00:45:17Z"), false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"stamp beats vcs.time", "1.0.0-alpha.1", stamp, vcsInfo("2027-06-01T12:00:00Z"), false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"bad stamp falls back to vcs.time", "1.0.0-alpha.1", "yesterday", vcsInfo("2026-12-14T00:45:17Z"), false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"pre-2000 stamp falls back", "1.0.0-alpha.1", "12345", vcsInfo("2026-12-14T00:45:17Z"), false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
		{"02:00 UTC is the day before in UTC-8", "1.0.0-alpha.1", "", vcsInfo("2026-12-14T02:00:00Z"), false, "tuksnap v1.0.0-alpha.1 build dgk7r (2026-12-13)"},
		{"leading v isn't doubled", "v1.0.0-alpha.1", stamp, nil, false, "tuksnap v1.0.0-alpha.1 build dgk5d (2026-12-13)"},
	}
	for _, c := range cases {
		if got := versionLine(c.ver, c.stamp, c.info, c.release, pst); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// [dgk5v]
func TestVersionFile(t *testing.T) {
	re := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	if v := strings.TrimSuffix(versionFile, "\n"); !re.MatchString(v) {
		t.Errorf("version.txt is %q, want X.Y.Z[-pre] on one line, no v", versionFile)
	}
	if version != strings.TrimSuffix(versionFile, "\n") {
		t.Errorf("version %q doesn't match version.txt %q", version, versionFile)
	}
}

// [dgk5w]
func TestBuiltVersion(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go on PATH, so the build can't be checked")
	}
	out, err := exec.Command("git", "log", "-1", "--format=%ct").Output()
	if err != nil {
		t.Skip("no git or no checkout, so a plain build has no commit time")
	}
	secs, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		t.Fatalf("git log gave %q", out)
	}
	commit := time.Unix(secs, 0)
	bin := filepath.Join(t.TempDir(), "tuksnap")
	build := exec.Command(goBin, "build", "-buildvcs=true", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if msg, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, msg)
	}
	got, err := exec.Command(bin, "--version").Output()
	if err != nil {
		t.Fatalf("tuksnap --version: %v", err)
	}
	want := "tuksnap v" + version + " build " + buildinfo.BuildNumber(commit) + " (" + commit.Local().Format("2006-01-02") + ")\n" + copyrightLine + "\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Builds a copy of the module stamped the way a release is, so -X still sets buildEpoch and releaseBuild.
// [dgk60]
func TestStampedBuild(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go on PATH, so the build can't be checked")
	}
	src, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod := t.TempDir()
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(mod, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(mod, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	const stamp = "1797209117"
	day := time.Unix(1797209117, 0).Local().Format("2006-01-02")
	build := func(ver, ldflags string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(mod, "cmd", "tuksnap", "version.txt"), []byte(ver+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(t.TempDir(), "tuksnap")
		cmd := exec.Command(goBin, "build", "-buildvcs=false", "-ldflags", ldflags, "-o", bin, "./cmd/tuksnap")
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, msg)
		}
		out, err := exec.Command(bin, "--version").Output()
		if err != nil {
			t.Fatalf("tuksnap --version: %v", err)
		}
		return strings.TrimSuffix(string(out), "\n"+copyrightLine+"\n")
	}
	cases := []struct{ name, ver, ldflags, want string }{
		{"release", "1.0.0", "-X main.buildEpoch=" + stamp + " -X main.releaseBuild=yes", "tuksnap v1.0.0 build dgk5d"},
		{"release version, not stamped as one", "1.0.0", "-X main.buildEpoch=" + stamp, "tuksnap v1.0.0 build dgk5d (" + day + ")"},
		{"prerelease stamped as release", "1.0.0-alpha.1", "-X main.buildEpoch=" + stamp + " -X main.releaseBuild=yes", "tuksnap v1.0.0-alpha.1 build dgk5d (" + day + ")"},
		{"no stamp and no vcs", "1.0.0-alpha.1", "", "tuksnap v1.0.0-alpha.1"},
	}
	for _, c := range cases {
		if got := build(c.ver, c.ldflags); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

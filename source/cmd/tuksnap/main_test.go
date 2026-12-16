package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

// checkSpacing checks for a blank line between parts, never 2 in a row, and a blank last line except after --version. See Output in design.md.
func checkSpacing(t *testing.T, name, out string, isVersion bool) {
	t.Helper()
	if strings.Contains(out, "\n\n\n") {
		t.Errorf("%s: 2 blank lines in a row:\n%s", name, out)
	}
	if strings.HasPrefix(out, "\n") {
		t.Errorf("%s: starts with a blank line", name)
	}
	if isVersion {
		if !strings.HasSuffix(out, "\n") || strings.HasSuffix(out, "\n\n") {
			t.Errorf("%s: --version should end on its last line, with no blank line after:\n%q", name, out)
		}
	} else if !strings.HasSuffix(out, "\n\n") {
		t.Errorf("%s: should end with a blank line:\n%q", name, out)
	}
}

// [dgk5x]
func TestRun(t *testing.T) {
	const bad = "" // this case exits 2 with an error on stderr, since 2026121316111049
	about := aboutText()
	ver := versionText() + "\n" + copyrightLine + "\n"
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, helpText},
		{[]string{"-h"}, helpText},
		{[]string{"--h"}, helpText},
		{[]string{"-help"}, helpText},
		{[]string{"list", "--help"}, helpText},
		{[]string{"rollback", "tank/home@x", "--help"}, helpText},
		{[]string{"delete", "--bogus", "--help"}, helpText},
		{[]string{"--about"}, about},
		{[]string{"-about"}, about},
		{[]string{"delete", "--donate"}, donateText},
		{[]string{"-donate"}, donateText},
		{[]string{"-version"}, ver},
		{[]string{"--version"}, ver},
		{[]string{"create", "--version"}, ver},
		{[]string{"--about", "--help"}, about},
		{[]string{"--config=x", "--help"}, helpText},
		{[]string{"-v"}, bad},
		{[]string{"--verbose", "list"}, emptyListText([]string{"list"})},
		{[]string{"--", "--help"}, bad},
		{[]string{"--config", "--help"}, bad},
		{[]string{"-config", "--about", "list"}, emptyListText([]string{"list"})},
		{[]string{"list", "--inc-glob", "--version"}, emptyListText([]string{"list"})},
		{[]string{"list", "--exclude-r", "--donate"}, emptyListText([]string{"list"})},
		{[]string{"list", "--older-than", "--help", "--about"}, about},
		{[]string{"-"}, bad},
		{[]string{"---help"}, bad},
		{[]string{"--HELP"}, bad},
		{[]string{"help"}, bad},
		{nil, bad},
	}
	for _, c := range cases {
		name := strings.Join(c.args, " ")
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if c.want == bad {
			if code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "tuksnap: ") {
				t.Errorf("%q: exit %d, stdout %q, stderr %q, want exit 2 and an error", name, code, stdout.String(), stderr.String())
			}
			checkSpacing(t, name, stderr.String(), false)
			continue
		}
		if code != 0 {
			t.Errorf("%q: exit %d, want 0", name, code)
		}
		if stderr.Len() != 0 {
			t.Errorf("%q: stderr %q, want nothing", name, stderr.String())
		}
		if stdout.String() != c.want {
			t.Errorf("%q: got\n%s\nwant\n%s", name, stdout.String(), c.want)
		}
		checkSpacing(t, name, stdout.String(), c.want == ver)
	}
}

// [dgk5y]
func TestTextsHaveTheirParts(t *testing.T) {
	for _, s := range []string{"auto", "create", "list", "delete", "prune", "rollback", "install, uninstall", "--dry-run", "--yes", "--quiet", "--verbose", "--vv", "--config", "--about", "--donate", "--explain", "--all", "--not", "--begin-gr[ou]p", "--force"} {
		if !strings.Contains(helpText, s) {
			t.Errorf("help doesn't mention %q", s)
		}
	}
	for _, s := range []string{versionText(), "https://github.com/tukzedo/tuksnap", copyrightLine, "GPL v2.0 or later"} {
		if !strings.Contains(aboutText(), s) {
			t.Errorf("about doesn't have %q", s)
		}
	}
	if !strings.Contains(donateText, "https://github.com/sponsors/t00mietum") {
		t.Error("donate doesn't name GitHub Sponsors")
	}
}

// [dgk5z]
func TestInfoOptionEdges(t *testing.T) {
	ver := versionText() + "\n" + copyrightLine + "\n"
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--config", "--", "--help"}, helpText},
		{[]string{"list", "--larger-than", "5GB", "--donate"}, donateText},
		{[]string{"list", "[", "--help", "]"}, helpText},
		{[]string{"list", "--begin-group", "--about"}, aboutText()},
		{[]string{"list", "-i", "--version"}, ver},
		{[]string{"list", "--not", "--donate"}, donateText},
		{[]string{"list", "--include-regex", "--help", "--version"}, ver},
		{[]string{"list", "--inc-g", "x", "--help"}, helpText},
		{[]string{"list", "-older-than=1d", "--help"}, helpText},
		{[]string{"--help", "--about"}, helpText},
		{[]string{"list", "--config"}, ""},
		{[]string{"list", "--smaller-than"}, ""},
	}
	for _, c := range cases {
		name := strings.Join(c.args, " ")
		var stdout, stderr bytes.Buffer
		if c.want == "" { // a missing value is an error since 2026121316111049
			if code := run(c.args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
				t.Errorf("%q: exit %d, stdout %q, stderr %q, want exit 2 and an error", name, code, stdout.String(), stderr.String())
			}
			continue
		}
		if code := run(c.args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Errorf("%q: exit %d, stderr %q", name, code, stderr.String())
		}
		if stdout.String() != c.want {
			t.Errorf("%q: got\n%s\nwant\n%s", name, stdout.String(), c.want)
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// [dgmhs] A failed write exits non-zero, as coreutils do, rather than 0 with nothing printed.
func TestWriteErrors(t *testing.T) {
	lines := [][]string{{"--help"}, {"--version"}, {"--about"}, {"--donate"}, {"list"}, {"list", "--inc", "a", "--explain"}}
	for _, args := range lines {
		name := strings.Join(args, " ")
		var stderr bytes.Buffer
		if code := run(args, failWriter{}, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "tuksnap: can't write the output: no space left on device.") {
			t.Errorf("%q to a full stdout: exit %d, stderr %q, want exit 1 and an error", name, code, stderr.String())
		}
		checkSpacing(t, name, stderr.String(), false)
		if code := run(args, failWriter{}, failWriter{}); code != 1 {
			t.Errorf("%q with both full: exit %d, want 1", name, code)
		}
		var stdout bytes.Buffer
		if code := run(args, &stdout, failWriter{}); code != 0 || stdout.Len() == 0 {
			t.Errorf("%q with only stderr full: exit %d, want 0 and the output", name, code)
		}
	}
	var stdout bytes.Buffer
	if code := run([]string{"--bogus"}, &stdout, failWriter{}); code != 2 || stdout.Len() != 0 {
		t.Errorf("a bad argument with a full stderr: exit %d, want 2", code)
	}
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Logf("no /dev/full, skipped the real file: %v", err)
		return
	}
	defer func() { _ = full.Close() }()
	var stderr bytes.Buffer
	if code := run([]string{"--help"}, full, &stderr); code != 1 || !strings.Contains(stderr.String(), "no space left on device") {
		t.Errorf("--help > /dev/full: exit %d, stderr %q, want exit 1 and an error", code, stderr.String())
	}
}

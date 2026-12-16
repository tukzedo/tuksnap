package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// [dgmj4] install and uninstall --dry-run print the cron block or its markers, never touch crontab, and without --dry-run still aren't built.
func TestCronDryRun(t *testing.T) {
	// It's spelled out rather than built from the constants, so a change to the block shows up here.
	const block = "# BEGIN tuksnap\n# Added by tuksnap install. tuksnap uninstall removes everything from BEGIN to END.\n0,15,30,45 * * * * /usr/local/sbin/tuksnap auto --quiet\n# END tuksnap\n"
	const noRead = "A dry run doesn't read the crontab, since that needs root.\n\n"
	wantInstall := "Would add these lines to root's crontab, unless they're there already:\n\n" + block + "\n" + noRead
	wantUninstall := "Would remove these lines from root's crontab, with everything between them, if they're there:\n\n# BEGIN tuksnap\n# END tuksnap\n\n" + noRead

	// Anything that could read or write a crontab logs to the touched file, but that file has to stay missing.
	bin := t.TempDir()
	touched := filepath.Join(bin, "touched")
	for _, name := range []string{"crontab", "sudo", "su", "doas"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + touched + "'\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	cases := []struct {
		line string
		want string
	}{
		{"install --dry-run", wantInstall},
		{"install -n", wantInstall},
		{"-n install", wantInstall},
		{"install -dry-run --quiet", wantInstall},
		{"install -n -y --vv", wantInstall},
		{"uninstall --dry-run", wantUninstall},
		{"uninstall -n --quiet", wantUninstall},
		{"--dry-run uninstall -y", wantUninstall},
		{"install", notYetText},
		{"install -y", notYetText},
		{"uninstall", notYetText},
		{"uninstall --quiet -y", notYetText},
		{"install -n --help", helpText},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		code := run(strings.Fields(c.line), &stdout, &stderr)
		if code != 0 || stderr.Len() != 0 || stdout.String() != c.want {
			t.Errorf("%q: exit %d, stderr %q, got\n%s\nwant\n%s", c.line, code, stderr.String(), stdout.String(), c.want)
		}
		checkSpacing(t, c.line, stdout.String(), false)
	}

	for _, line := range []string{"install -n tank", "uninstall --dry-run -- x", "install -n --explain"} {
		var stdout, stderr bytes.Buffer
		if code := run(strings.Fields(line), &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%q: exit %d, stdout %q, want exit 2 and an error", line, code, stdout.String())
		}
	}

	for _, line := range []string{"install -n", "uninstall -n"} {
		var stderr bytes.Buffer
		if code := run(strings.Fields(line), failWriter{}, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "tuksnap: can't write the output:") {
			t.Errorf("%q to a full stdout: exit %d, stderr %q, want exit 1 and an error", line, code, stderr.String())
		}
	}

	if b, err := os.ReadFile(touched); err == nil {
		t.Errorf("a dry run ran a crontab or root tool:\n%s", b)
	}
}

// [dgmj7] The block in design.md's Cron entry is the one install writes, so the 2 can't drift apart.
func TestCronBlockMatchesDesign(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "project", "design.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(b), "\n### Cron entry\n")
	if !found {
		t.Fatal("design.md has no Cron entry heading")
	}
	section, _, _ = strings.Cut(section, "\n### ")
	_, fenced, found := strings.Cut(section, "~~~text\n")
	if !found {
		t.Fatal("Cron entry in design.md has no text block")
	}
	fenced, _, found = strings.Cut(fenced, "~~~")
	if !found {
		t.Fatal("Cron entry's text block in design.md isn't closed")
	}
	var got strings.Builder
	for _, line := range strings.SplitAfter(fenced, "\n") {
		got.WriteString(strings.TrimLeft(line, "\t"))
	}
	if got.String() != cronBlock {
		t.Errorf("design.md's block:\n%s\ncronBlock:\n%s", got.String(), cronBlock)
	}
}

// [dgmj8] Only install and uninstall print cron lines on a dry run. Each command runs with the least it needs, and a new one fails here until it's added.
func TestCronTextOnlyOnInstall(t *testing.T) {
	lines := map[string]string{
		"auto":      "auto -n",
		"create":    "create -n --all",
		"list":      "list -n",
		"delete":    "delete -n --all",
		"prune":     "prune -n",
		"rollback":  "rollback -n tank@x",
		"install":   "install -n",
		"uninstall": "uninstall -n",
	}
	for command := range commands {
		line, ok := lines[command]
		if !ok {
			t.Errorf("%s has no line here", command)
			continue
		}
		var stdout, stderr bytes.Buffer
		if code := run(strings.Fields(line), &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Errorf("%q: exit %d, stderr %q", line, code, stderr.String())
		}
		cron := strings.Contains(stdout.String(), cronBegin) || strings.Contains(stdout.String(), "crontab")
		if want := command == "install" || command == "uninstall"; cron != want {
			t.Errorf("%q: printed cron lines %v, want %v:\n%s", line, cron, want, stdout.String())
		}
	}
}

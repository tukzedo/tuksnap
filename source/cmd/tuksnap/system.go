package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// What a run reads from the machine. Tests swap in one with stand-in commands, so the real zfs and btrfs never run.
type system struct {
	dirs      []string // where a command is looked for, in order
	env       []string // added to each command's environment, after LC_ALL=C
	mountinfo string   // a file that isn't there reads as no mounts
	sysfs     string   // Btrfs's folder in sysfs, "" for none
	now       time.Time
	loc       *time.Location
}

// A package variable so TestMain can hand every test an empty system.
var newSystem = realSystem

// Cron's PATH is short, so the sbin folders are searched too. See Constraints and assumptions in design.md.
func realSystem() *system {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	dirs = append(dirs, "/sbin", "/usr/sbin", "/usr/local/sbin")
	return &system{dirs: dirs, mountinfo: "/proc/self/mountinfo", sysfs: "/sys/fs/btrfs", now: time.Now(), loc: time.Local}
}

var errNotInstalled = errors.New("isn't installed")

type command struct {
	name string
	args []string
}

// As it would be typed in a POSIX shell, quoting only what a shell would read.
func (c command) String() string {
	parts := []string{c.name}
	for _, a := range c.args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("@%+=:,./_-", r)
	}
	for _, r := range s {
		if !plain(r) {
			return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	return s
}

// This searches only sys.dirs and never uses exec.LookPath, so a test's stand-in is the only one found. A relative folder is skipped, since exec would look the name up again from it, which is unsafe as root.
func (sys *system) look(name string) (string, bool) {
	for _, d := range sys.dirs {
		if !filepath.IsAbs(d) {
			continue
		}
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return p, true
		}
	}
	return "", false
}

// Stdout of the command. A failure gives the first line of stderr.
func (sys *system) output(c command) (string, error) {
	p, ok := sys.look(c.name)
	if !ok {
		return "", errNotInstalled
	}
	cmd := exec.Command(p, c.args...)
	// LC_ALL=C keeps times and messages in one form.
	cmd.Env = append(append(os.Environ(), "LC_ALL=C"), sys.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(strings.TrimRight(msg, "."))
	}
	return stdout.String(), nil
}

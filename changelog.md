<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD033 -- No inline html -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

# Changelog

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

<!--
## TEMPLATE_vNEXT - DATE

### Notes

### Added

### Changed

### Removed

### Other work

-->

## v1.0.0-alpha.1 - 2026-12-15

### Notes

- This is the first prerelease, with builds for Linux on x86_64 and arm64. `list` works - but for now, `create`, `install`, and `uninstall` only do a dry run. The other commands check their arguments and then state that they aren't built yet.

### Added

- Every command takes `--version`, `--help`, `--about`, and `--donate`.

- tuksnap parses every command and option, even the ones that aren't built yet. When one is wrong or doesn't make sense with another, tuksnap prints an error and exits with a code other than 0.

- Filters are read from left to right. `--inc` adds snapshots and `--exc` takes them away, but age, size, and `[ ]` groups keep only the ones that match. There are also `-o`, `-a`, `--not`, `--all`, `-i`, `--match`, and `--type`. `--explain` prints the filters one per line, so the grouping can be checked before anything runs.

- `list` shows the snapshots on ZFS and Btrfs. They're picked with targets, `-r`, and filters. The output is a table by default, or names only with `--names`, or JSON with `--json`. On Btrfs, a snapshot's size is shown only when full quotas are on. `list --dry-run` prints the `zfs` and `btrfs` commands without running them.

- On ZFS, `create --dry-run` prints the `zfs snapshot` command it would run, with the new snapshot names in it.

- There's a dry run for `install` and `uninstall` too. It prints the lines that would be added to root's crontab, or removed from it.

- `install.bash` downloads the newest release and installs it to `/usr/local/sbin`. It checks the download's sha256 first, and asks before it changes anything.

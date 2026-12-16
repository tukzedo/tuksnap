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

- The first prerelease, for Linux on x86_64 and arm64. `list` works, and `create`, `install`, and `uninstall` have a dry run. The other commands check their arguments, then say they aren't built yet.

### Added

- Every command takes `--version`, `--help`, `--about`, and `--donate`. The version is 1.0.0-alpha.1.

- Every command and option in the design is parsed and checked against the others. A bad one prints an error and exits with a code other than 0.

- Filters are read left to right. `--inc` adds, `--exc` takes away, and ages, sizes, and `[ ]` groups keep only what matches. `-o`, `-a`, `--not`, `--all`, `-i`, `--match`, and `--type` work too, and `--explain` prints each filter on its own line.

- `list` shows the snapshots on ZFS and Btrfs, picked by targets, `-r`, and filters. It prints a table, or names only with `--names`, or JSON with `--json`. On Btrfs, a snapshot's size comes from quotas when they're on. `list --dry-run` prints the `zfs` and `btrfs` commands without running them.

- `create --dry-run` prints the `zfs snapshot` command it would run, with the new snapshot names, on ZFS datasets.

- `install --dry-run` and `uninstall --dry-run` print the crontab lines.

- `install.bash` installs tuksnap with one command. It checks the download's sha256 and asks before it changes anything.

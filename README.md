<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD033 -- No inline html -->
<!-- markdownlint-disable MD055 -- Table pipe style [Expected: leading_and_trailing; Actual: leading_only; Missing trailing pipe] -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

<!-- TOC ignore:true -->
# tuksnap

![Status: design](https://img.shields.io/badge/status-design-lightgrey) ![Go version](https://img.shields.io/github/go-mod/go-version/tukzedo/tuksnap?filename=source%2Fgo.mod) [![License: LGPL-2.1-or-later](https://img.shields.io/badge/license-LGPL--2.1--or--later-blue)](license.txt)

<!-- ![Release](https://img.shields.io/github/v/release/tukzedo/tuksnap?include_prereleases) -->

tuksnap takes ZFS and Btrfs snapshots on a schedule from one cron entry, and prunes them on a grandfather-father-son plan. It also lists, creates, deletes, and rolls back snapshots by hand, with filters that pick which ones. Rolling back to a snapshot is instant, where a restore from a backup can take hours or days.

It's written in Go, and it's part of [tukzedo](https://github.com/tukzedo/tukzedo-linux). A dataset's snapshots will look like this, with one hand-named one at the end:

~~~text
tank/home@0s7k7zg_20261101-000000_utcm0700_tuksnap_monthly
tank/home@0s7kakw_20261101-004500_utcm0700_tuksnap_frequent
tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly
tank/home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly
tank/home@0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade
~~~

<!-- TOC ignore:true -->
## Table of contents

<!-- TOC -->

- [Status](#status)
- [Is this for you](#is-this-for-you)
- [Snapshots and backups](#snapshots-and-backups)
- [What it'll do](#what-itll-do)
	- [Automatic snapshots](#automatic-snapshots)
	- [Filters](#filters)
	- [Manual delete](#manual-delete)
	- [Snapshot names](#snapshot-names)
- [Usage](#usage)
- [Installation](#installation)
	- [DIY](#diy)
- [Set up development environment](#set-up-development-environment)
- [Support](#support)
- [Copyright and license](#copyright-and-license)

<!-- /TOC -->

## Status

Nothing works yet. The design is in [project/design.md](project/design.md), and it's still a draft. The rest of this page is what version 1 will do.

The first release candidate is planned for Linux on Intel. FreeBSD, ARM, illumos, and macOS come after that.

## Is this for you

- You run ZFS, Btrfs, or both, and want one tool with the same options on each.

- You'd rather not set up systemd timers, or a cron entry for every schedule. tuksnap needs one line in root's crontab.

- You clean up old snapshots by hand, and want to see the list with warnings before anything gets deleted.

- An older tool left a pile of snapshots behind, and you want them gone by a rule instead of one at a time.

It doesn't copy snapshots to another pool or host, so for that look at syncoid or btrbk. If you're only on Btrfs and want your snapshots in the boot menu, Snapper does that and tuksnap won't.

## Snapshots and backups

Say a huge folder gets deleted by accident. A restore from an offsite or cloud backup can take days or weeks, and one from a backup on the LAN can still take hours or days. A restore from a snapshot is instant.

- Rolling back to a snapshot, or making a clone of one, takes a second no matter how big the data is. Nothing gets copied, because the snapshot's blocks are already on the disk.

- Taking a snapshot is instant too, and it doesn't use any space until files change. So they can be taken every 15 minutes, where most backups run once a day. A mistake costs 15 minutes of work at most.

- A rollback throws away everything written after the snapshot. To get one folder back without losing other work, copy it out of the snapshot instead. That's a normal copy from the same disk, which is still a lot faster than pulling it over a network.

Snapshots don't replace backups, though. They're on the same disks as the data, so a dead pool or a stolen machine takes them along with everything else.

## What it'll do

### Automatic snapshots

- One cron entry runs `tuksnap auto` every 15 minutes. `tuksnap install` adds it to root's crontab, and `uninstall` takes it out again.

- Each run takes one snapshot of each target in the config. It's named for the longest period that it's the first snapshot in, so the first run of a month is `monthly` and most runs are `frequent`. That way there are never 5 snapshots of the same moment at midnight on the first.

- Then it prunes. By default a target keeps 4 frequent, 24 hourly, 31 daily, 8 weekly, and 12 monthly snapshots, which are zfs-auto-snapshot's numbers. A monthly snapshot counts as one of the daily ones too.

- Pruning only looks at names in its own form. A snapshot taken by hand or by another tool is left alone, unless a prune rule in the config names it.

- The newest snapshot of a target is never pruned. A snapshot with a hold or a clone is skipped.

- On Btrfs the snapshots are read-only, and go in a `bsnaps` folder with one folder per subvolume.

### Filters

`list`, `delete`, and the config's prune rules all take the same filters. Each one narrows what the one before it left, so a list can be trimmed down a step at a time.

~~~bash
tuksnap list tank --inc '*_zfs-auto-snap_*' --older-than 60d --exc '*keep*'
~~~

They pick by name, with a wildcard or a regex, and by age or size. `--and` and `--or` join groups of filters, and a level such as `--or2` works like parentheses. `--explain` prints the filters with the parentheses written in, so a delete can be checked before it runs.

### Manual delete

- `delete` shows what it'll delete, how many, the oldest and newest, and how much space that frees. Then it asks.

- It warns about a snapshot that looks out of place, such as one hand-named snapshot among 200 automatic ones, one made in the last hour, or the last one a dataset has.

- Only `--yes` skips the question, and `--quiet` still asks.

- `--dry-run` works on every command. It prints the `zfs` or `btrfs` commands instead of running them.

### Snapshot names

~~~text
<key>_<YYYYmmDD-HHMMSS>_utc<m|p><HHMM>_<label>
~~~

- The key is the seconds since 2000 in UTC, in base 32. It keeps names in the order they were taken, even when daylight saving ends and an hour repeats.

- The date and time are local so they're easy to read, and the offset says how far that is from UTC. `utcm0800` is 8 hours behind.

- The label is `tuksnap_` and the frequency, or else the description given to `create`.

## Usage

| Command                | What it does
| :---                   | :---
| `auto`                 | Takes the scheduled snapshots, then prunes. Cron runs this one.
| `create`               | Takes a snapshot now, with an optional description.
| `list`                 | Lists snapshots.
| `delete`               | Deletes the snapshots that the filters pick, after a preview.
| `prune`                | Runs the retention plan and the config's prune rules now.
| `rollback`             | Rolls a dataset back to a snapshot.
| `install`, `uninstall` | Adds or removes the cron entry.

An argument without a dash names what to work on, such as a pool, a dataset, or a Btrfs mount point. `list`, `delete`, and `rollback` work on any snapshot, whoever made it.

The config is `/etc/tuksnap/config.shcl`. `auto` and `prune` need it, and the other commands work without one.

## Installation

There's no release yet. Once there is, packages and an install script will be on the [releases page](https://github.com/tukzedo/tuksnap/releases).

### DIY

~~~bash
cd source
CGO_ENABLED=0 go build -o tuksnap .
sudo install -m 0755 tuksnap /usr/local/sbin/
~~~

It builds, but it doesn't do anything yet.

## Set up development environment

- Go, at the version in `.go-version`. It's built without cgo, so it doesn't need a C compiler.

- shellcheck, for the scripts under `cicd/`.

- `zfs` and `zpool`, or `btrfs`, to run it for real. Anything that changes a snapshot needs root.

~~~bash
cicd/lint.bash
(cd source && go test ./...)
~~~

`cicd/lint.bash` runs gofmt, `go vet`, and shellcheck. Work is done on `dev`, and releases are merged into `main`.

## Support

If tuksnap is useful to you, you can support its development through [GitHub Sponsors](https://github.com/sponsors/t00mietum).

## Copyright and license

> Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)<br>
> Licensed under [GNU LGPL v2.1 or later](https://spdx.org/licenses/LGPL-2.1-or-later.html) license. No warranty. See `license.txt`.

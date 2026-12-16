<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD033 -- No inline html -->
<!-- markdownlint-disable MD055 -- Table pipe style [Expected: leading_and_trailing; Actual: leading_only; Missing trailing pipe] -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

<!-- TOC ignore:true -->
# tuksnap

[![Latest release](https://img.shields.io/github/v/release/tukzedo/tuksnap?include_prereleases&sort=semver)](https://github.com/tukzedo/tuksnap/releases) ![Status: alpha](https://img.shields.io/badge/status-alpha-orange) ![Go version](https://img.shields.io/github/go-mod/go-version/tukzedo/tuksnap?filename=source%2Fgo.mod) [![License: GPL-2.0-or-later](https://img.shields.io/badge/license-GPL--2.0--or--later-blue)](license.txt)

Manages ZFS and/or Btrfs snapshots on a schedule, and prunes them on a standard 'GFS' plan. You can also list, create, delete, and roll back snapshots by hand, with filters. Rolling back to a snapshot is instant, where a restore from a backup can take hours or days.

It's written in Go, and it's part of [tukzedo](https://github.com/tukzedo/tukzedo-linux) (but designed to be a fully standalone utility).

A dataset's snapshots will look like this (with one manually created one at the end):

~~~text
tank/home@0s7k7zg_20261101-000000_utcm0700_tuksnap_monthly
tank/home@0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly
tank/home@0s7ke4c_20261101-014500_utcm0700_tuksnap_frequent
tank/home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly
tank/home@0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade
~~~

<!-- TOC ignore:true -->
## Table of contents

<!-- TOC -->

- [Status](#status)
- [Is this for you](#is-this-for-you)
- [Snapshots vs backups](#snapshots-vs-backups)
- [The Modern Backups Rule of 3.5](#the-modern-backups-rule-of-35)
- [What tuksnap does](#what-tuksnap-does)
	- [Automatic snapshots](#automatic-snapshots)
	- [Filters](#filters)
	- [Manual delete](#manual-delete)
	- [Snapshot names](#snapshot-names)
- [Usage](#usage)
- [Installation](#installation)
	- [Direct stable and dev install scripts](#direct-stable-and-dev-install-scripts)
	- [DIY](#diy)
- [Set up development environment](#set-up-development-environment)
- [Support](#support)
- [Copyright and license](#copyright-and-license)

<!-- /TOC -->

## Status

The design is in [project/design.md](project/design.md), and it's still a draft. The rest of this page is what v1.0.0 *will* do.

v1.0.0-alpha.1 lists snapshots on ZFS and Btrfs, and has a dry run of `create`, `install`, and `uninstall`. The other commands aren't built yet.

The first release candidate is planned for Linux on Intel. macOS, FreeBSD, and illumos will come after that. (All on x86_64 and ARM64.)

## Is this for you

- You run ZFS and/or Btrfs, and want one dead-simple, reliable tool with the same options on each.

- You'd rather not fuss with systemd timers, or a cron entry for every schedule. tuksnap needs one line in root's crontab.

- You like to clean up old snapshots by hand, and want to see the list with warnings before anything gets deleted.

- An older tool left a pile of snapshots behind, and you want them gone by powerful yet simple filtering rules, instead of one at a time.

## Snapshots vs backups

This heading is deliberate clickbait. It's not a "vs" thing. They are both important, but in very different and 100% complementary ways.

Complementary advantages of backups over snapshots:

- Offsite storage (in the case of cloud and/or WAN backups). This is crucial - e.g. in the case of a building fire, natural disaster, and/or theft.

- Protects against catastrophic hardware failure.

- An additional failsafe. (E.g. what if you temporarily disable auto-snapshots, but forget to reenable them?)

Complementary advantages of snapshots over backups:

- The single largest cause of data loss is accidental deletion due to user error. Recovering from that via cloud backup can be extremely time-consuming and possibly expensive. (Especially if your cloud backups are managed by your employer.) Frequent automatic snapshots are hands-down the best protection against that.

- Instant recovery of ginormous folders or whole arrays. Say you run `rm -rf` on the wrong folder. A restore from a cloud backup could take days, weeks, or even months; a restore from a local network backup can still take hours or days. A restore from a snapshot is instant.

- Rolling back to a snapshot while keeping a "just-in-case" clone of the latest state takes a second no matter how big the data is. Nothing gets copied, because the snapshot's blocks are already on the disk.

- Taking frequent snapshots consumes almost no CPU, memory, disk I/O, or time - and it doesn't use any extra space until files change.
	- Backups can be long jobs that consume substantial CPU, disk, and network resources.
	- Native filesystem utilities like `zfs send` are usually much cheaper, but can still consume non-trivial disk and network resources.

## The Modern Backups Rule of 3.5

GFS-rotated snapshots fit into an even more robust version of the old "Backups Rule of Three", dubbed here the "Modern Backups Rule of 3.5":

- 1: Your regular live data, on a ZFS or Btrfs drive with checksum verification. (Bonus points if on hardware-level redundancy with self-healing.)

- 1.5: Automatic frequent snapshots for everyday instant recovery from the most common cause of data loss (at about 34%): accidental deletion due to user error.

- 2: Backup to a different kind of filesystem over LAN; exact live copies via snapshotted mirroring.

	- Using different filesystem tech - e.g. ZFS to Btrfs, or vice versa. That's to avoid potential simultaneous bugs in the same version of the same filesystem, and to average out the inherent flaws in both.
	- Using different array configurations - e.g. mirrored to parity, or vice versa. (ZFS has great parity RAID, and Btrfs has arguably superior pseudo-mirroring options.) That's to average out the pros/cons of each type.
	- Note: You lose the ability to use better/faster tools like `zfs send` and instead have to use something more resource-intensive like `rsync`. But the tradeoffs are arguably worth it.

- 3: Cloud backup of your live system and/or, better yet, your central LAN backup target.

## What tuksnap does

### Automatic snapshots

- A single cron entry runs `tuksnap auto` every 15 minutes. `sudo tuksnap install` adds it to root's crontab, and `uninstall` takes it out again.

- Each run takes one snapshot of each target in the config. A snapshot is named for the longest period it's the first snapshot in, so the first snapshot of a month is `monthly`, and most are `frequent`.

- Then it prunes. By default a target keeps 9 frequent, 25 hourly, 32 daily, 5 weekly, 13 monthly, 0 quarterly, and 1 yearly snapshots.

- Only snapshots with names in tuksnap's own form are pruned. A snapshot that was taken by hand or by another tool is left alone, unless a prune rule in the config names it, or it's manually filtered for.

- The newest snapshot of a target is never pruned. A snapshot with a hold or a clone is skipped.

### Filters

`list`, `delete`, and the config's prune rules all take the same filters. `create` takes the ones that pick by name, in place of targets.

~~~bash
tuksnap list tank --inc '*_zfs-auto-snap_*' --older-than 60d --exc '*keep*'
~~~

The filters pick by name, with a wildcard or a regex, and by age or size. They're read left to right, and each one works on the list so far. `--inc` adds what matches, and `--exc` removes what matches. An age or size filter keeps only what matches, but with `--or` in front it adds what matches. `[` and `]` work like parentheses. `--explain` prints each filter on its own line. Each line starts with the word for what that filter does to the list, such as `add` or `remove`. That way a delete can be checked before it runs.

### Manual delete

- `delete` shows what it'll delete, how many, the oldest and newest, and how much space that frees. Then it asks.

- It warns about a snapshot that looks out of place, such as one snapshot that was named by hand among 200 automatic ones, one that was made in the last hour, or the last one a dataset has.

- Only `--yes` skips the question, so `--quiet` still asks.

- `--dry-run` works on every command. It prints the `zfs` or `btrfs` commands instead of running them. On `install` and `uninstall` it prints the crontab lines.

### Snapshot names

~~~text
<key>_<YYYYmmDD-HHMMSS>_utc<m|p><HHMM>_<label>
~~~

- The key is the number of seconds since the start of 2000 in UTC, and it's written in base 32. Names start with it, so they sort in the order the snapshots were taken, even when daylight saving ends and an hour repeats.

- The date and time are local so they're easy to read, and the offset from UTC is included. `utcm0800` means 8 hours behind UTC (e.g. PST).

- `<label>` is `tuksnap_` and the frequency, or else the description given to `create`.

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

The config is `/etc/tuksnap/config.shcl`. `auto` and `prune` need it, but the other commands work without one.

## Installation

The newest build is on the [releases page](https://github.com/tukzedo/tuksnap/releases), and the script below installs it. There are no packages yet.

### Direct stable and dev install scripts

For Linux, macOS, FreeBSD, and illumos:

~~~bash
bash <(curl -fsSL https://raw.githubusercontent.com/tukzedo/tuksnap/main/install.bash)
~~~

- The script says what it'll do, and asks before changing anything. Pass `--help` for the options.

- It installs to `/usr/local/sbin/tuksnap`, using sudo when not run as root.

### DIY

~~~bash
cd source
CGO_ENABLED=0 go build -o tuksnap ./cmd/tuksnap
sudo install -m 0755 tuksnap /usr/local/sbin/
~~~

So far, tuksnap only lists snapshots, and has a dry run of `create`, `install`, and `uninstall`.

## Set up development environment

- Install the Go version that `.go-version` names. tuksnap is built without cgo, so it doesn't need a C compiler.

- The scripts under `cicd/` are checked with shellcheck, so it has to be installed too.

- `cicd/lint.bash` needs golangci-lint at the version that `cicd/config.bash` sets. `cicd/lint.bash` looks for golangci-lint on PATH and in Go's own bin folders, and fails if it's missing.

- Running tuksnap for real takes `zfs` and `zpool`, or `btrfs`. Anything that changes a snapshot needs root.

~~~bash
cicd/lint.bash
(cd source && go test ./...)
~~~

`cicd/lint.bash` runs gofmt, `go vet`, golangci-lint, and shellcheck. Work is done on `dev`, and releases are merged into `main`.

## Support

If tuksnap is useful to you, you can support its development through [GitHub Sponsors](https://github.com/sponsors/t00mietum).

## Copyright and license

> Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)<br>
> Licensed under [GNU GPL v2.0 or later](https://spdx.org/licenses/GPL-2.0-or-later.html) license. No warranty. See `license.txt`.

<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD033 -- No inline html -->
<!-- markdownlint-disable MD055 -- Table pipe style [Expected: leading_and_trailing; Actual: leading_only; Missing trailing pipe] -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

<!-- TOC ignore:true -->
# Project design

This file has tuksnap's design and requirements, and where it's going. The list of bugs and features before v1.0.0 is in `backlog.md`.

- Status: Draft.

- Started: 2026-12-12.

<!-- TOC ignore:true -->
## Table of contents

<!-- TOC -->

- [Summary](#summary)
- [Background](#background)
- [Goals and non-goals](#goals-and-non-goals)
- [Constraints and assumptions](#constraints-and-assumptions)
- [Requirements](#requirements)
	- [Commands](#commands)
	- [Targets](#targets)
	- [Common options](#common-options)
	- [Filters](#filters)
	- [Manual delete](#manual-delete)
	- [Rollback](#rollback)
	- [Boot environments](#boot-environments)
	- [Snapshot names](#snapshot-names)
	- [Automatic snapshots](#automatic-snapshots)
	- [Automatic pruning](#automatic-pruning)
	- [Cron entry](#cron-entry)
	- [Config file](#config-file)
	- [Other snapshot tools](#other-snapshot-tools)
	- [Output](#output)
- [Architecture](#architecture)
	- [Software stack](#software-stack)
	- [Folder structure](#folder-structure)
	- [Logical code structure](#logical-code-structure)
	- [Data flow](#data-flow)
- [Direction decisions](#direction-decisions)
- [Risks](#risks)
- [Testing](#testing)
- [Plan](#plan)
- [Needs more thought](#needs-more-thought)
- [References](#references)

<!-- /TOC -->

## Summary

tuksnap takes file system snapshots on a schedule and prunes them on a grandfather-father-son plan, so recent history is dense and old history is sparse. It also lists, creates, deletes, and rolls back snapshots by hand, with filters that pick which ones. It works on ZFS and Btrfs, and cron starts it.

## Background

- Today the job is split over several scripts, and each one does part of it:
	- zfs-auto-snapshot makes and prunes ZFS snapshots. It needs a cron entry for each of its 5 labels, and it takes a separate snapshot for each label. At midnight on the first of a month, a dataset gets 5 snapshots of the same moment.
	- The `x9zfs-snap-*` scripts list, create, destroy, and roll back ZFS snapshots by hand. `x9zfs-snap-destroy` has include and exclude filters that narrow the list one step at a time, and it shows the list before it deletes anything.
	- `x9bsnaps_create` and `x9bsnaps_delete` do the same for Btrfs, in a folder layout called bsnaps. The delete script can only pick by age.
	- `zfs-snap-rotate.bash` prunes one stream of snapshots by GFS rules. It only looks at names in its own form, so a snapshot named by hand is never touched.

- These don't have the same options, and there isn't one that works on both file systems.

- Snapper, btrbk, and Timeshift work on Btrfs. sanoid and zfs-auto-snapshot work on ZFS. One that does both, and can also delete by filter, wasn't found.

## Goals and non-goals

- Goals:
	- tuksnap works on ZFS and Btrfs with one set of options, and another snapshot system can be added later.
	- Automatic snapshots and GFS pruning run from one cron entry, so systemd isn't needed.
	- It's safe by default. Automatic pruning only deletes snapshots that tuksnap made, unless a rule in the config names others. A manual delete shows what it'll delete and asks first.
	- Filters are short for the common case, but they can still be nested and joined with `--and` and `--or`.
	- It can run on the same file system as Snapper, zfs-auto-snapshot, sanoid, and similar tools. Those tools don't have to understand its names, and it doesn't break theirs.
	- It works on its own. tuksnap is part of tukzedo, but it doesn't need any other part of tukzedo.
	- It's one static binary for Linux, the BSDs, illumos, and macOS, on Intel and ARM.

- Non-goals:
	- It doesn't replicate. Sending, receiving, and copying snapshots to another pool or host are left to other tools.
	- It isn't a backup. A snapshot on the same disks as the data doesn't survive losing them.
	- It doesn't restore single files or browse what's in a snapshot.
	- It doesn't have a daemon, a database, or a service of its own.
	- Version 1 doesn't manage boot environments. Version 2 does, as [Boot environments](#boot-environments) says.
	- Version 1 doesn't work on other snapshot systems, such as LVM, APFS, and bcachefs.
	- It doesn't run on Windows.

## Constraints and assumptions

- It's written in Go, and the standard library comes first. It's built without cgo, so each platform gets one static binary.

- The file systems are driven through their own commands, which are `zfs`, `zpool`, and `btrfs`.

- Anything that changes a snapshot needs root. Listing works without root where the file system allows it.

- Cron is the only scheduler that's assumed. The entry has to be one that every supported system's cron can read.

- Cron runs a job wiht a short PATH, so the commands are also looked for in `/sbin`, `/usr/sbin`, and `/usr/local/sbin`. A PATH folder that isn't absolute is skipped, since a relative one isn't safe when tuksnap runs as root.

- The config file is shcl, as in the sister projects.

- Btrfs is Linux only. On the BSDs, illumos, and macOS, only ZFS applies.

- Version 1.0.0-rc.1 is for Linux on Intel. The other systems come after it.

- Snapshot counts get large. With the default plan a dataset has up to 85 automatic snapshots, so a pool with 50 datasets has over 4,000. A run has to list them in one call, rather than one call per dataset.

- The file systems limit what's known about space. ZFS reports how much space each snapshot uses by itself. Btrfs reports it only with quotas turned on, and quotas slow some workloads down. Simple quotas don't help. They count an extent against the subvolume that first wrote it, so a snapshot's own count doesn't show what deleting it would free.

## Requirements

### Commands

| Command                | What it does
| :---                   | :---
| `auto`                 | Takes the scheduled snapshots, then prunes. Cron runs this one.
| `create`               | Takes a snapshot now, with an optional description.
| `list`                 | Lists snapshots.
| `delete`               | Deletes the snapshots that the filters pick, after a preview.
| `prune`                | Runs the retention plan and the config's prune rules now.
| `rollback`             | Saves the current state, then rolls a dataset back to an older snapshot.
| `install`, `uninstall` | Adds or removes the cron entry.

- An argument without a dash names what to work on, such as a ZFS dataset, a Btrfs subvolume, or a path. `Targets` has the rules.
	- `create` needs at least one, or name filters in their place. Giving both on one line is an error. `list` and `delete` take any number, and none means all of them.
	- `rollback` takes one, which names the snapshot to go back to. On ZFS that's `pool/dataset@snapshot`. On Btrfs it's `<label>/<subvolume>@<snapshot>`, or the snapshot's path. The label can be left off as `Targets` says.
	- `auto`, `prune`, `install`, and `uninstall` don't take any, since their targets come from the config.
	- An empty one is an error.

- `create --desc[ription][=]TEXT` gives the description. It's an option, since an argument without a dash is a target.

- `list`, `delete`, and `rollback` work on any snapshot, whoever made it.

### Targets

- A ZFS dataset is named as ZFS names it, `pool/dataset`.

- A Btrfs subvolume is named by its file system's label and its path inside the file system, such as `bf7/@home`.
	- The label is the file system's own name. `mkfs.btrfs -L` or `btrfs filesystem label` sets it.
	- A file system without a label can get a name in the config, which works wherever a label does.
	- The label can be left off when the path alone picks one subvolume. `@home` works while only one Btrfs file system has an `@home`. Once 2 have one, a bare `@home` is an error that lists both.
	- On a file system without a label or a name in the config, a subvolume is named by its path alone, such as `@home`.
	- The top level of the file system is named by its label alone, such as `bf7`, as a ZFS pool's top dataset is named by the pool. Without a label or a config name, only a path where it's mounted picks it.
	- Subvolume IDs aren't names, since each file system numbers its own from 256.

- A name that starts with `/` is a path. It picks the ZFS dataset or the Btrfs subvolume that's mounted there, or the Btrfs subvolume at that path.
	- A dataset or subvolume isn't at its mount point when a later mount hides it, on the same point or on a folder above it. Its snapshots aren't at a path under it either.

- A filter pattern follows the same rule. A wildcard pattern that starts with `/` is matched against paths, and any other against names.
	- A regular expression is matched against names.
	- `--match path` makes every pattern after it match paths, wildcards too. `--match name` sets it back.

- `--type zfs` and `--type btrfs` limit what's picked to one kind of file system. `--type all` is the default.
	- It applies to the targets after it, as well as the filters.

- `--type` and `--match` last until they're given again, or to the end of the line, as `-i` does.

- A target is read as typed, and never as a pattern. When nothing has that name, and the name has a `*`, `?`, or `[` in it, the error says to use `--inc`.

- A target is only what it names. `-r` or `--recursive` also takes in what's under every target on the line. It works with `create`, `list`, and `delete`.
	- On ZFS that's the dataset's children. For a snapshot, it's the snapshot with the same name on each child, as `zfs destroy -r` takes it.
	- On Btrfs that's the subvolumes inside the target. A flat layout has its subvolumes side by side, such as `@` and `@home`. There `-r` also takes in the subvolumes whose fstab mount point is under the target's.
	- For a Btrfs snapshot in bsnaps, it's the snapshot with the same name on each of those subvolumes. A snapshot outside bsnaps takes in only itself.
	- For a Btrfs top level, it's every snapshot on the file system, including those whose source is gone, as `zfs list -r` on a pool lists every snapshot in it.
	- `-r` without a target is an error on `create` and `delete`. `list -r` works on everything, as `zfs list -r` does.

- An exact name or path that picks more than one thing is an error, which lists what it picked. A pattern can pick any number, of either kind.
	- Btrfs snapshots can share a name, as a snapshot named `@home@x` outside bsnaps at the top level and a bsnaps snapshot of `@home` do. `list` shows both. The error gives each one's path where it has one, and a path target picks the one that's seen at that path.

### Common options

- `--dry-run`, `--help`, `--yes`, `--version`, `--quiet`, `--verbose`, `--about`, and `--donate` work on every command.

- An option can start with one dash or two. `-h`, `-y`, and `-v` are short for `--help`, `--yes`, and `--verbose`. `-n` is short for `--dry-run`, as in `zfs destroy -n`.

- An option's value can come after `=`, or as the next argument.

- `--verbose` is the default level. `--vv` prints more, and `--quiet` prints only errors and questions.

- `--dry-run` prints the `zfs` and `btrfs` commands it would run, and doesn't change anything. On `install` and `uninstall` it prints the crontab lines, as `Cron entry` says.
	- On `create` it prints one `zfs snapshot` per pool, in the order the pools first appear, with `-r` when it's given. ZFS refuses a call that spans pools. The targets in one pool are taken at the same moment, but targets in different pools aren't. A target is left out when it's named twice. A child target is also left out when it's under another target and `-r` is given, since the `zfs snapshot -r` call on the parent target already includes the child.
	- `create` checks each target with one read-only `zfs list`. A full name over the 255 characters ZFS allows is an error. That goes for each child that `-r` takes in too.

- `--config[=]FILE` reads another config file.

- `--quiet`, `--verbose`, and `--vv` can't go together, and `--config` can be given only once.

### Filters

`list`, `delete`, and the config's prune rules all take the same filter options. `create` takes only the ones that work on names, which are `--inc`, `--exc`, brackets, `--not`, `--or`, `--and`, `--type`, `--match`, and the case options. Age and size describe snapshots, so they're an error on `create`.

- The filter options:
	- `--inc[lude][-g[lob]][=]PATTERN` and `--exc[lude][-g[lob]][=]PATTERN` match a wildcard pattern.
	- `--inc[lude]-r[egex][=]PATTERN` and `--exc[lude]-r[egex][=]PATTERN` match a regular expression.
	- `--older-than[=]AGE` and `--newer-than[=]AGE` take a number and a unit, such as `36h` or `6mon`. The units are `min`, `h`, `d`, `w`, `mon`, and `y`, and the longer forms like `hours` work too. A year is 365.2425 days and a month is a twelfth of that. An age can be at most 292 years.
	- `--larger-than[=]SIZE` and `--smaller-than[=]SIZE` take a number and a unit, such as `500MB` or `2GiB`. `MB` is 1000 times 1000 bytes and `MiB` is 1024 times 1024, as in flisty.
		- A unit can be in any case, and `B` is bytes. A size without a unit is an error.
		- A size option is an error when a snapshot's size isn't known, as on Btrfs without full quotas. The error gives the case for and against turning quotas on. They make sizes known, but they slow every write, and with many snapshots a create or a delete can hang the system.

- The filters are read strictly left to right, and each one works on the list so far. Nothing goes first, the way "and" goes before "or" in find.
	- The list starts empty, and the first filter is an `--inc`, or a bracket that starts with one. When the first filter is anything else, tuksnap starts as if `--inc '*'` came before it.
		- On a line that started that way, a later `--inc` needs `--or` or `--and` in front of it. `--or --inc` adds, and `--and --inc` keeps only what matches. A bare one is an error, since `--exc '*keep*' --inc '*_hourly'` would pick nearly everything.
		- `--all` means the same as `--inc '*'`, and doesn't need quotes.
		- A command that changes something needs an explicit start for its filter list. `delete`, `create`, and a prune rule in the config need a target, or a first filter that's an `--inc`, an `--all`, or a bracket that starts with one. Only `list` starts from everything without a target or a first `--inc`.
		- A bracket with `--not` in front isn't a start, since it doesn't add anything to an empty list.
	- `--inc` adds what matches, and `--exc` removes what matches.
	- An age option, a size option, or a bracket keeps only what matches.
	- `--or` before an age option, a size option, or a bracket makes it add what matches instead.
	- `--and` before an `--inc` makes it keep only what matches. `--inc 'tank/*' --and --inc '*_hourly'` picks the hourly snapshots in `tank`.
	- `--or` before an `--inc` is allowed, and means the same as the `--inc` alone.
	- `--or` and `--and` anywhere else are errors. `--or --exc B` would add everything that doesn't match `B`. That's written `--or [ --inc '*' --exc B ]` instead.
	- `--not` goes before an age option, a size option, or a bracket, and flips what it matches. Before `--inc` or `--exc` it's an error, which names the other option.
	- With `--or`, the order is `--or --not`. `--not --or` is an error.
	- `-o` and `-a` are short for `--or` and `--and`, as in find.
	- `--or` or `--and` on the first filter of a line, or first inside a bracket, is an error, since there's nothing before it to join.
	- Nothing goes between `--or` or `--and`, `--not`, and the filter. `--inc a --or -i --inc b` is an error, but `--inc a -i --or --inc b` works.

- `--inc '*_hourly' --older-than 60d --inc '*_daily'` takes the hourly snapshots and keeps the ones older than 60 days. It then adds every daily snapshot, of any age.

- A pattern is matched against the full name, or the full path when it starts with `/`, as `Targets` says. A wildcard pattern has to match the whole of it, and its `*` matches a `/` too, so `*/home/*` works. A regular expression can match any part of it.
	- A snapshot's name is `pool/dataset@snapshot` on ZFS.
	- On Btrfs it's `<label>/<subvolume>@<snapshot>` for a snapshot in the bsnaps layout, such as `bf7/@home@0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly`. It's split at the last `@`. A snapshot anywhere else is `<label>/<its own path>`.
		- A pattern is matched against the name as `list` prints it. That has the label, or the config's name, whenever the file system has one, so `*@home@*` picks an `@home` on any of them.
	- A snapshot's path is under `.zfs/snapshot/` on ZFS, and it's the snapshot subvolume's path on Btrfs.
		- It's a path where the snapshot can be seen through the mounts. A snapshot doesn't have a path when its dataset isn't mounted, or when a mount hides it everywhere. Its path is then `null` in `--json`.
		- A path pattern can't test a snapshot that doesn't have a path, so a filter with one leaves that snapshot out, whether the filter adds, removes, or keeps. `--not` on a bracket around that filter doesn't put the snapshot back. Only a later filter that adds the snapshot can bring it back, such as an `--inc` that matches its name. So `--exc '/tank/secure/*'` stops a `delete` from taking `tank/secure`'s snapshots while that dataset isn't mounted. That filter also stops the `delete` from taking any other snapshot that doesn't have a path, but `--exc 'tank/secure@*'` doesn't.

- An escape in a wildcard pattern is written as in shcl, with a name between 2 `◉` marks, and the character it names is never a wildcard:
	- `◉STAR◉` is a real `*`. The other names for a pattern are `◉QUESTION_MARK◉`, `◉LEFT_BRACKET◉`, `◉RIGHT_BRACKET◉`, and `◉BACKSLASH◉`, and `◉U+2A◉` names any character by its code.
		- `◉ESCAPE_CHAR◉` is a real `◉`. Any other name is an error, since shcl's other names are for characters a snapshot name can't have.
	- A `\` is plain text, and never escapes.
	- In the config, a pattern with an escape goes in backticks. shcl then passes it on as written, and tuksnap reads the escape.

- `-i` or `--ignore-case` makes the patterns after it ignore case, and `-ni` or `--no-ignore-case` turns that off again. Each one lasts until the other, or to the end of the line. A bracket doesn't change it.

- Age is counted from the time the file system says the snapshot was made, and never from its name.

- `[` and `]` go around filters, and work the way parentheses do in math:
	- Each one is its own argument, with a space on both sides.
	- What's inside is read as a line of its own, and that line starts empty. `--inc A [ --inc B --inc C ]` keeps the snapshots that match `A`, and also match `B` or `C`.
	- They can be nested.
	- `--begin-gr[ou]p` and `--end-gr[ou]p` mean the same as `[` and `]`, and work in any shell. `[` and `]` are for the shells that pass them on as typed. Nushell and xonsh don't.

- `--explain` prints each filter on its own line, after a word for what that filter does to the list, and doesn't do anything else. A bracket's filters are indented under the bracket. `--explain` puts `-i` or `-ni` in front of each pattern where the case changes, and prints `No filters.` when there aren't any:

	~~~text
	tuksnap delete --inc '*_zfs-auto-snap_*' --older-than 60d \
	    --or [ --inc-regex '@before-' --larger-than 10GB --exc '*keep*' ] --explain

	add     --inc '*_zfs-auto-snap_*'
	keep    --older-than 60d
	add     [
	    add     --inc-regex '@before-'
	    keep    --larger-than 10GB
	    remove  --exc '*keep*'
	]
	~~~

- When a line starts from everything, `--explain` prints that start as `add     --all`, so every step is shown. `--type` and `--match` are printed where they change, as `-i` is.
	- For a line without a filter it prints `No filters.`, unless a `--type` limits the line. Then it prints the start with its `--type`.

- `--explain` works on `list`, `delete`, and `create`. `prune --explain` prints each of the config's prune rules the same way.

- `delete` without any filter is an error.
	- `-i`, `-ni`, `--type`, `--match`, a bracket, or `--explain` alone isn't a filter, since it doesn't pick anything. `delete --explain` without a filter is an error too.

### Manual delete

- Unless `--quiet` is given, `delete` first shows:
	- The snapshots it'll delete.
	- The filters as `--explain` prints them, when there's more than one.
	- How many there are, and the oldest and the newest.
	- How much space the delete frees. On ZFS the total comes from ZFS's own dry run, since snapshots that share blocks free more together than their sizes add up to.
	- A warning for each snapshot that looks out of place.
	- A warning for each `--inc` that comes after an age or size option, with how many snapshots it added. Those snapshots aren't limited by that option.

- It then asks whether to go on. `--yes` skips the question, but `--quiet` doesn't. When there's nobody to ask, and `--yes` wasn't given, it stops without deleting.

- A snapshot gets a warning when:
	- Its name doesn't look like the rest, such as one snapshot named by hand among 200 automatic ones.
	- It was made in the last hour.
	- It's the newest snapshot of its dataset, or the delete takes every snapshot that the dataset has.
	- It has a hold on it, or a clone depends on it. These can't be deleted and are skipped.
	- On Btrfs, it's writable, or it has subvolumes of its own inside.

### Rollback

- `rollback` makes an older snapshot the live state, on ZFS and Btrfs, in one command.

- By default it doesn't throw the current state away. It first saves it as a read-only snapshot or a clone, and then makes the named snapshot the live state. The config can turn that off.
	- `--no-save-current` turns it off for one run.

- The saved state survives the rollback, and so do the snapshots between the 2. A rollback can then be undone with another `rollback`.

- Nothing gets copied, so it takes a second however big the dataset is.

- Before `rollback` changes anything, it checks whether any program has a file open on the file system it'll roll back. If any do, it lists those programs and stops.
	- `--force` goes ahead anyway. A program that had a file open there may fail, and should be restarted.

- Version 1 refuses to roll back the root file system that it's running on, or another one the running system needs, such as `/usr` or `/var`. `--force` doesn't change that. These always have files open, and pulling them out from under the system would crash it.
	- To roll one of them back, boot a rescue system or another install, and attach the disks there. When tuksnap runs from that system, it treats the file systems on the attached disks as ordinary ones.
	- Boot environments in version 2 handle this without a second system.

- It lists what it'll change and asks first.

### Boot environments

- Version 2 manages boot environments, as Snapper does on Btrfs and as `beadm` did on OpenSolaris.

- A boot environment is a copy of the root file system that the machine can boot into. A system upgrade can go into a new one, and if it goes wrong, the old one is still there to boot.

- Version 1 doesn't manage boot environments, but it shouldn't make them harder to add later.

### Snapshot names

- A snapshot's name is `<key>_<YYYYmmDD-HHMMSS>_utc<m|p><HHMM>_<label>`. The names below are from one night in Los Angeles, when daylight saving ended:

	~~~text
	0s7gkkg_20261031-000000_utcm0700_tuksnap_daily
	0s7k7zg_20261101-000000_utcm0700_tuksnap_monthly
	0s7kbg0_20261101-010000_utcm0700_tuksnap_hourly
	0s7ke4c_20261101-014500_utcm0700_tuksnap_frequent
	0s7kf0g_20261101-010000_utcm0800_tuksnap_hourly
	0s7sxcf_20261103-114207_utcm0800_before-kernel-upgrade
	~~~

- The key is the number of seconds since 2000-01-01 00:00 UTC. It's written in lowercase Crockford base 32, padded with zeros to 7 digits. It makes the names sort in the order they were taken, even across a daylight saving or time zone change. In the example the 01:45 snapshot sorts before the second 01:00 one, since that 01:00 came an hour later in UTC. With 7 digits the key lasts until the year 3088.

- The date and time are local, so they're easy to read.

- The offset is how far local time is from UTC. `utcm0800` is 8 hours behind it, and `utcp0530` is 5 and a half hours ahead. UTC itself is `utcp0000`.

- An automatic snapshot's label is `tuksnap_` and its frequency. The frequency is one of `frequent`, `hourly`, `daily`, `weekly`, `monthly`, `quarterly`, or `yearly`.

- `create` puts its description where the label goes. It refuses a description that starts with `tuksnap_`, so a snapshot that was taken by hand is never pruned automatically.
	- Without a description, the name ends at the offset, such as `0s7sxcf_20261103-114207_utcm0800`.
	- The check ignores case, so `TUKSNAP_hourly` is refused too.
	- A description has only letters, digits, `_`, `-`, and `.`. ZFS and Btrfs also allow a `:`, but LVM doesn't, and one description should work on any target. ZFS also allows a space, but a space in a name breaks scripts that don't quote it.
		- That's for `create` only. `list`, `delete`, and `rollback` work on a snapshot whatever its name has in it.
	- It's at most 222 characters, so the whole name fits in the 255 that both file systems allow. On ZFS the dataset's name counts toward the 255 too, so the full length can only be checked once the target is known.

- tuksnap doesn't take any snapshot while the system clock shows a time before 2000.

### Automatic snapshots

- `auto` takes one snapshot of each target in the config, and then prunes.

- A snapshot is named for the longest period that it's the first snapshot in. The first run of a new month is `monthly`, and a run that doesn't start a new hour is `frequent`.
	- Only the target's own automatic snapshots count.
	- A frequency that's set to keep 0 is skipped. With `yearly` set to 0, the first run of a year is `quarterly`. `quarterly` keeps 0 by default, so then the first run of April is `monthly`.
	- Periods follow local time, and a week runs Monday to Sunday. Quarters start in January, April, July, and October. An hour starts at each :00, so the hour that repeats in the fall counts as 2.

- On ZFS the full name is `<dataset>@<name>`:
	- A target can be recursive, so that way its children are snapshotted at the same moment.
	- A dataset whose `com.sun:auto-snapshot` property is `false` is left out, as zfs-auto-snapshot does.

- On Btrfs the snapshots go in the bsnaps layout:
	- The bsnaps folder is `/opt/bsnaps` for the root file system, and `<mount point>/bsnaps` for any other.
	- It has one folder per subvolume, and each folder has the subvolume's name, such as `@home`. A `/` in the subvolume's name is written as `~`.
	- A snapshot is `<bsnaps>/<subvolume>/<name>`, and it's read-only.
	- The bsnaps folder works best as its own subvolume. Then replacing the root subvolume doesn't take the snapshots with it.

- A run skips the snapshot when less time than the config's interval has passed since the last one.

### Automatic pruning

- The retention plan sets how many snapshots of each frequency a target has:

	| Frequency | Default
	| :---      | :---
	| frequent  | 9
	| hourly    | 25
	| daily     | 32
	| weekly    | 5
	| monthly   | 13
	| quarterly | 0
	| yearly    | 1

- The 15 minute interval is the same as zfs-auto-snapshot's, but the counts are different.

- Each frequency's count is filled with the newest snapshots that are named for it or for a longer period. A `monthly` snapshot is also the first one of its day, so it's one of the 32 daily ones too.

- A snapshot that's counted by any frequency is kept. The target's other automatic snapshots are deleted.

- Only a name in the automatic form is ever looked at.

- Snapshots are counted rather than calendar periods. A machine that was off for a month still has its 32 daily snapshots afterward.

- The newest snapshot of a target is never pruned.

- A snapshot with a hold on it, or with a clone that depends on it, is skipped with a note. The run goes on with the others.

- The config can also have prune rules for other snapshots, such as the ones left behind by a retired tool. A rule is written with the same filter options as the command line, and it runs after the retention plan.

### Cron entry

- `install` adds one entry to root's crontab, between 2 marker comments. Running it again doesn't change anything, and `uninstall` removes only what's between the markers.

- The entry runs `auto --quiet` every 15 minutes. The minutes are written as `0,15,30,45`, since older Solaris crons don't read `*/15`.

- The block, with its markers, is:

	~~~text
	# BEGIN tuksnap
	# Added by tuksnap install. tuksnap uninstall removes everything from BEGIN to END.
	0,15,30,45 * * * * /usr/local/sbin/tuksnap auto --quiet
	# END tuksnap
	~~~

	- The path is fixed, since `install.bash` always puts tuksnap in `/usr/local/sbin`, and cron's short PATH may not have it.
	- `uninstall` finds the block by the 2 marker lines, so if either one changed, `uninstall` couldn't find blocks that are already installed.

- `install --dry-run` prints that block, and `uninstall --dry-run` prints the 2 markers. Neither one reads the crontab, since that needs root, so neither shows whether the block is already there.

- `install` warns when it finds zfs-auto-snapshot's cron files, since tuksnap and zfs-auto-snapshot would then both snapshot the same datasets.

- A lock stops 2 runs from working at the same time. `auto` exits quietly when it finds the lock taken, and a manual command waits for it.

### Config file

- The config is `/etc/tuksnap/config.shcl`. `auto` and `prune` need it, but the manual commands work without one.

- This is a sketch, and the names may change:

	~~~text
	interval: 15min

	keep:
		frequent: 9
		hourly: 25
		daily: 32
		weekly: 5
		monthly: 13
		quarterly: 0
		yearly: 1

	zfs: tank/home
		recursive: yes

	zfs: tank/vm
		keep:
			frequent: 0
			hourly: 6

	btrfs: /
		subvolumes: ["@", "@home"]

	prune: old-auto-snap
		filter: "--inc '*_zfs-auto-snap_*' --older-than 60d"
	~~~

- Each `zfs` or `btrfs` entry is a target. A `keep` under a target replaces the top one's counts for that target.

- A prune rule's `filter` is one string. It's written as it would be typed after `tuksnap delete`. It can have targets, `-r`, `--type`, and filters, so a line that was tried with `delete --dry-run` can be pasted in.
	- It's split at spaces. Single or double quotes keep a piece with spaces together, and nothing else is special.
	- It follows `delete`'s rules. It needs a filter, and without a target it has to start with an `--inc` or `--all`. The rule then looks at every snapshot on the system.
	- Any other option in it, such as `--yes`, is an error.

### Other snapshot tools

- On ZFS, another tool's snapshots are in the same list as tuksnap's own. The `tuksnap_` label tells them apart.

- On Btrfs, `list` and `delete` take any folder of snapshots, whatever layout it's in.
	- Btrfs records which subvolume each snapshot was taken of, so a target picks its snapshots wherever they are. One whose source is gone, or wasn't recorded, is picked by its path only.
	- A snapshot subvolume that's mounted is in use. One example is a root that was made from a snapshot by a rollback. A mounted snapshot is listed as a subvolume that can be named as a target, rather than as a snapshot.

- Snapper puts each snapshot in a numbered folder with an `info.xml` beside it. Deleting one cleanly also means removing its numbered folder and `info.xml`, so Snapper's layout comes after version 1.

### Output

- A blank line goes between the parts of the output, and never 2 in a row.

- The last line before the prompt comes back is blank, except after `--version`.

- `list` prints a table with a header. It's sorted by target and then oldest first, and what's under a target comes right after it, as in `zfs list`. The columns are the snapshot's name, when it was made, its size, and notes such as held. A size that isn't known is `-`.
	- `--names` prints only the name column, under its header.
	- `--no-headers` or `-H` leaves the header off either one, as `zfs list -H` does.
	- `--json` prints one document with every field, and never a header. Sizes are in bytes, times have their offset, and a size that isn't known is `null`. A format number is at the top, so fields can be added later.
	- `--names` and `--json` don't print blank lines, totals, or color, and can't go together. `list` exits 0 when it doesn't pick any snapshot.
	- These options only go with `list`.
	- Choosing columns, sort options, and tab-separated output aren't in version 1. A tab in a Btrfs path would break tab-separated output, but it's escaped in JSON output.
	- The table's time is local, and its size is in IEC units with 3 significant figures, such as `1.23 GiB` or `512 B`. `list` prints `No snapshots.` when it doesn't pick any.
		- A Btrfs snapshot has `-` for its time when the kernel that made it was too old to record the time.
		- A Btrfs snapshot's size is its qgroup's exclusive bytes, as a ZFS snapshot's is its `used`. `btrfs qgroup show` runs only when `btrfs quota status` says full quotas are on and up to date. Its numbers are used only when `btrfs quota rescan -s` says a rescan isn't running, both before `btrfs qgroup show` runs and after. A rescan on quotas that were up to date zeroes every count, and `quota status` doesn't show that the counts were zeroed. The size isn't known without quotas, with simple quotas, while quotas wait for a rescan, or while one runs. With a btrfs-progs too old for `quota status`, tuksnap reads the same state from the file system's `qgroups` folder in sysfs. It finds that folder by the device the file system is mounted from. `list --dry-run` lists `btrfs quota status`, `btrfs quota rescan -s`, `btrfs qgroup show`, and `btrfs quota rescan -s` again, in the order they run.
	- `--json` gives each snapshot's `name`, `type`, `source`, `path`, `created`, `size`, `held`, and `cloned`. A field that isn't known is `null`.
	- `list --dry-run` prints the read-only commands it would run, one a line, and doesn't run any. A program that isn't installed is left out.
	- tuksnap warns on stderr about a file system it can't read. The rest still prints, and the run exits 1, as `find` does with a folder it can't read.

- `--version` prints the program's name, version, and build number, then the copyright line:
	- The build number is the minutes from 2000 to the commit's time, in lowercase Crockford base 32. It comes from the commit rather than the clock, so a rebuild of the same commit gets the same number.
	- A prerelease, such as `v1.0.0-alpha.1`, adds the date it was compiled, in the local time zone of whoever runs it. So does a dev build of a commit that isn't a release. A release leaves the date off.

	~~~text
	tuksnap v1.0.0-alpha.1 build dgk5b (2026-12-13)
	~~~

	- The version is in `source/cmd/tuksnap/version.txt`, and nowhere else. A release's tag is `v` and that text.

- Errors go to stderr, and a command that failed exits with a code other than 0.
	- tuksnap exits with 2 on a bad argument, as getopt programs do.

## Architecture

### Software stack

- It's written in Go, and the standard library comes first. The Go version is in `.go-version`.

- The config is read with shcl 3.

- The regular expression filters use Go's `regexp`.

- It has an option parser of its own, as link-doctor and flisty do. The usual option libraries don't handle the one-dash forms, the shortened names, or options whose order matters.

- At run time it needs `zfs` and `zpool`, or `btrfs`. `install` also needs `crontab`.

### Folder structure

| Path                    | What
| :---                    | :---
| `source/cmd/tuksnap/`   | The command: options, help, and output.
| `source/filter/`        | The filter options, their grouping, and `--explain`.
| `source/retain/`        | The retention plan.
| `source/zfs/`           | Everything that runs `zfs` or `zpool`.
| `source/btrfs/`         | Everything that runs `btrfs`, and the bsnaps layout.
| `source/internal/kit/`  | Small helpers, copied from the sister projects' shared copy and never edited here.
| `cicd/`                 | The pipeline script, its settings, and the regression suite.
| `project/`              | This file and the backlog.
| `assets/`               | Images and other static files.

### Logical code structure

- Each file system is behind one small interface. The interface lists snapshots, creates one, and deletes some. It also returns the space a delete would free, and rolls back. Everything above it is the same for ZFS and Btrfs.

- A snapshot is one record with its full name, its target, when it was made, its size if that's known, and whether it's held, cloned, or read-only.

- The filters and the retention plan are given a list of snapshots and a time, and they return the ones to delete. They never run a command, so they can be tested without a file system.

- On Btrfs a layout says where a subvolume's snapshots go, and how to find them again. bsnaps is the only layout in version 1.

### Data flow

1. The options and the config give the targets, and either the filters or the retention plan.

2. Every snapshot under the targets is listed in one call.

3. The filters or the plan mark the ones to delete.

4. A manual command shows its preview and asks.

5. The marked ones are deleted, in one call per dataset on ZFS. A snapshot that can't be deleted is reported, and the rest are still deleted.

A run doesn't save anything for the next one. Each run reads what it needs from the file system.

## Direction decisions

- A single stream of snapshots per target was chosen over a snapshot for each frequency that's due. A snapshot for each due frequency needs a schedule for every frequency, and takes several snapshots at the same moment, such as 5 at midnight on the first of a month. `zfs-snap-rotate.bash` already works with one stream.

- The frequency is written in the name, so `ls` and `zfs list` show what each snapshot is for. It's set when the snapshot is taken, and a later run never renames it.

- The `tuksnap_` label is fixed, rather than set in the config. A config change can't then leave older snapshots outside the automatic form, and `create` can always refuse a description that starts with `tuksnap_`.

- The file systems' own commands were chosen over libzfs and ioctls. The commands are the stable interface on every platform, and a binary without cgo can be cross-compiled.

- Root's crontab was chosen over `/etc/cron.d` files and systemd timers. Every supported system has `crontab`, but the other 2 aren't on all of them.

- The cron entry is always the same, and the interval is in the config. Writing the interval into the entry too would store it twice, and a config edit would then need a reinstall.

- A lock was chosen over turning the cron files off during a manual delete, which is what `x9zfs-snap-destroy` does. A run that was interrupted would leave them off.

- A run doesn't save anything for the next one. A state file could disagree with the file system, so everything is read from the file system instead.

- The bsnaps layout was kept as the Btrfs default, over Snapper's numbered folders. A bsnaps name sorts by date, and says what it is without a metadata file beside it.

- tuksnap asks Btrfs which subvolume a bsnaps folder is for. `x9bsnaps_create` works it out from the folder's name, which goes wrong for a subvolume whose name doesn't follow its mount path.

- Go's `regexp` was chosen over regexp2, which is used by flisty and link-doctor. `regexp` runs in linear time, and `--exc` does what lookaround was needed for.

- Filters are read in order, with `--inc` adding and `--exc` removing, as ripgrep's `-g` and `.gitignore` do. That replaced groups, `--widen`, and an `--inc` that always narrowed, on 2026-12-14. The old rules made `--inc A --inc B` pick only what matched both, which few would expect.

- A filter line never starts from everything by itself. flisty can't list everything cheaply, so it needs a starting path or a first `--inc`. tuksnap can, so its line starts from `--inc '*'` when the first filter isn't an `--inc`. That's only for `list`, and for a line with a target. A line that changes something but doesn't have a target needs an explicit start, so a `delete` or a prune rule under cron never takes everything by accident.

- `--all` was added for `--inc '*'`, since a start now has to be typed often. A `*` without quotes is filled in by the shell with file names, and `--all` can't be.

- A prune rule in the config is written with the command line's filter options, rather than in a config syntax of its own. There's one parser to test, and `--explain` works on a rule too. It's one string rather than a list, so a line that was tried on the command line can be pasted in.

- A Btrfs snapshot in the bsnaps layout is named `<label>/<subvolume>@<snapshot>`, as ZFS names its own. A single pattern then picks by source on both, and `rollback` gets the subvolume and the snapshot from one argument.

- On a line that started from everything, a later `--inc` needs `--or` or `--and` in front of it. ripgrep never starts from everything once a line has an include, so `-g '!*keep*' -g '*_hourly'` picks only hourly files. Read in order, the same line here would pick nearly everything.

- `--quiet` doesn't skip the question asked by `delete`. In the old scripts it did, which made it easy to delete without looking.

- By default a rollback saves the current state, rather than running a plain `zfs rollback`. The plain one destroys the newer snapshots, and the state it rolled back from is gone for good.

- In version 1, root is rolled back from a rescue system, rather than set up to switch at the next boot. The switch needs the same boot loader work as boot environments, which come in version 2.

- Filters are read strictly left to right, rather than `and` going first. find puts `-a` before `-o`, so `find . -name a -o -name b -print` prints only `b`. Every option here has its own way of joining the list, so every line mixes them. If there were an order to remember, anyone who misremembered it would delete the wrong snapshots.

- A target doesn't take in what's under it unless `-r` is given, as with `zfs` and the config's `recursive`. A `delete` that takes in child datasets has to be asked for.

- A size option on a snapshot of unknown size is an error, rather than a quiet miss. With `--not`, a quiet miss would pick every snapshot whose size isn't known.

- A Btrfs name can leave off its file system's label only while the path picks one subvolume. A subvolume path such as `@home` can be on any Btrfs file system, and subvolume IDs start over on each one. When a second file system with an `@home` is added, a bare `@home` becomes an error rather than a guess at which one was meant.

- `--type all` picks both kinds of file system, rather than an `--xdev` option. In find, du, and rsync, `-xdev` or `-x` means staying on one file system.

- The case options have GNU grep's names, which are `-i`, `--ignore-case`, and `--no-ignore-case`. `-ni` is tuksnap's own short form.

- `[` and `]` group the filters, rather than parentheses, or numbered levels such as `--and2`. A `(` has to be escaped or quoted in every shell. A lone `[` gets through bash, zsh, fish, sh, csh, tcsh, and PowerShell as typed. `{` doesn't, in zsh, fish, or PowerShell. Nushell and xonsh read `[` as the start of a list, so `--begin-group` and `--end-group` are there for any shell.

- Names start with a key in UTC, then the local time and its offset. Local time alone doesn't sort right in the hour that repeats when daylight saving ends, and a name in UTC alone is hard to read. A `+` isn't allowed in a ZFS name, so the offset's sign is a letter.

- Snapshots made by the older scripts don't have the key, so automatic pruning leaves them alone. A prune rule in the config can delete them.

## Risks

| Risk                                                                | What limits it
| :---                                                                | :---
| A snapshot that was wanted gets deleted.                            | Automatic pruning only looks at its own names. A manual delete previews, warns, and asks. Holds are respected, and `--dry-run` works on every command.
| The clock is wrong, or it jumps.                                    | Snapshots are counted rather than periods, and the newest snapshot is always kept, so a jump can't empty a target. A clock before 2000 stops `auto` from taking any.
| A run is slow with thousands of snapshots.                          | There's one list call per run, deletes are batched per dataset, and the lock stops runs from piling up.
| `zfs` or `btrfs` prints differently on another version or platform. | Only the output modes that are meant for scripts are parsed, and the tests have each platform's output.
| A replication tool loses the snapshot that both of its sides have.  | The replication tool can put a hold on that snapshot, and a held snapshot is skipped.
| Another tool is scheduled on the same datasets.                     | The `tuksnap_` label tells the names apart, and `install` says what it found.
| A program breaks when its file system is rolled back.               | `rollback` checks for open files first and stops, unless `--force` is given. A file system the running system needs is never rolled back.

## Testing

- Go unit tests check the option parser, the filter grouping, and `--explain`. A generator that knows the filter grammar also feeds them random option lists.

- The retention plan is tested with a clock set by the test. The cases include a daylight saving change, a time zone change, a year end, week 53, gaps, and a clock that's wrong.

- Another check runs the plan over generated snapshot lists. It fails if the plan ever picks the newest snapshot, or a name outside the automatic form.

- Stand-in `zfs` and `btrfs` commands store their snapshots in a scratch folder. With them the whole program runs without root, cron install included.

- The same cases then run on real ZFS and Btrfs file systems, which are made on scratch image files. That needs root, so it's done in a VM, and never on a pool that has data on it.

- Every test has an ID. The pipeline is `cicd/cicd.bash`, with the stages and flags used by the sister projects.

## Plan

1. Version 1.0.0-alpha.1. The code builds, and takes every command and option in this design:
	- It checks the arguments against each other, and nothing else. It doesn't look at the system, run `zfs` or `btrfs`, or read a config file.
	- `--help`, `--version`, `--about`, `--donate`, and `--explain` do their whole job, since none of them needs the system.
	- A command whose arguments pass says it isn't done yet, and exits 0. A bad argument prints an error and exits with a code other than 0.

2. Version 1.0.0-alpha.2. It's meant to be quick:
	- Every option parses as this design says now.
	- The filters, `--explain`, and `list` work on ZFS and Btrfs. `list --dry-run` prints the commands it would run, without running them.
	- `--dry-run` works on `create` with ZFS targets, and on `install` and `uninstall`. `create` reads the system only to check that each target is a ZFS dataset.
	- Any other command still says it isn't done yet.

3. `create` and `delete` on ZFS, with the preview.

4. The retention plan, `auto`, `prune`, and the cron entry.

5. Btrfs, with the bsnaps layout.

6. `rollback` on ZFS and Btrfs.

7. Version 1.0.0-rc.1, on Linux and Intel.

8. After that come macOS, FreeBSD, and illumos, each on Intel and ARM. Then comes Snapper's layout.

9. Version 2, with boot environments.

## Needs more thought

- Should a manual command run itself again under `sudo`, as the old scripts do, or stop and say that it needs root?

- The delete preview doesn't have a settled way to show freed space on Btrfs without quotas. `btrfs filesystem du` can work it out, but it's slow on a big subvolume. A size option there is an error, as `Filters` says.

- How `rollback` saves the current state on ZFS isn't worked out. A plain `zfs rollback` destroys every snapshot that's newer than the one it rolls back to. That includes the snapshot of the current state that was just taken. A clone of any of those newer snapshots makes `zfs rollback` fail. One way is to rename the dataset aside and clone the old snapshot back under the dataset's old name. That keeps everything, but the snapshots then belong to a different dataset. Mount points and child datasets need care too.

- What `rollback` should do on Btrfs isn't worked out. Replacing a mounted subvolume needs a remount or a reboot.

- How to tell which file systems the running system needs isn't worked out. Root, `/usr`, and `/var` are clear, but `/boot` and `/opt` depend on the system.

- Finding open files is worked out only for Linux, where `/proc` lists them. macOS, FreeBSD, and illumos need another way.

- Should snapshots also be made in Snapper's layout, or should it only be read?

- Boot environments need better design:
	- Which boot loaders to work with, such as GRUB, systemd-boot, and ZFSBootMenu.
	- Whether to drive FreeBSD's `bectl` and illumos's `beadm` where they're installed, or do the same work itself.
	- How a boot environment relates to a `rollback` of the root file system.

- A snapshot could be skipped when nothing was written since the last one, as zfs-auto-snapshot's `--min-size` does. It would shorten the list, but then a day's `daily` snapshot might not be from its first run.

## References

- tuksnap replaces zfs-auto-snapshot, `x9zfs-snap-list`, `x9zfs-snap-create`, `x9zfs-snap-destroy`, `x9zfs-snap-rollback-to`, `x9bsnaps_create`, `x9bsnaps_delete`, and `zfs-snap-rotate.bash`.

- [zfs-auto-snapshot](https://github.com/zfsonlinux/zfs-auto-snapshot), for the 15 minute schedule.

- [Snapper](http://snapper.io/), [btrbk](https://github.com/digint/btrbk), and [sanoid](https://github.com/jimsalterjrs/sanoid), for how other tools name, place, and keep snapshots.

- link-doctor and flisty, for the option parser and the filter options.

- OpenSolaris `beadm`, FreeBSD's `bectl`, and Snapper's rollback, for how boot environments work.

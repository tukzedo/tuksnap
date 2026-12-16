package main

// One text for every command, for now. Split it if per-command help turns out to be wanted.
const helpText = `Usage: tuksnap COMMAND [OPTIONS] [TARGET...]

Commands:
  auto                Takes the scheduled snapshots, then prunes. Cron runs this one.
  create              Takes a snapshot now, with an optional description.
  list                Lists snapshots.
  delete              Deletes the snapshots that the filters pick, after a preview.
  prune               Runs the retention plan and the config's prune rules now.
  rollback            Keeps the current state, then rolls a dataset back to an older snapshot.
  install, uninstall  Adds or removes the cron entry.

A TARGET names what to work on. It can be a ZFS dataset or a path that starts with /. A Btrfs subvolume is LABEL/PATH, or PATH alone where only one file system has it, and a Btrfs top level is LABEL. A target is read as typed rather than as a pattern. create needs at least one, or name filters in their place, but not both. list and delete take any number. rollback takes one, which names the snapshot to go back to. auto, prune, install, and uninstall don't take any.

Options for every command:
  -n, --dry-run       Prints the zfs and btrfs commands it would run, or the crontab lines, and doesn't change anything.
  -y, --yes           Skips the question before a change.
  --quiet             Prints only errors and questions.
  -v, --verbose       Prints the usual amount. This is the default.
  --vv                Prints more.
  --config FILE       Reads another config file.
  -h, --help          Prints this help.
  --version           Prints the version.
  --about             Prints what tuksnap is, and its license.
  --donate            Prints how to support tuksnap.

An option can start with one dash or two. Its value can come after = or as the next argument.

Filters for list and delete, read left to right. Each one works on the list so far. create takes the ones that work on names, which is all of them but the ages and sizes:
  --inc[lude][-g[lob]] PATTERN   Adds the snapshots whose name matches a wildcard pattern.
  --exc[lude][-g[lob]] PATTERN   Removes the snapshots whose name matches a wildcard pattern.
  --inc[lude]-r[egex] PATTERN    Adds the snapshots whose name matches a regular expression.
  --exc[lude]-r[egex] PATTERN    Removes the snapshots whose name matches a regular expression.
  --all                          Adds every snapshot. It's the same as --inc '*'.
  --older-than AGE               Keeps only the snapshots older than AGE, such as 36h or 6mon.
  --newer-than AGE               Keeps only the snapshots newer than AGE.
  --larger-than SIZE             Keeps only the snapshots larger than SIZE, such as 500MB or 2GiB.
  --smaller-than SIZE            Keeps only the snapshots smaller than SIZE.
  [ and ]                        Group filters, as parentheses do in math. What's inside starts empty, and the bracket keeps only what it picks.
  --begin-gr[ou]p                Means the same as [, and works in any shell.
  --end-gr[ou]p                  Means the same as ], and works in any shell.
  -o, --or                       Makes the age, size, or bracket that follows add what it matches.
  -a, --and                      Makes the --inc or --all after it keep only what matches.
  --not                          Flips the age, size, or bracket after it. It goes after --or.
  -i, --ignore-case              Makes the patterns after it ignore case.
  -ni, --no-ignore-case          Turns that off again.
  --match name|path              Matches the patterns after it against names or paths. A wildcard pattern that starts with / matches paths anyway. A path pattern leaves out a snapshot without a path, such as one of an unmounted dataset.
  --type zfs|btrfs|all           Picks only from one kind of file system, from here on.
  --explain                      Prints each filter on its own line, with its action word in front, and does nothing else. prune --explain prints the config's prune rules.

When the first filter isn't an --inc, or a bracket that starts with one, the list starts with every snapshot. A later --inc then needs --or or --and in front. Without a target, create and delete have to start with an --inc, an --all, or a bracket that starts with one, so they never start from everything by mistake.

Options for create, list, and delete:
  -r, --recursive     Also takes in what's under each target, such as a dataset's children. create and delete need a target with it.

Options for list:
  --names             Prints only the names.
  --json              Prints every field as JSON. It can't go with --names.
  -H, --no-headers    Leaves off the header.

Ages take min, h, d, w, mon, or y. Sizes take MB, GB, and so on, or MiB, GiB, and so on.

Options for create:
  --desc[ription] TEXT  Puts TEXT in the name where the label goes. It can't start with tuksnap_.

Options for rollback:
  --force             Rolls back even when a program has a file open on the dataset or subvolume.
  --no-save-current   Doesn't keep the current state first, for this run.

`

const donateText = `If tuksnap is useful to you, you can support its development through GitHub Sponsors:

https://github.com/sponsors/t00mietum

`

func aboutText() string {
	return versionText() + `

Manages ZFS and Btrfs snapshots on a schedule, and prunes them on a GFS plan. It also lists, creates, deletes, and rolls back snapshots by hand, with filters.

https://github.com/tukzedo/tuksnap

` + copyrightLine + `
Licensed under GNU GPL v2.0 or later. No warranty.

`
}

const copyrightLine = "Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)"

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

A TARGET names what to work on, such as a pool, a dataset, or a Btrfs mount point. create needs at least one. rollback takes one, which names the snapshot to go back to. auto, prune, install, and uninstall don't take any.

Options for every command:
  --dry-run           Prints the zfs and btrfs commands it would run, and doesn't change anything.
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

Filters for list and delete, read left to right:
  --inc[lude][-g[lob]] PATTERN   Keeps the snapshots whose name matches a wildcard pattern.
  --exc[lude][-g[lob]] PATTERN   Drops the snapshots whose name matches a wildcard pattern.
  --inc[lude]-r[egex] PATTERN    Keeps the snapshots whose name matches a regular expression.
  --exc[lude]-r[egex] PATTERN    Drops the snapshots whose name matches a regular expression.
  --older-than AGE               Keeps the snapshots older than AGE, such as 36h or 6mon.
  --newer-than AGE               Keeps the snapshots newer than AGE.
  --larger-than SIZE             Keeps the snapshots larger than SIZE, such as 500MB or 2GiB.
  --smaller-than SIZE            Keeps the snapshots smaller than SIZE.
  -i, --ignore-case              Makes the patterns after it ignore case.
  -ni, --no-ignore-case          Turns that off again.
  --and, --or                    Go between 2 groups of filters.
  [ and ]                        Go around filters, as parentheses do in math.
  --begin-gr[ou]p                Means the same as [, and works in any shell.
  --end-gr[ou]p                  Means the same as ], and works in any shell.
  --not                          Negates the filter or bracket after it.
  --widen                        Makes the filter or bracket after it put snapshots back.
  --explain                      Prints the filters with their grouping, and doesn't do anything else.

Ages take min, h, d, w, mon, or y. Sizes take MB, GB, and so on, or MiB, GiB, and so on.

Options for create:
  --desc[ription] TEXT  Puts TEXT in the name where the label goes. It can't start with tuksnap_.

Options for rollback:
  --force             Rolls back even when a program has a file open there.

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

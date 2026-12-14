<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

<!-- TOC ignore:true -->
# Project backlog

<!-- TOC ignore:true -->
## Table of contents

<!-- TOC -->

- [Introduction](#introduction)
- [Issues](#issues)
- [Template](#template)

<!-- /TOC -->

## Introduction

Pre-v1.0.0 backlog. After that, work moves to GitHub Issues.

## Issues

Sorted per the notes in [Template](#template). A milestone is a Task, and its items point to it with Parent ID.

- A name in the config for a Btrfs file system without a label
	- ID: 2026121408494752
	- Type: Enhancement
	- Status: Queued
	- Priority: Low
	- Opened: 20261214-084947
	- Opened by: t00mietum
	- Requirements:
		- A `btrfs` target in the config can name its file system, such as `root` for b23's unlabeled root, so its subvolumes get names like `root/@home`.
		- The name works wherever a label does, in targets and filters.
	- Progress log:
		- 20261214: Narrowed from a short name for each subvolume, since design.md's `Targets` now names a subvolume `<label>/<subvolume path>`.
	- Needs more thought:
		- A config name on a file system that has a label: an error, or it wins.
		- A config name that's also a ZFS pool name is probably an error when the config loads.

- Add golangci-lint to cicd/lint.bash
	- ID: 2026121408385724
	- Type: Task
	- Status: Queued
	- Priority: Avg
	- Opened: 20261214-083857
	- Opened by:
	- Prereq IDs: 2026121317563477
	- Requirements:
		- Run golangci-lint over `source/` in `cicd/lint.bash`, so its errcheck runs in every gate.
		- It's installed in `~/.go/bin`, and not on PATH everywhere, so the script finds it there or skips it with a warning, and never fails silently.
		- Fix or pin what it reports now, such as the QF1001 hint in `args.go`. The errcheck finding is Bug 2026121317563477.
	- Progress log:
		- 20261214: `cicd/cicd.bash` runs `cicd/lint.bash` as its lint step, so adding it there covers every run.

- Filters read in order, create takes name filters, and Btrfs names take the label
	- ID: 2026121408385232
	- Type: Enhancement
	- Status: Queued
	- Priority: High
	- Opened: 20261214-083852
	- Opened by:
	- Requirements:
		- `create --desc[ription][=]TEXT` stays, and `create` takes any number of targets, as design.md says now.
		- `create` can take name filters in place of targets, and snapshots every dataset or subvolume they pick.
		- Targets and filters on one `create` are an error.
		- Filters follow design.md's `Filters` as rewritten on 20261214: read left to right, `--inc` adds, `--exc` removes, and `--widen` and groups are gone. `--explain` prints one line per filter.
		- Targets follow design.md's new `Targets`: `<label>/<subvolume path>` for Btrfs, a leading `/` for paths, and `--type` and `--match`. In alpha these only parse and check each other.
		- Update the help text in `text.go`, README's filter paragraph, and the tests that use the old rules.
		- Added 20261214, all in design.md: `-n` for `--dry-run`, `-r` and `--recursive` on `create`, `list`, and `delete`, `-o` and `-a` for `--or` and `--and`, `--not --or` as an error, `rollback --no-save-current`, and `--explain` on `create` and `prune`. The size error needs the system, so alpha only parses.
		- Added later on 20261214, all in design.md: `--match path` for wildcards too, a target read as typed, a Btrfs snapshot named `<label>/<subvolume>@<snapshot>`, no `:` in a new description, `list` with `--names`, `--json`, and `--no-headers`, and `--or --inc` or `--and --inc` after a line that started from everything. The config's prune rule as one string comes with the config, in a later step.
		- `--all` for `--inc '*'`. `delete` and `create` without a target have to start with an `--inc`, an `--all`, or a bracket that starts with one.
	- Progress log:
		- 20261214: JC went back to `--desc`, so `create` takes several targets, as in `create --desc pre-install zf10 zf13 /mnt/bfs/bf7 /`.
		- 20261214: JC set the filter rework so far. `--widen` goes. `--not` and `--or` stay. `--or --exc` is an error. Filters never start from everything, so the first one is an `--inc`, for flisty too.
		- 20261214: design.md rewritten with JC's calls. tuksnap starts from `--inc '*'` when the first filter isn't an `--inc`, and the Btrfs label is required, per JC. Dropping Btrfs IDs and `--xdev`, `--match name|path`, and the error for an exact name that picks 2 things were my calls.
		- 20261214: JC OK'd `-n`, an explicit flag for what's under a target, `-o` and `-a`, `--or --not` as the only order, `--no-save-current`, and an error for a size option where the size isn't known. `-r` covering the whole line, and only on `create`, `list`, and `delete`, was my call.
		- 20261214: JC OK'd the rest as proposed, with 2 changes. `:` is refused only in a new description, and `list` keeps its header unless `--no-headers` is given. JC wants a prune rule written as command line arguments in one string. `-H`, and `--or --inc` being allowed, were my calls.
		- 20261214: JC OK'd `-H`, `--or --inc`, and a prune rule with targets. No `--widen` or `--narrow`. JC set the start rule: anything that changes data and has no target has to say its start, and `--all` was his idea.
		- 20261214: flisty's design.md got the same filter rules, now that they're settled.
	- Decisions: Targets and filters together on one `create` are an error, since an error can be allowed later and a meaning can't be changed. Only the name filters work on `create`, since age and size describe snapshots. (20261214)

- CICD reset: standard flags
	- ID: 2026121414195899
	- Type: Task
	- Status: Started
	- Priority: High
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- `cicd/cicd.bash` takes the standard flags, the same as the other projects.
		- A pre-push hook runs `--merge-gate` on a push to `main`. A push that changes only docs skips it, and the docs paths are listed in one place the hook reads.
		- A push to `dev` has no gate.
	- Progress log:
		- 20261214: `cicd/cicd.bash` takes every standard flag. The ones with nothing to do yet, such as `--no-container` and `--leakcheck`, are taken and say so. The pre-push hook is still to do.

- CICD reset: containers
	- ID: 2026121414195913
	- Type: Task
	- Status: Queued
	- Priority: High
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- Lint, build, and test in a container made from a pinned recipe in `cicd/container/`, with Go and the lint tools pinned.
		- Fall back to the host when docker is missing or the image can't be built, and say so in one line. `--no-container` runs on the host.
		- The container gets the run's CPU share, its memory cap, and low priority inside.

- CICD reset: container cleanup
	- ID: 2026121414195926
	- Type: Task
	- Status: Queued
	- Priority: High
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Prereq IDs: 2026121414195913
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- Every container, image, and volume the pipeline makes is labeled with the project and the run, and containers are named after them.
		- At the end of a run, failed or stopped too, the run's containers, the project's dangling images, and its image tags older than the newest 2 are removed.
		- Nothing without the project's label is touched, and the shared build cache is never pruned.

- CICD reset: other hosts and VMs
	- ID: 2026121414195939
	- Type: Task
	- Status: Queued
	- Priority: High
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- The default run builds for and tests on each other OS as tuksnap supports it, and on Linux arm64. `--no-remote` skips them.
		- Each box is held through the shared host lock while it's used, and a VM is put back the way it was found.
		- A box that isn't there is a SKIP with a warning, never a failed run.
	- Note: Until tuksnap touches the system, a cross-build and the tests are enough on each box.

- A failed write to stdout or stderr is ignored, so tuksnap --help > /dev/full exits 0
	- ID: 2026121317563477
	- Type: Bug
	- Status: Queued
	- Severity: Avg
	- Opened: 20261213-175634
	- Opened by: t00mietum
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: tuksnap --help > /dev/full; echo $?
	- Incorrect behavior: Nothing is printed, and the exit code is 0. run in main.go drops the errors from fmt.Fprint and fmt.Fprintf.
	- Expected behavior: A write that fails makes tuksnap exit non-zero, as coreutils do.
	- Reproduced: 20261213, on b8b17ec. Confirmed.
	- Estimated effort: Low
	- Origin: alpha1-1, commits e06a343 and a5b7a02, by blame. Findings row F7. golangci-lint errcheck, 5 sites in run.
	- Note: Severity P2. golangci-lint isn't one of the project's gates, so the gate doesn't catch it.

- An age too large for a time span passes the check, such as --older-than 1000y
	- ID: 2026121317491432
	- Type: Bug
	- Status: Queued
	- Severity: Avg
	- Opened: 20261213-174840
	- Opened by: t00mietum
	- Related IDs: 2026121316111062
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: tuksnap list --older-than 99999999999999999999999y
	- Incorrect behavior: The line passes. An age of any size is taken, but a Go time span tops out near 292 years. An age filter that turns the age into a span would overflow, and on amd64 the overflow comes out negative, so --older-than 1000y would pick every snapshot. With delete, that would lose snapshots.
	- Expected behavior: An age past what the filter can count is refused where it's read, or the age filter counts by the calendar so it can't overflow.
	- Reproduced: 20261213, the line passes, on 82528c9. Confirmed. The overflow is Plausible, since the age filter isn't built yet.
	- Estimated effort: Low
	- Origin: alpha1-1, commit 76a1500. Findings row F4. Code Review 20261213 item 1.
	- Note: Severity P2. It can only do harm once the age filter is built, so the fix can go in with that step.

- CICD reset: CICD process gaps
	- ID: 2026121414195952
	- Type: Task
	- Status: Queued
	- Priority: Avg
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- A plain, `--quick`, or `--long` run syncs from upstream first, and ends with a publish stage that commits only the files the run changed.
		- Release builds for Linux, macOS, and FreeBSD, on x86_64 and arm64, with `.deb`, `.rpm`, and `.pkg` packages and a checksums file. The version is in every file name, and README says the builds are reproducible.
			- The bare binaries are named `tuksnap-<version>-<os>-<arch>`, and the checksums file `tuksnap-<version>-sha256sums.txt`, since `install.bash` looks for those names. The os is `linux`, `macos`, `freebsd`, or `illumos`.
		- The native release build is dogfooded, with a dogfood script like the other projects have.
		- A profiling step makes flame graphs and a short report, and `--quick` skips it.
		- govulncheck runs in every full run.
		- A demo GIF of the CLI, with a plain script of what it shows.
	- Note: Fuzzing, the leak checks, and golangci-lint have their own items: 2026121317563488, 2026121317563498, and 2026121408385724.

- delete's error for a missing filter says it never takes every snapshot, but --inc '*' does
	- ID: 2026121317492880
	- Type: Bug
	- Status: Queued
	- Severity: Low
	- Opened: 20261213-174840
	- Opened by: t00mietum
	- Related IDs: 2026121316111075
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: tuksnap delete, then tuksnap delete --exc nomatch --explain
	- Incorrect behavior: The first says delete needs a filter, "so it never takes every snapshot". The second passes, and picks every snapshot, as --inc '*' and --older-than 0d would.
	- Expected behavior: The message says what the check is for, such as stopping a bare delete typed by mistake, and doesn't promise more.
	- Reproduced: 20261213, on 82528c9. Confirmed.
	- Estimated effort: Low
	- Origin: alpha1-1, commit 314be9b. Findings row F5. Code Review 20261213 item 2.
	- Note: Severity P3. In design.md, the delete preview warns when a delete would take every snapshot of a dataset, so the check isn't meant to stop that.

- A repeated --config or --desc is named by its long form, rather than as typed
	- ID: 2026121317435480
	- Type: Bug
	- Status: Queued
	- Severity: Low
	- Opened: 20261213-174354
	- Opened by: t00mietum
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: tuksnap create tank -description=a -description=b
	- Incorrect behavior: The error says --desc is given twice. Every other argument error names the option as it was typed.
	- Expected behavior: The error names the second spelling as typed, such as -description.
	- Reproduced: Yes, 20261213, with `tuksnap create tank -description=a -description=b`. Confirmed.
	- Origin: alpha1-1, commit 314be9b for `--desc` and a5b7a02 for `--config`. Findings row F3.
	- Estimated effort: Low
	- Note: It was found in the alpha1-1 fixup pass. Severity P3.

- Add a leak and soak check
	- ID: 2026121317563498
	- Type: Task
	- Status: Queued
	- Priority: Low
	- Opened: 20261213-175634
	- Opened by: t00mietum
	- Target OS: Linux
	- Requirements: A check that runs the main path many times in one process and compares heap and goroutine counts at the start and end, such as with goleak or runtime.MemStats. Worth it once tuksnap runs as a long job or touches the system.
	- Estimated effort: Low
	- Note: The checks job had no leak checker to run, 20261213. It ran the binary in a loop instead.
	- Progress log:
		- 20261214: Every pipeline run has `go test -race` now. goleak's check after each package's tests goes in with this item, and so does a leak step in `cicd/cicd.bash` that `--leakcheck` and `--no-leakcheck` turn on and off.

- Add fuzz tests for argument and filter parsing
	- ID: 2026121317563488
	- Type: Task
	- Status: Queued
	- Priority: Low
	- Opened: 20261213-175634
	- Opened by: t00mietum
	- Target OS: Linux
	- Requirements: Go native fuzz tests over parseArgs and the filter parser, with properties rather than outputs, such as no panic, and --explain output that parses back to the same tree.
	- Estimated effort: Low
	- Note: The checks job found no Fuzz tests to run, 20261213.
	- Progress log:
		- 20261214: `cicd/cicd.bash` has no fuzz step yet. This item adds one, with a short run of each target, and a `fuzz` area for `--backlog-run-quick`.

- buildFilters checks for a leftover ] that expr already refuses, so the check never runs
	- ID: 2026121317492891
	- Type: Task
	- Status: Queued
	- Priority: Low
	- Opened: 20261213-174840
	- Opened by: t00mietum
	- Related IDs: 2026121316111062
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements: Take out the check after b.expr(false) in buildFilters. expr already returns an error for a ] outside a bracket, and otherwise reads to the end.
	- Reproduced: 20261213, on 82528c9. The tests passed 3 times with a panic in place of that check. Confirmed.
	- Estimated effort: Low
	- Origin: alpha1-1, commit 76a1500. Findings row F6. Code Review 20261213 item 3.
	- Note: Severity P3, dead code.

- CICD reset: macOS runner
	- ID: 2026121414195965
	- Type: Task
	- Status: Queued
	- Priority: Low
	- Opened: 20261214-141959
	- Opened by: t00mietum
	- Requirements:
		- This is a sweeping override from the 2026-10-24 CICD reset. It supersedes any earlier decision that conflicts with it.
		- Once tuksnap builds for macOS, a small GitHub workflow on the free arm64 macOS runner builds it, runs the tests, and tries the built program.
	- Note: The repo is public, so the runner costs nothing.

- Milestone - v1.0.0-alpha.1, every command and option is parsed
	- ID: 2026121316111022
	- Type: Task
	- Status: Done
	- Priority: High
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- The code builds, and responds to every command and option in design.md.
		- It checks the arguments against each other only. It doesn't look at the system, run `zfs` or `btrfs`, or read a config file.
		- The scope is step 1 of the Plan in design.md.
	- Test case: its children's: 2026121316111035: dgk5t `TestVersionLine`, dgk5v `TestVersionFile`, dgk5w `TestBuiltVersion`, dgk5x `TestRun`, dgk5y `TestTextsHaveTheirParts`, dgk5z `TestInfoOptionEdges`, dgk60 `TestStampedBuild`.; 2026121316111049: dgk64 `TestParseCommands`, dgk65 `TestParseOptions`, dgk66 `TestParseErrors`, dgk68 `TestHelpListsEveryOption`, dgk69 `TestParseOneDashOrTwo`, dgk6a `TestParseRandomLines`, plus dgk5x and dgk5z.; 2026121316111062: dgk6g `TestFilterValues`, dgk6h `TestFilterGrouping`, dgk6j `TestExplain`, dgk6k `TestGlobMatch`, dgk6p `TestExplainRoundTrip`, plus dgk65, dgk66, dgk69 and dgk6a.; 2026121316111075: dgk74 `TestCommandArgs`, dgk75 `TestDescription`, dgk7e `TestDeleteNeedsAPickingFilter`, dgk7f `TestEmptyTargetEveryCommand`, plus dgk64, dgk65, dgk68, dgk69 and dgk6h.; 2026121317142073: dgk66 `TestParseErrors`, with `["", "list"]` and `[""]` added. It failed before the fix and passes after.; 2026121317285669: dgk6g `TestFilterValues`, with `a\xffb` and `\xff` added to the bad `--inc` values. It failed before the fix and passes after.
	- Closed: 20261213-174116

- Go program, version, and help
	- ID: 2026121316111035
	- Type: Task
	- Status: Done
	- Priority: High
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- `go build` and `go test ./...` pass from `source/`, and `cicd/lint.bash` covers the new code.
		- The version is 1.0.0-alpha.1, kept in one place that the build and the release tag both read.
		- `--version` prints the name, version, and build number, plus the compile date on anything but a release, as `Output` in design.md says.
		- `--help`, `--about`, and `--donate` print their text, on every command.
		- Output follows the `Output` rules in design.md.
	- Decisions:
		- The version is in `source/cmd/tuksnap/version.txt`, embedded so a plain `go build` has it, and a release tag is `v` and that text. If that's wrong, it moves to a Go const or a build stamp.
		- The date on `--version` is the commit day in the viewer's zone, which is what the shared buildinfo code prints, since a plain `go build` doesn't record a compile time. There's a `Check:` entry for it. If that's wrong, the fix is a build stamp and one line.
		- The date is left off only on a build stamped as a release whose version doesn't have a prerelease part. A plain build can't prove it's a release, so it shows the date. It's cheap to change.
		- The first of `--help`, `--version`, `--about`, and `--donate` on the line wins, even on a line that would otherwise be an error, as getopt programs do. If that's wrong, it's an order change in one scan.
		- `--donate` names only GitHub Sponsors for t00mietum, as README and FUNDING.yml do. `--version` prints only the version and copyright lines, as design.md says, and `--about` adds the license.
		- The scan skips the value of `--config` and of every filter option that takes one, in their long and short forms, so `--config --help` reads `--help` as the file name. Shortened names were left for the real parser. If that's wrong, it's one list.
		- `--help` is one text for every command, in design.md's words. If per-command help is wanted, the fix is splitting one string.
		- A release build is stamped with `-X main.releaseBuild=yes`, and only `yes` counts. If that's wrong, it's one comparison.
		- README's "It builds, but it doesn't do anything yet." was left as written, since it's still true of the snapshot work.
	- Branch: alpha1-1-2026121316111035
	- Test case: dgk5t `TestVersionLine`, dgk5v `TestVersionFile`, dgk5w `TestBuiltVersion`, dgk5x `TestRun`, dgk5y `TestTextsHaveTheirParts`, dgk5z `TestInfoOptionEdges`, dgk60 `TestStampedBuild`.
	- Verified: 20261213, `cicd/lint.bash` and `go test ./...` passed, and the lint gate failed on a gofmt fault put in `version.go`.
	- Verified: 20261213, `cicd/lint.bash`, `go test ./...` and staticcheck passed, and `go test` passed under 2 zones 25 hours apart. A release build stamped with `-X` drops the date, a prerelease stamped the same keeps it, and a build without git shows only the version. dgk60 failed when `releaseBuild` was set by a call so `-X` couldn't set it, and dgk5z failed with `--config` taken out of the value list.
	- Commit: 3a391e8, f564fc7
	- Acceptance signoff: Self-closed: every point of the plan's list passed a check here. The help wording and the commit-day date are cheap to change, and the date has its own `Check:` entry.
	- Closed: 20261213-170434

- Commands and common options
	- ID: 2026121316111049
	- Type: Feature
	- Status: Done
	- Priority: High
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Prereq IDs: 2026121316111035
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- Every command in the `Commands` table is known, and anything else is an error.
		- Every option under `Common options` is taken, with one dash or two, the short forms, and a value after `=` or as the next argument.
		- Options that can't go together are an error, such as `--quiet` with `--verbose` or `--vv`.
		- A command whose arguments pass says it isn't done yet, and exits 0. A bad argument exits with a code other than 0.
	- Note: The parser here replaces the info-option scan from 2026121316111035. It still follows 2 of that scan's rules. An info option still works on a line that would otherwise be an error, and an option's value is skipped, so `--config --help` reads `--help` as the file name.
	- Decisions:
		- tuksnap exits with 2 on a bad argument, as getopt programs do, and design.md says so under `Output`. If that's wrong, it's one constant.
		- Only the spellings design.md lists are taken, such as `--inc` and `--include-g`. A shortened name like `--incl` is an error, since a prefix that's unique today can clash with an option added later. If that's wrong, it's one lookup.
		- Short options can't be bundled, so `-yv` is an error. One dash also starts a long option, which makes bundling ambiguous. It's cheap to change.
		- `--quiet`, `--verbose`, and `--vv` can't go together, in any pair, and design.md says so. Giving the same one twice is fine. If `--verbose` with `--vv` should be allowed, it's one comparison.
		- `--config` given twice is an error, rather than the last one winning, since 2 config files on one line is likely a mistake. It's cheap to change.
		- Options can go before or after the command. The first bare argument is the command, the rest are targets, and `--` ends the options, with the command allowed after it.
		- A line without a command prints an error that points at `--help`, and exits 2, rather than printing the help. It's cheap to change.
		- The filter options, the brackets, and `--explain` are taken only by `list` and `delete`, and `--force` only by `rollback`. The option table already had each option's scope, so this check is here rather than in 2026121316111062 or 2026121316111075. Their values aren't checked here, only that one is there. 2026121316111062 gets them in order, as a canonical name and a value.
		- `--help=x` is an error rather than the help, since `--help` doesn't take a value. Only the first error on the line is printed.
	- Note: 20261213, dgk5x `TestRun` and dgk5z `TestInfoOptionEdges` had asserts changed for lines that are now errors. In dgk5x, `-v`, `-- --help`, `--config --help`, `-`, `---help`, `--HELP`, `help`, and no arguments went from exit 0 with the not-built text to exit 2 with an error. In dgk5z, `list --config` and `list --smaller-than` changed the same way. Everything else those tests check is unchanged.
	- Branch: alpha1-1-2026121316111049
	- Commit: 993f4fb, b533fe3
	- Test case: dgk64 `TestParseCommands`, dgk65 `TestParseOptions`, dgk66 `TestParseErrors`, dgk68 `TestHelpListsEveryOption`, dgk69 `TestParseOneDashOrTwo`, dgk6a `TestParseRandomLines`, plus dgk5x and dgk5z.
	- Verified: 20261214, `cicd/lint.bash`, `go test ./...` and staticcheck passed. The tests failed with the level conflict check taken out, with the per-command check taken out, and with an option's value read from the argument after it.
	- Verified: 20261213, on b533fe3, `cicd/lint.bash`, `go test ./...` and staticcheck passed, and every point of the plan's list was checked. dgk68 failed with a spelling added to the table but not to `--help`. dgk69 failed with `[` read as a filter after `--`, and with only one dash taken. dgk6a failed with an error printed before `--help`, and with the period left off an error line.
	- Swept: `os.Args` is read only in `main`, and nothing else parses arguments. `infoOption` and `valueOptions` are gone from the tree.
	- Note: Checking it turned up 2026121317142073, where an empty first argument is skipped, as findings F1.
	- Acceptance signoff: Self-closed: every point of the plan's list passed a check here. The calls in Decisions are each cheap to change.
	- Closed: 20261213-171503

- Filter options and --explain
	- ID: 2026121316111062
	- Type: Feature
	- Status: Done
	- Priority: High
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Prereq IDs: 2026121316111049
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- Every option under `Filters` in design.md is taken by `list` and `delete`.
		- Ages, sizes, regular expressions, and wildcard escapes are checked.
		- The errors that section names are caught, such as `--and` with `--or` and no brackets, or a `--widen` first in its group.
		- `--explain` prints the grouping and exits.
	- Decisions:
		- A filter value is checked where it's read, so the first error on the line is still the one printed. The grouping is checked after the per-command check. It's cheap to change.
		- An age is digits, an optional decimal part, and a unit. The units take the long forms, such as `hrs`, `weeks` and `months`, in any case. A bare `m` is an error, since it could be minutes or months. It's cheap to change, since it's one table.
		- A size needs a unit, and `B` is bytes. Units take any case, so `mb` is `MB`. A bare number could be bytes, but design.md says a size has a unit. It's cheap to change.
		- A regular expression uses Go's RE2 syntax. A wildcard is turned into an anchored RE2 expression, with `[...]` classes, `!` or `^` to negate one, and `*` and `?` matching a `/`. A `]` outside a class is plain text.
		- The escape names taken are the 5 pattern names in design.md, `ESCAPE_CHAR`, and `U+` with 1 to 6 hex digits, all upper case. shcl's other names, such as `TAB`, are an error, since a snapshot name can't have those characters. If that's wrong, it's one map. design.md says so.
		- `--widen` and `--not` have to be right before a filter option or a `[`. So `--not -i --inc a`, `--not --not`, and `--widen --widen` are errors. It's cheap to change.
		- `--explain` puts a bracket pair around every group. A user's bracket with one group in it is that group's pair, so it isn't doubled. It prints `-i` or `-ni` before each pattern where the case changes, rather than where they were typed, since a `-i` at the end of one group applies to the next. Without any filters it prints `No filters.`. design.md says so. It's cheap to change.
		- Patterns are always single-quoted in `--explain`, ages and sizes never, as in design.md's example.
	- Note: 20261213, existing asserts changed for values that are now checked. In dgk65, `--older-than -1d` became `1d`, and the dash-first value moved to `-exc-r -c`. Its line of every filter spelling got a filter inside each bracket and before `--widen`, and lost `--explain`, which now prints the grouping. In dgk66, `--older-than --donate` now exits 2 with `--donate` refused as an age, where it was the not-built text. dgk69 uses `1d` and `1GB` for ages and sizes in place of `x`, and puts filters around the grouping options. dgk6a expects the grouping text for a passing line with `--explain`. Everything else those tests check is unchanged.
	- Branch: alpha1-1-2026121316111062
	- Commit: 30155b4, 1496781
	- Test case: dgk6g `TestFilterValues`, dgk6h `TestFilterGrouping`, dgk6j `TestExplain`, dgk6k `TestGlobMatch`, dgk6p `TestExplainRoundTrip`, plus dgk65, dgk66, dgk69 and dgk6a.
	- Verified: 20261213, `cicd/lint.bash`, `go test ./...` and staticcheck passed. The new tests failed with the `--and` and `--or` check taken out, with the first-in-group `--widen` check out, with the `--not --widen` check out, with the empty bracket check out, with values not checked, with `--explain` left without brackets or case marks, and with `*` kept from matching a `/`.
	- Swept: `filterArg` is built only in `parseArgs`, and read only by `buildFilters`. Every option with `scope: filterCommands` is handled in `buildFilters` or `checkFilterValue`.
	- Verified: 20261214, on 1496781, `cicd/lint.bash`, `go test ./...` and staticcheck passed, and every point of the plan's list was checked. dgk6p reads 3000 random passing lines back from their `--explain` text and gets the same filters. It failed with a `'` left unescaped, with the case marks left out, with `--and` or `--or` dropped inside a bracket, and with `--not` printed before `--widen`.
	- Note: The `U+` in an escape has to be upper case, and its hex digits can be either case, so `◉U+2a◉` is taken.
	- Note: Checking it turned up 2026121317285669, where a wildcard with bytes that aren't UTF-8 is taken, as findings F2. `--explain` takes about 9 seconds on 100,000 nested brackets and 0.1 seconds on 10,000, so that wasn't filed.
	- Acceptance signoff: Self-closed: every point of the plan's list passed a check here. The calls in Decisions are each cheap to change. The lines added to design.md have their own `Check:` entry.
	- Closed: 20261213-172310

- An empty first argument is skipped, and the next one becomes the command
	- ID: 2026121317142073
	- Type: Bug
	- Status: Done
	- Closed: 20261214-013900
	- Severity: Avg
	- Opened: 20261213-171420
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Related IDs: 2026121316111049
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: `tuksnap "" list`, or `tuksnap ""`.
	- Incorrect behavior: `tuksnap "" list` runs `list`, and `tuksnap ""` says no command was given.
	- Expected behavior: Both say `""` isn't a command, and exit 2.
	- Reproduced: 20261213, on alpha1-1-2026121316111049 at 36a83c9, with a built binary.
	- Possible cause: `parseArgs` uses an empty `command` to mean none has been seen yet.
	- Estimated effort: Low
	- Origin: findings F1, found while checking 2026121316111049. Confirmed.
	- Cause: `parseArgs` used an empty `command` to mean none was seen yet. It now has a `hasCmd` flag.
	- Decisions: An empty first argument is a command, so it fails as `"" isn't a command`, like any other unknown word. It's cheap to change.
	- Test case: dgk66 `TestParseErrors`, with `["", "list"]` and `[""]` added. It failed before the fix and passes after.
	- Swept: `p.command` is read only in `parseArgs`, in the 3 places that tested for empty. All 3 now use `hasCmd`.
	- Acceptance signoff: Self-closed: mechanical, and pinned by a test that failed before the fix.
	- Branch: alpha1-1-2026121317142073

- A wildcard with bytes that aren't UTF-8 is taken, and matches U+FFFD in their place
	- ID: 2026121317285669
	- Type: Bug
	- Status: Done
	- Closed: 20261214-013900
	- Severity: Avg
	- Opened: 20261213-172856
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Related IDs: 2026121316111062
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Steps to reproduce: Run tuksnap list --inc with a pattern that has a 0xFF byte in it, such as $'a\xffb'.
	- Incorrect behavior: The line passes. globRegexp reads the byte as U+FFFD, so the pattern would match a name with U+FFFD there, and not one with the real byte. The same bytes in --inc-r are refused as invalid UTF-8.
	- Expected behavior: The wildcard is refused, as the regular expression is, or it matches the real byte. A Btrfs path can have bytes that aren't UTF-8.
	- Reproduced: 20261213, on 30155b4.
	- Note: Findings row F2, P2, from the check of 2026121316111062.
	- Cause: `globRegexp` decoded the pattern by rune, so a bad byte became U+FFFD.
	- Decisions: The wildcard is refused, as `--inc-r` is, rather than matching the raw byte. Names with bytes that aren't UTF-8 can't be matched by a wildcard, but `--inc-r` can't match them either. It's costly only if such names need wildcards, and then the fix is in `globRegexp`.
	- Test case: dgk6g `TestFilterValues`, with `a\xffb` and `\xff` added to the bad `--inc` values. It failed before the fix and passes after.
	- Swept: `globRegexp` is the only wildcard reader, called only by `checkFilterValue` outside tests.
	- Acceptance signoff: Self-closed: pinned by a test that failed before the fix, and the refusal matches the regex option.
	- Branch: alpha1-1-2026121317142073

- Per-command checks
	- ID: 2026121316111075
	- Type: Feature
	- Status: Done
	- Priority: Avg
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Parent ID: 2026121316111022
	- Prereq IDs: 2026121316111049
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- `delete` without a filter is an error.
		- `create` refuses a description that starts with `tuksnap_`.
		- Each command checks the arguments it needs, such as the snapshot that `rollback` goes back to.
		- Refusing to roll back the running root, `/usr`, or `/var` waits for a later step, since it needs the system.
	- Decisions:
		- The description is an option, `--desc[ription][=]TEXT`, since design.md says an argument without a dash is a target, and a last bare argument can't be told from a second one. If that's wrong, it's one table entry and the help line. It has a `Check:` entry.
		- A description takes only letters, digits, `_`, `-`, `.` and `:`, which ZFS and Btrfs both allow, and at most 222 bytes, so the whole name fits in 255. ZFS's space is left out. `tuksnap_` is refused whatever its case. It's cheap to change in `checkDesc`.
		- `rollback` takes exactly one target, the snapshot. `create` needs at least one. `auto`, `prune`, `install` and `uninstall` don't take any, since their targets come from the config, and allowing one later is the cheap direction. An empty target is an error on every command.
		- `delete` needs a filter that picks snapshots, so `-i`, a bracket or `--explain` alone doesn't count, and `delete --explain` without one is an error. The scope check still comes first, so its error is the one printed. It's cheap to change.
	- Note: Refusing to roll back the running root, `/usr` or `/var` is left for step 6 of the Plan, since it needs to look at the system. 20261214, existing asserts changed for lines that are now errors. In dgk64, each command runs with the least it needs, such as `create tank` and `rollback tank@x`, and the targets-after-`--` line uses `list` in place of `rollback`. In dgk65, `-force rollback` and `rollback -force` got a snapshot. dgk69 gives `rollback` and `create` a target. dgk6h runs its passing grouping lines with `list` in place of `delete`. Everything else those tests check is unchanged.
	- Branch: alpha1-1-2026121316111075
	- Commit: 51692ed, 35f6fe8
	- Test case: dgk74 `TestCommandArgs`, dgk75 `TestDescription`, dgk7e `TestDeleteNeedsAPickingFilter`, dgk7f `TestEmptyTargetEveryCommand`, plus dgk64, dgk65, dgk68, dgk69 and dgk6h.
	- Verified: 20261214, `cicd/lint.bash`, `go test ./...` and staticcheck passed. dgk74 or dgk75 failed with each of these taken out: the case-blind `tuksnap_` check, the call to `checkCommand`, the empty target check, the `--explain` exclusion in the delete check, the one-snapshot limit, the length limit, and the character set.
	- Swept: every command in `commands` has a case in `checkCommand` or takes any targets, as `list` does. `p.targets` is read only there. Every option with a scope other than `anyCommand` is checked in the scope loop.
	- Verified: 20261213, on 35f6fe8, `cicd/lint.bash`, `go test ./...` and staticcheck passed, and every point of the plan's list was checked, with a built binary too. dgk7e walks the option table, so every filter option that doesn't take a value fails alone on `delete`, and every one that takes a value passes. It failed with any filter counted as one that picks. dgk7f puts an empty target on every command, after `--` too. It failed with the empty target check taken out.
	- Acceptance signoff: Self-closed: every point of the plan's list passed a check here. The calls in Decisions are each cheap to change, and `--desc` has its own `Check:` entry.
	- Closed: 20261213-174037
	- 20261214: JC turned down `--desc`. `create` takes a target or name filters, then an optional description, in 2026121408385232.
	- 20261214: JC went back to `--desc` the same day, in 2026121408385232.

## Template

### Format

- Notes:

	- Only use rows that you actually need or expect will be filled in. Always fill in the title, ID, Type, Status, Opened and Created by.

	- The ID is the local time to the hundredth of a second. Opened is when it was written down, which may differ. (Use a keyboard macro and possibly something like project 'zuid' to generate.)

	- Status values meaning: Testing means the fix is in and checks are running or still to run. Waiting on signoff means automated testing passed. Moot means something else changed that made it irrelevant. Canceled means it still applies but was decided against. Waiting for testing means the fix is in and waits on a long CI run or an outside test host. Can't reproduce means a real attempt to reproduce it failed.

	- As issues are worked, and statuses change, place them in correct sorting order within the list:
		- First by status: Waiting for answers, Waiting on signoff, Testing, Waiting for testing, Can't reproduce, Stalled, Started, Queued, Done, Deferred, Canceled, Moot
		- Then by severity|priority: Critical, High, Avg, Low
		- Then by type: Bugs, [not bugs together]

	- Rows marked [Bug] are for bugs only, and rows marked [Feature] for features and enhancements. Priority and Severity share one row and one scale. Priority is for a Feature or Enhancement, and Severity for a Bug. Children are not nested. They sit at the top level and point back with Parent ID.

Template:

- Title
	- ID: YYYYmmDDHHMMSSNN
	- Type: [Bug|Feature|Enhancement|Task]
	- Status: [Queued|Waiting for answers|Waiting on signoff|Waiting for testing|Started|Testing|Stalled|Can't reproduce|Moot|Canceled|Deferred|Done]
	- Needs local test suite run?:
	- Needs external testing:
	- Priority [Feature|Enhancement] | Severity [Bug]: [Critical|High|Avg|Low]
	- Opened:
	- Opened by:
	- Assigned to:
	- Parent ID:
	- Prereq IDs:
	- Related IDs:
	- Target OS:
	- Test environment:
	- Version and build:
	- Requirements  [Feature]:
		- Hierarchical bulleted list.
	- Steps to reproduce [Bug]:
		- …
	- Incorrect behavior [Bug]:
	- Expected behavior [Bug]:
	- Reproduced [Bug]: [No, or when, where and how]
	- Possible cause [Bug]:
	- Actual cause [Bug]:
		- …
	- Estimated effort: [High|Avg|Low]
	- Actual effort: [High|Avg|Low]
	- Progress log:
		- …
	- Decisions:
		- …
	- Actual fix [Bug]:
	- Branch:
	- Commit:
	- Test case: [Reason not applicable, or CI test case #]
	- Acceptance signoff:
	- Superseded by ID:
	- Closed:

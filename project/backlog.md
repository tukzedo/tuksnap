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

- Milestone - v1.0.0-alpha.1, every command and option is parsed
	- ID: 2026121316111022
	- Type: Task
	- Status: Queued
	- Priority: High
	- Opened: 20261213-161110
	- Opened by: t00mietum
	- Target OS: Linux
	- Version and build: v1.0.0-alpha.1
	- Requirements:
		- The code builds, and responds to every command and option in design.md.
		- It checks the arguments against each other only. It doesn't look at the system, run `zfs` or `btrfs`, or read a config file.
		- The scope is step 1 of the Plan in design.md.

- Go program, version, and help
	- ID: 2026121316111035
	- Type: Task
	- Status: Queued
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

- Commands and common options
	- ID: 2026121316111049
	- Type: Feature
	- Status: Queued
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

- Filter options and --explain
	- ID: 2026121316111062
	- Type: Feature
	- Status: Queued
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

- Per-command checks
	- ID: 2026121316111075
	- Type: Feature
	- Status: Queued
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

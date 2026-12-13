<!-- markdownlint-disable MD007 -- Unordered list indentation -->
<!-- markdownlint-disable MD010 -- No hard tabs -->
<!-- markdownlint-disable MD055 -- Table pipe style -->
<!-- markdownlint-disable MD041 -- First line in a file should be a top-level heading -->

# tuksnap

tuksnap takes ZFS and Btrfs snapshots on a schedule, and prunes them on a grandfather-father-son plan. It can also list, create, delete, and roll back snapshots by hand, with filters to pick which ones. Cron starts it, and it's written in Go.

## Status

Just started. Nothing works yet.

## Layout

| Path        | What
| :---------- | :---
| `source/`   | the Go module
| `cicd/`     | lint and build scripts
| `project/`  | design and backlog
| `assets/`   | images and other static files

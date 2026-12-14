#!/usr/bin/env bash

##	- Purpose: Lint gate. gofmt is clean, go vet passes, and every shell file parses and passes shellcheck.
##	- Usage: cicd/lint.bash [--check]    (--check is the same thing, for the hooks)
##	History: At bottom of script.
##
##	Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)
##	Licensed under The MIT License (MIT). Full text at:
##		https://mit-license.org/
##	SPDX-License-Identifier: MIT

set -euo pipefail

repo="$(cd -P -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd -- "${repo}"
# Job count and low priority, the same as a cicd.bash run.
# shellcheck source=cicd/config.bash
source cicd/config.bash
fLowPriority

type -P go >/dev/null || { printf 'lint: go is missing\n' >&2; exit 2; }

fail=0

# gofmt prints the names of files that need formatting.
bad="$(gofmt -l source)"
if [[ -n ${bad} ]]; then printf 'lint: gofmt wants changes in:\n%s\n' "${bad}" >&2; fail=1; fi

(cd -- source && GOMAXPROCS="${BUILD_JOBS}" go vet -p "${BUILD_JOBS}" ./...) || { printf 'lint: go vet\n' >&2; fail=1; }

# Tracked and new files both, so a script nobody added yet still gets checked.
mapfile -t files < <(git ls-files --cached --others --exclude-standard | while IFS= read -r f; do
	[[ -f $f && ! -L $f ]] || continue
	case "$f" in
		*.bash | *.sh) printf '%s\n' "$f" ;;
	esac
done | LC_ALL=C sort -u)

# A gate handed nothing passes. Don't let it.
((${#files[@]} >= 1)) || { printf 'lint: found no shell files, expected at least one\n' >&2; exit 2; }

if type -P shellcheck >/dev/null; then
	for f in "${files[@]}"; do bash -n -- "$f" || { printf 'lint: %s: bash syntax\n' "$f" >&2; fail=1; }; done
	shellcheck -x -S style -f gcc -- "${files[@]}" || fail=1
else
	printf 'lint: shellcheck is missing\n' >&2
	fail=1
fi

if ((fail)); then
	printf 'lint: FAILED\n' >&2
	exit 1
fi
printf 'lint: ok (%d shell files)\n' "${#files[@]}"

##	History:
##		- 2026-12-12: Created.
##		- 2026-12-14: Takes the job count from config.bash, and runs at low priority. cicd.bash runs it as its lint step.

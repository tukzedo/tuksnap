#!/usr/bin/env bash

##	- Purpose: Lint gate. gofmt is clean, go vet and golangci-lint pass, and every shell file parses and passes shellcheck.
##	- Usage: cicd/lint.bash [--check]. --check is the same as running it without the flag, for the hooks.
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

# golangci-lint's errcheck is the only check here that catches a dropped write error. The lint run fails when golangci-lint is missing, as it does for a missing shellcheck, so the gate never passes without it.
golangci="$(fGoToolPath golangci-lint)"
if [[ -n ${golangci} ]]; then
	# A v1 first on PATH fails only on a flag that v2 has, which hides the cause, so the version is checked here.
	want="$(fGoToolWant golangci-lint || true)"; want="${want#v}"
	have="$("${golangci}" --version 2>/dev/null | sed -n 's/.* version v\{0,1\}\([0-9][0-9.]*\).*/\1/p;q' || true)"
	if [[ -n ${want} && ${have%%.*} != "${want%%.*}" ]]; then
		printf 'lint: %s is golangci-lint %s, but %s is recorded (go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v%s)\n' "${golangci}" "${have:-of unknown version}" "${want}" "${want}" >&2
		fail=1
	else
		(cd -- source && GOMAXPROCS="${BUILD_JOBS}" "${golangci}" run --concurrency "${BUILD_JOBS}" --output.text.colors=false ./...) || { printf 'lint: golangci-lint\n' >&2; fail=1; }
	fi
else
	printf 'lint: golangci-lint is missing (go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@%s)\n' "$(fGoToolWant golangci-lint || echo latest)" >&2
	fail=1
fi

# Tracked and new files both, so a script that hasn't been added yet is still checked.
mapfile -t files < <(git ls-files --cached --others --exclude-standard | while IFS= read -r f; do
	[[ -f $f && ! -L $f ]] || continue
	case "$f" in
		*.bash | *.sh) printf '%s\n' "$f" ;;
	esac
done | LC_ALL=C sort -u)

# A gate that isn't handed any files passes, so refuse to run with none.
((${#files[@]} >= 1)) || { printf "lint: didn't find any shell files, expected at least one\n" >&2; exit 2; }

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
##		- 2026-12-14: Runs golangci-lint, and fails when it's missing.
##		- 2026-12-14: Fails with both versions named when the golangci-lint it finds has a different major version from the recorded one.

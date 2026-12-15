#!/usr/bin/env bash

#  shellcheck disable=2034  ## 'variable appears unused.' Everything here is consumed by cicd.bash after sourcing.
#  shellcheck enable=require-variable-braces  ## Every expansion braced: "${var}", not "$var".

##	Purpose:
##		- Project settings for tuksnap's pipeline. cicd.bash stays generic.
##		- All paths are relative to the repo root; the engine cds there first.
##	History: At bottom of script.

##	Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)
##	Licensed under The MIT License (MIT). Full text at:
##		https://mit-license.org/
##	SPDX-License-Identifier: MIT


## Only allow running 'sourced'.
declare -i isSourced_t4sn9=0; [[ "${BASH_SOURCE[0]}" == "${0}" ]] || isSourced_t4sn9=1
((isSourced_t4sn9)) || { echo -e "\nError in $(basename "${BASH_SOURCE[0]}"): This script is meant to be 'sourced' from within another script.\n"; exit 1; }


APP_NAME="tuksnap"
EXE_NAME="tuksnap"

## The module root, and the main package under it.
GO_MODULE_DIR="source"
GO_MAIN_PKG="./cmd/tuksnap"

## Same flags at every build site, so a build can be rebuilt to the same checksum. -trimpath and -buildvcs=false keep the box and the repo state out, -buildid= drops the last stamp that varies, and -s -w make it smaller. CGO_ENABLED=0 and GOAMD64=v1 go with them.
GO_BUILD_FLAGS=(-trimpath -buildvcs=false)
GO_LDFLAGS_COMMON="-s -w -buildid="

## Recorded, compared, and warned about. Never installed or enforced.
GO_TOOL_VERSIONS=(
	"staticcheck=v0.7.0"
	"golangci-lint=v2.12.2"
	"govulncheck=v1.5.0"
)
TOOL_VERSIONS=(
	"shellcheck=0.11.0"
	"markdownlint=0.49.1"
)

## Half the cores, rounded down, or a quarter on a busy box (1-minute load over half the cores). HEAVY_JOBS is a quarter either way, for go test -race. Never under 1. fCpuJobs VAR CORES LOAD HEAVY sets VAR, with LOAD as the load average prints it.
fCpuJobs(){
	local -n jobs_cpuJ="$1"
	local -i cores=1 load100=0
	local load="${3:-0}" frac=""
	## Checked first, since arithmetic would run what a bad one holds.
	[[ "$2" =~ ^[1-9][0-9]{0,5}$ ]] && cores="$2"
	frac="${load#*.}"; [[ "${load}" == *.* ]] || frac=""; frac="${frac}00"
	if [[ "${load%%.*}" =~ ^[0-9]+$ && "${frac:0:2}" =~ ^[0-9]+$ ]]; then load100=$(( 10#${load%%.*} * 100 + 10#${frac:0:2} )); fi
	jobs_cpuJ=$(( cores / 2 ))
	if [[ "$4" == 1 ]] || (( load100 * 2 > cores * 100 )); then jobs_cpuJ=$(( cores / 4 )); fi
	(( jobs_cpuJ >= 1 )) || jobs_cpuJ=1
}
fCpuBudget(){
	local rest="" jobs=0
	if [[ -z "${cpuCores:-}" ]]; then
		cpuCores="$( nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 2 )"
	fi
	cpuLoad=""
	if [[ -r /proc/loadavg ]]; then read -r cpuLoad rest < /proc/loadavg || true
	else cpuLoad="$( sysctl -n vm.loadavg 2>/dev/null || true )"; cpuLoad="${cpuLoad#\{ }"; cpuLoad="${cpuLoad%% *}"; fi
	fCpuJobs jobs "${cpuCores}" "${cpuLoad}" 0; BUILD_JOBS="${jobs}"
	fCpuJobs jobs "${cpuCores}" "${cpuLoad}" 1; HEAVY_JOBS="${jobs}"
}
fCpuBudget
## Low priority for the caller, and so for everything it starts.
fLowPriority(){
	renice 19 -p "$$" >/dev/null 2>&1 || true
	if command -v ionice >/dev/null 2>&1; then ionice -c 3 -p "$$" >/dev/null 2>&1 || true; fi
}
## On PATH, else GOBIN, GOPATH's bin, or ~/.go/bin, where this box's go tools are.
fGoToolPath(){ local found="" dir="" goPath=""
	found="$( command -v "$1" 2>/dev/null || true )"
	goPath="$(go env GOPATH 2>/dev/null || true)"
	for dir in "$(go env GOBIN 2>/dev/null || true)" "${goPath:+${goPath%%:*}/bin}" "${HOME}/.go/bin"; do
		if [[ -z "${found}" && -n "${dir}" && -x "${dir}/$1" ]]; then found="${dir}/$1"; fi
	done
	echo "${found}"
}
## The recorded version of a go tool, from GO_TOOL_VERSIONS.
fGoToolWant(){ local spec=""
	for spec in "${GO_TOOL_VERSIONS[@]}"; do [[ "${spec%%=*}" == "$1" ]] && { echo "${spec#*=}"; return 0; }; done
	return 1
}

## The license is stock, so it stays as it came. lint.bash finds the shell files itself.
MD_LINT_GLOBS=(
	"README.md"
	"changelog.md"
	"project/*.md"
)

## Each run's output, GFS-rotated, for lint-report.bash.
LINT_LOG_DIR="cicd/artifacts/lint"

## Dogfood: the build goes into <dir>/tuksnap_versions/, GFS-rotated, with <dir>/dogfood_tuksnap linked to the newest. Not named tuksnap, since that's for the first release, in the system path. TUKSNAP_CICD_DOGFOOD_DIR moves it, for a test.
DOGFOOD_DIRS=("${TUKSNAP_CICD_DOGFOOD_DIR:-${HOME}/.local/bin}")
DOGFOOD_LINK="dogfood_tuksnap"
## 10 at most: 5 recent, 2 daily, 1 weekly, 1 monthly, and the first.
DOGFOOD_KEEP=(GFS_KEEP_FREQUENT=5 GFS_KEEP_HOURLY=0 GFS_KEEP_DAILY=2 GFS_KEEP_WEEKLY=1 GFS_KEEP_MONTHLY=1 GFS_KEEP_YEARLY=0)


##	History:
##		- 2026-12-14: Created, trimmed from flisty's. No dogfood, publish, or suite yet.
##		- 2026-12-14: fGoToolPath moved here from cicd.bash, so lint.bash finds golangci-lint the same way.
##		- 2026-12-15: Dogfood folder, link name, and how many copies to keep.

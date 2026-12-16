#!/usr/bin/env bash

##	- Purpose: Stand-in for zfs and btrfs in tests. It replies to the read-only calls from fixture files and refuses anything else.
##	- Usage: Install it as zfs and btrfs, with TUKSNAP_STANDIN set to the fixture folder.
##		- Each call is logged to ${TUKSNAP_STANDIN}/calls as "<name> <args>".
##		- The fixture is ${TUKSNAP_STANDIN}/<name> <args, with / as %> plus .out, and an optional .err and .rc.
##		- An optional .until names another call. Until it's made, the call replies from .until.out, .until.err, and .until.rc instead.
##	- It uses builtins only, so it works under whatever PATH a test sets.
##
##	Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)
##	Licensed under The MIT License (MIT). Full text at:
##		https://mit-license.org/
##	SPDX-License-Identifier: MIT

set -uo pipefail

name="${0##*/}"
dir="${TUKSNAP_STANDIN:?}"
line="${name}${*:+ $*}"
printf '%s\n' "${line}" >> "${dir}/calls"

allowed=0
case "${name} ${1:-} ${2:-}" in
	"zfs list "*) allowed=1 ;;
	"btrfs subvolume list") allowed=1 ;;
	"btrfs qgroup show") allowed=1 ;;
	"btrfs quota status") allowed=1 ;;
	# Only -s and a path are allowed, since -w starts a rescan.
	"btrfs quota rescan") [[ $# == 4 && "${3}" == "-s" ]] && allowed=1 ;;
	# A second argument sets the label.
	"btrfs filesystem label") [[ $# == 3 ]] && allowed=1 ;;
esac
if [[ "${allowed}" != 1 ]]; then
	printf 'REFUSED %s\n' "${line}" >> "${dir}/calls"
	printf '%s: the stand-in refuses this: %s\n' "${name}" "${line}" >&2
	exit 97
fi

fixture="${dir}/${line//\//%}"
if [[ ! -f "${fixture}.out" ]]; then
	printf '%s: the stand-in has no fixture for: %s\n' "${name}" "${line}" >&2
	exit 98
fi
# The .until check below lets a test change state partway through a run.
if [[ -f "${fixture}.until" ]]; then
	read -r untilCall < "${fixture}.until"
	made=0
	while IFS= read -r l || [[ -n "${l}" ]]; do [[ "${l}" == "${untilCall}" ]] && made=1; done < "${dir}/calls"
	[[ "${made}" == 0 ]] && fixture="${fixture}.until"
fi
while IFS= read -r l || [[ -n "${l}" ]]; do printf '%s\n' "${l}"; done < "${fixture}.out"
if [[ -f "${fixture}.err" ]]; then
	while IFS= read -r l || [[ -n "${l}" ]]; do printf '%s\n' "${l}" >&2; done < "${fixture}.err"
fi
rc=0
[[ -f "${fixture}.rc" ]] && read -r rc < "${fixture}.rc"
exit "${rc}"

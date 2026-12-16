#!/usr/bin/env bash

#  shellcheck disable=1091  ## 'source is valid here, but shellcheck doesn't know the path to it.'
#  shellcheck disable=2034  ## 'variable appears unused.' Complains about valid use of variable indirection (e.g. later use of local -n var=$1)
#  shellcheck disable=2153  ## 'Possible misspelling.' False hits on vars assigned in the sourced config.bash.
#  shellcheck disable=2154  ## 'referenced but not assigned.' False hit on trap strings that assign the var they use (rc=$?).
#  shellcheck disable=2155  ## 'Declare and assign separately to avoid masking return values.' Cumbersome and unnecessary.
#  shellcheck disable=2317  ## 'Can't reach.' (I.e. an 'exit' is used for debugging - and makes an unusable visual mess.)
#  shellcheck enable=require-variable-braces  ## Every expansion braced: "${var}", not "$var".

##	- Purpose: Local CI/CD pipeline for tuksnap. Project settings are in config.bash.
##	- Steps run in order, and any error aborts before the next step:
##	   lint, build, tests, dogfood
##	- Syntax:
##	  cicd/cicd.bash [options]
##	  Options:
##	   -q, --quiet         quiet and unattended, with no prompt
##	   -y, --yes           unattended, with no prompt, but not quiet
##	   -m, --message MSG   commit message for the publish stage, which doesn't exist yet, so it's unused
##	       --msg MSG       alias for --message
##	   --no-lint           skip lint
##	   --no-build          skip the build
##	   --no-test           skip the tests
##	   --no-dogfood        skip the dogfood step, which puts the build in ~/.local/bin/tuksnap_versions/
##	                       and links ~/.local/bin/dogfood_tuksnap to it
##	   --quick             what fits in about 10 minutes. Nothing here is slow yet, so it's the same as no flags
##	   --long              everything. Nothing here takes hours yet, so it's the same as no flags
##	       --slow          alias for --long
##	   --leakcheck         run every leak check. There are none yet, and the backlog has an item for them
##	   --no-leakcheck      skip the leak checks
##	   --no-container      run on this box. There's no container yet, so every run does
##	   --no-remote         skip other hosts and VMs. There are none yet
##	   --no-sync           skip the remote sync. There's none yet
##	   --backlog-run-quick [AREA...]
##	                       what a backlog worker runs before it commits, every area or only those named:
##	                         lint    every lint and format check, and the test IDs
##	                         build   the native build
##	                         unit    the Go tests, with -race
##	   --gate [AREA...]    alias for --backlog-run-quick
##	   --backlog-run-full  what a backlog round runs once at its end, which is every check of a plain run
##	   --merge-gate        the same checks, before a merge to main
##	       --ci            alias for --merge-gate
##	                       None of those three dogfoods, publishes, commits, pushes, installs, syncs,
##	                       prompts, or rewrites a tracked file.
##	   --keep-temp         keep the run's temp folder, and say where it is at the end
##	   --list              print the steps and test IDs the other options would run, and run nothing
##	   -h, --help          show this help
##	- There's no publish stage yet, so no run prompts for a commit message.
##	- CICD_MEM_CAP caps the run's memory, with no swap. It takes a size such as 24g, or none.
##	  The default is a third of RAM, from 4g to 32g.

##	History: At bottom of script.

##	Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)
##	Licensed under The MIT License (MIT). Full text at:
##		https://mit-license.org/
##	SPDX-License-Identifier: MIT


if (( BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 404 )); then
	printf '%s\n' "${0##*/}: needs bash 4.4 or newer, and this is bash ${BASH_VERSION}. On macOS, install one with 'brew install bash' and put it first on PATH." >&2; exit 1
fi
set -Eeuo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${here}/.." && pwd)"
export PATH="${HOME}/.local/bin:${PATH}"   ## tools installed by npm under the user prefix, such as markdownlint, come first
source "${here}/config.bash"
## Go takes only a .git folder for a repo, so from a hook's worktree it stamps the wrong one.
export GOFLAGS="${GOFLAGS:+${GOFLAGS} }-buildvcs=false"
source "${here}/utility/include/gfs-rotate.bash"
source "${here}/utility/include/go-test-lines.bash"
source "${here}/utility/include/safe-rm.bash"
## The memory cap has no swap, and is checked before anything starts. The whole run starts again once under a user scope at the cap. That scope is first in line for the OOM killer. A step killed at the cap exits 137.
source "${here}/utility/include/mem-cap.bash"
fMemCap || exit 2
fMemScope "${here}/${BASH_SOURCE[0]##*/}" "$@"
fLowPriority
cd "${root}"
stamp="$(date +%Y%m%d-%H%M%S)"

declare -i __wasLastEchoBlank=0
fEcho_ResetBlankCounter(){ __wasLastEchoBlank=0; }
fEcho_Clean(){
	if [[ -n "${1:-}" ]]; then printf '%s\n' "$*"; __wasLastEchoBlank=0
	elif ((! __wasLastEchoBlank)); then echo; __wasLastEchoBlank=1; fi
}
fEcho(){       if [[ -n "$*"     ]]; then fEcho_Clean "[ $* ]"; else fEcho_Clean ""; fi; }
fEcho_Force(){ fEcho_ResetBlankCounter; fEcho "$*"; }
__letterbox="•••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••"
fSection(){ fCpuBudget; fEcho_Clean; fEcho_Clean "${__letterbox}"; fEcho "$*"; [[ "${stagePause:-0}" == 0 ]] || sleep "${stagePause}"; }
declare -A stepTitle=([lint]="Lint" [build]="Build" [unit]="Tests" [dogfood]="Dogfood")
stepList=(); stepTotal=0; stepName=""; stepWhere=""
fStepTime(){
	if [[ "${EPOCHREALTIME:-}" =~ ^([0-9]+)[.,]([0-9]{2}) ]]; then printf '%(%Y%m%d-%H%M%S)T.%s' "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}"
	else printf '%(%Y%m%d-%H%M%S)T.00' -1; fi
}
fStepOf(){ local i; for i in "${!stepList[@]}"; do [[ "${stepList[i]}" != "$1" ]] || { printf 'Step %s of %s' "$((i + 1))" "${stepTotal}"; return 0; }; done ;}
fStep(){ stepName="${stepTitle[$1]:-$1}"; stepWhere="$(fStepOf "$1")"; fSection "$(fStepTime): ${stepWhere}; Starting ${stepName}" ;}
## A step ends as PASS, or as FAIL from the exit trap when the step was left open by a failure.
fStepEnd(){ [[ -n "${stepName}" ]] || return 0; fEcho "$(fStepTime): ${stepWhere}; ${1:-PASS} ${stepName}"; stepName="" ;}
fDie(){ { fEcho_Force "FAILED: $*"; } >&2; exit 1; }
fUsage(){ fEcho_Clean "$*" >&2; exit 2; }

assumeYes=0; quiet=0; leakOpt=""; doLint=1; doBuild=1; doTest=1; doDogfood=1; cliMessage=""
gate=0; gateAreas=(); handsOff=""; aliasNote=""; keepTemp=0; listOnly=0; stageOpts=()
while (($#)); do case "$1" in
	-q|--quiet)               quiet=1; assumeYes=1; shift ;;
	-y|--yes)                 assumeYes=1; shift ;;
	--no-lint)                doLint=0; stageOpts+=("$1"); shift ;;
	--no-build)               doBuild=0; stageOpts+=("$1"); shift ;;
	--no-test)                doTest=0; stageOpts+=("$1"); shift ;;
	--no-dogfood)             doDogfood=0; stageOpts+=("$1"); shift ;;
	--quick|--long|--slow)    stageOpts+=("$1"); shift ;;
	--leakcheck|--no-leakcheck)
		[[ -z "${leakOpt}" || "${leakOpt}" == "$1" ]] || fUsage "--leakcheck and --no-leakcheck are opposites; give one."
		leakOpt="$1"; shift ;;
	## Nothing runs in a container or on another box, and nothing syncs yet, so what these 3 options ask for is already the case.
	--no-container|--no-remote|--no-sync) shift ;;
	--message=*|--msg=*|-m=*) cliMessage="${1#*=}"; stageOpts+=("${1%%=*}"); shift ;;
	-m|--message|--msg)       cliMessage="${2-}"; stageOpts+=("$1"); shift; (($#)) && shift ;;
	--backlog-run-quick|--gate)
		[[ "$1" == --gate ]] && aliasNote="--gate is another name for --backlog-run-quick"
		gate=1; assumeYes=1; shift
		while (($#)) && [[ "$1" != -* ]]; do gateAreas+=("$1"); shift; done ;;
	--backlog-run-full|--merge-gate|--ci)
		[[ -z "${handsOff}" || "${handsOff}" == "${1/#--ci/--merge-gate}" ]] || fUsage "--backlog-run-full and --merge-gate are separate runs; give one."
		[[ "$1" == --ci ]] && aliasNote="--ci is another name for --merge-gate"
		handsOff="${1/#--ci/--merge-gate}"; assumeYes=1; shift ;;
	--keep-temp)              keepTemp=1; shift ;;
	--list)                   listOnly=1; shift ;;
	-h|--help)                sed -n '/^##	- Purpose:/,/^##	History:/p' "${BASH_SOURCE[0]}" | sed '$d; s/^##	\{0,1\}//'; exit 0 ;;
	*) fUsage "unknown option: ${1} (try --help)" ;;
esac; done

gateName="--backlog-run-quick"; [[ "${aliasNote}" == --gate* ]] && gateName="--gate"
if [[ -n "${handsOff}" ]] && ((gate)); then fUsage "${handsOff} and ${gateName} are separate runs; give one."; fi
gateAreasAll=(lint build unit)
for a in "${gateAreas[@]:-}"; do
	[[ -z "${a}" || " ${gateAreasAll[*]} " == *" ${a} "* ]] || fUsage "${gateName}: no area '${a}'. Areas: ${gateAreasAll[*]}"
done
if ((gate && ${#stageOpts[@]})); then fUsage "${gateName} runs a fixed set of checks and takes no stage options (got: ${stageOpts[*]})"; fi
for a in "${stageOpts[@]:-}"; do
	case "${a}" in
		--quick)            [[ " ${stageOpts[*]} " != *" --long "* && " ${stageOpts[*]} " != *" --slow "* ]] || fUsage "--quick and --long are opposites; give one."
		                    [[ -z "${handsOff}" ]] || fUsage "${handsOff} runs every check of a plain run, so it takes no --quick." ;;
		-m|--message|--msg) [[ -z "${handsOff}" ]] || fUsage "${handsOff} never publishes, so it takes no ${a}." ;;
	esac
done
if ((keepTemp && listOnly)); then fUsage "--list runs nothing, so --keep-temp has nothing to keep; give one."; fi
[[ -z "${aliasNote}" ]] || { fEcho_Clean; fEcho_Clean "${aliasNote}"; }

## A run's temp files go in one folder, ${HOST_TEMP}/<app>/<start time>_<NNN>. TMPDIR, TEMP, and TMP point into it. Its run.pid marks it as a run's, and is checked again before removal.
runTmp=""; runName=""; runRe='^[0-9]{8}-[0-9]{6}_[0-9]{3}$'
tidyGone=(); declare -i tidyFreed=0
## Apparent size, since what ZFS reports on disk is compressed and lags fresh writes.
fDirBytes(){ local out=""; out="$(du -sbx -- "$1" 2>/dev/null)" || out=0; echo "${out%%[[:space:]]*}" ;}
## Removes the project's own run folders over 2 days old whose run is gone.
fSweepRuns(){
	local d pid size
	local -i nStale=0
	while IFS= read -r d; do
		[[ "${d##*/}" =~ ${runRe} && "${d}" != "${runTmp}" && -f "${d}/run.pid" && ! -L "${d}" ]] || continue
		pid=""; read -r pid < "${d}/run.pid" || true
		if [[ "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null; then continue; fi
		size="$(fDirBytes "${d}")"
		if fSafeRm "${d}" >/dev/null; then nStale+=1; tidyFreed+=size; fi
	done < <(find "${runRoot}" -mindepth 1 -maxdepth 1 -type d -mtime +1 2>/dev/null || true)
	((nStale == 0)) || tidyGone+=("${nStale} stale run folder(s)")
}
fRunTmpDone(){
	local rc="${1:-0}" size="" list=""
	((rc == 0)) || fStepEnd FAIL
	[[ -n "${runTmp}" ]] || return 0
	if ((keepTemp)); then fEcho_Clean; fEcho_Clean "Kept the temp folder: ${runTmp}"; fEcho_Clean; fi
	if ((! keepTemp)) && [[ "${runName}" =~ ${runRe} && -f "${runTmp}/run.pid" ]]; then
		size="$(fDirBytes "${runTmp}")"
		if fSafeRm "${runTmp}" >/dev/null; then tidyGone+=("the run folder"); tidyFreed+=size; fi
	fi
	if ((! ${#tidyGone[@]})); then fEcho_Clean "Cleanup: nothing to remove"; fEcho_Clean; return 0; fi
	printf -v list '%s, ' "${tidyGone[@]}"
	fEcho_Clean "Cleanup: removed ${list%, }; freed about $(numfmt --to=si --suffix=B "${tidyFreed}" 2>/dev/null || echo "${tidyFreed} bytes")"
	fEcho_Clean
}
fTmpDone(){ ((keepTemp)) || rm -f -- "$@" ;}
if ((! listOnly)); then
	## Resolved once, so every path under it is spelled the same, since macOS's temp folder is behind a link.
	HOST_TEMP="$(realpath -e -- "${HOST_TEMP:-${TMPDIR:-/tmp}}")" || fDie "no temp folder at ${HOST_TEMP:-${TMPDIR:-/tmp}}"
	export HOST_TEMP
	runRoot="${HOST_TEMP}/${APP_NAME}"
	mkdir -p -- "${runRoot}" || fDie "can't make ${runRoot}"
	## A plain mkdir, so a name already taken by another run fails and the counter goes on.
	for ((runSeq = 1; runSeq < 1000; runSeq++)); do
		printf -v runTmp '%s/%s_%03d' "${runRoot}" "${stamp}" "${runSeq}"
		mkdir -- "${runTmp}" 2>/dev/null && break
		runTmp=""
	done
	[[ -n "${runTmp}" ]] || fDie "can't make a run folder in ${runRoot}"
	runName="${runTmp##*/}"
	echo "$$" > "${runTmp}/run.pid"
	trap 'fRunTmpDone "$?"' EXIT
	trap 'exit 130' INT; trap 'exit 143' TERM
	export TMPDIR="${runTmp}" TEMP="${runTmp}" TMP="${runTmp}"
	fSweepRuns
fi

stagePause=0.4; ((assumeYes)) && stagePause=0

trap 'rc=$?; printf "\n[ CICD ABORTED (exit %s) at line %s: %s ]\n" "${rc}" "${LINENO}" "${BASH_COMMAND}" >&2; exit "${rc}"' ERR

fGlobFiles(){ ## OUT_ARRAY GLOB...
	local -n out_gF="$1"; shift
	local g f hadNullglob=0
	out_gF=()
	shopt -q nullglob && hadNullglob=1; shopt -s nullglob
	for g in "$@"; do for f in ${g}; do [[ -f "${f}" ]] && out_gF+=("${f}"); done; done
	((hadNullglob)) || shopt -u nullglob
}

fToolVersion(){
	case "$1" in
		shellcheck)   shellcheck --version 2>/dev/null | awk '$1=="version:"{print $2}' ;;
		markdownlint) markdownlint --version 2>/dev/null || npx --no-install markdownlint --version 2>/dev/null ;;
	esac
}

fStageLint(){
	local mdFiles=() toolDrift=() toolSpec toolName toolWant toolPath toolHave
	command -v go >/dev/null 2>&1 || fDie "go toolchain not installed"
	## gofmt, go vet, golangci-lint, and bash -n and shellcheck on every shell file.
	"${here}/lint.bash" || fDie "lint.bash findings"
	toolPath="$(fGoToolPath staticcheck)"
	if [[ -n "${toolPath}" ]]; then
		(cd "${root}/${GO_MODULE_DIR}" && GOMAXPROCS="${BUILD_JOBS}" "${toolPath}" ./...) || fDie "staticcheck findings"
		fEcho_Clean "staticcheck: clean"
	else
		fEcho "WARNING: staticcheck skipped (not installed: go install honnef.co/go/tools/cmd/staticcheck@v0.7.0)"
	fi
	fGlobFiles mdFiles "${MD_LINT_GLOBS[@]}"
	((${#mdFiles[@]})) || fDie "MD_LINT_GLOBS didn't match any markdown files"
	if command -v markdownlint >/dev/null 2>&1; then
		markdownlint "${mdFiles[@]}"
		fEcho_Clean "markdownlint: clean (${#mdFiles[@]} file(s))"
	else
		fEcho "WARNING: markdownlint skipped (not installed: npm install -g markdownlint-cli)"
	fi
	for toolSpec in "${GO_TOOL_VERSIONS[@]}"; do
		toolName="${toolSpec%%=*}"; toolWant="${toolSpec#*=}"
		toolPath="$(fGoToolPath "${toolName}")"
		[[ -n "${toolPath}" ]] || continue
		toolHave="$( go version -m "${toolPath}" 2>/dev/null | awk '$1=="mod"{print $3; exit}' || true )"
		[[ "${toolHave}" == "${toolWant}" ]] || toolDrift+=( "${toolName} ${toolHave:-unknown} (recorded ${toolWant})" )
	done
	for toolSpec in "${TOOL_VERSIONS[@]}"; do
		toolHave="$(fToolVersion "${toolSpec%%=*}" || true)"
		[[ -z "${toolHave}" || "${toolHave}" == "${toolSpec#*=}" ]] || toolDrift+=("${toolSpec%%=*} ${toolHave} (recorded ${toolSpec#*=})")
	done
	((${#toolDrift[@]} == 0)) || fEcho "WARNING: tool versions differ from the recorded set: ${toolDrift[*]}"
	"${here}/utility/test-id.bash" --check -q || fDie "test IDs (see above)"
	fEcho_Clean "test IDs: every test has its own"
}
## The build time is the commit time rather than the clock, so the same source builds to the same bytes.
fGoBuildEpoch(){ git log -1 --format=%ct 2>/dev/null || echo 0 ;}
fNativeBuild(){
	local out="${root}/${GO_MODULE_DIR}/${EXE_NAME}" line=""
	(cd "${root}/${GO_MODULE_DIR}" && export CGO_ENABLED=0 GOAMD64=v1 \
		&& go build "${GO_BUILD_FLAGS[@]}" -p "${BUILD_JOBS}" -ldflags "${GO_LDFLAGS_COMMON} -X main.buildEpoch=$(fGoBuildEpoch)" -o "${out}" "${GO_MAIN_PKG}") \
		|| fDie "go build failed"
	line="$("${out}" --version | head -n 1)" || fDie "the build doesn't run: ${GO_MODULE_DIR}/${EXE_NAME} --version"
	fEcho_Clean "go build: ${line} -> ${GO_MODULE_DIR}/${EXE_NAME}"
}
fUnitTests(){
	local log="" rc=0 race=(-race)
	## -race needs cgo and a C compiler.
	if [[ "$(go env CGO_ENABLED 2>/dev/null)" != 1 ]] || ! command -v "$(go env CC 2>/dev/null || echo gcc)" >/dev/null 2>&1; then
		race=(); fEcho "WARNING: go test runs without -race, since -race needs cgo and a C compiler"
	fi
	log="$(mktemp "${runTmp}/gotest.XXXXXX")"
	## -count=1, since a cached pass proves nothing. -race is one of the hard steps.
	(cd "${root}/${GO_MODULE_DIR}" && GOMAXPROCS="${HEAVY_JOBS}" go test "${race[@]}" -p "${HEAVY_JOBS}" -count=1 -v ./...) >"${log}" 2>&1 || rc=$?
	fGoTestLines "${log}" "${root}/${GO_MODULE_DIR}"
	if ((rc)); then
		grep -vE '^ *(=== (RUN|PAUSE|CONT|NAME)|--- (PASS|SKIP))' "${log}" || true
		fTmpDone "${log:?}"
		fDie "go test failures"
	fi
	fTmpDone "${log:?}"
}
## Sets $1 to the newest copy in the versions folder given as $2. Each file name ends in a sortable timestamp, so the last name in sort order is the newest. $1 is empty when there's no copy.
fDogfoodNewest(){ local -n newest_dfN="$1"; local hadNullglob=0 copies=()
	shopt -q nullglob && hadNullglob=1; shopt -s nullglob
	copies=("$2/${EXE_NAME}"_*.bin)
	((hadNullglob)) || shopt -u nullglob
	newest_dfN=""; ((! ${#copies[@]})) || newest_dfN="${copies[-1]}"
}
## A new copy per build, never an overwrite, so a running one is left alone. The same bytes as the newest copy aren't copied again.
fDogfood(){
	local src="${root}/${GO_MODULE_DIR}/${EXE_NAME}" base="" vdir="" link="" newest="" line=""
	[[ -x "${src}" ]] || fDie "no build to dogfood at ${GO_MODULE_DIR}/${EXE_NAME}"
	for base in "${DOGFOOD_DIRS[@]}"; do
		vdir="${base}/${EXE_NAME}_versions"; link="${base}/${DOGFOOD_LINK}"
		[[ ! -e "${link}" || -L "${link}" ]] || fDie "${link} exists but isn't a link, so it's left alone"
		mkdir -p -- "${vdir}" || fDie "can't make ${vdir}"
		fDogfoodNewest newest "${vdir}"
		if [[ -n "${newest}" ]] && cmp -s -- "${src}" "${newest}"; then
			fEcho_Clean "dogfood: ${newest##*/} is already this build"
		else
			install -m 755 -- "${src}" "${vdir}/${EXE_NAME}_${stamp}.bin" || fDie "can't copy the build to ${vdir}"
			(export "${DOGFOOD_KEEP[@]}"; gfs_rotate "${vdir}" "${EXE_NAME}" bin) || fDie "can't rotate ${vdir}"
			fDogfoodNewest newest "${vdir}"
		fi
		[[ -n "${newest}" ]] || fDie "nothing in ${vdir} after the copy"
		ln -sfn -- "${newest}" "${link}" || fDie "can't link ${link}"
		line="$("${link}" --version | head -n 1)" || fDie "the dogfood doesn't run: ${link} --version"
		fEcho_Clean "dogfood: ${link} -> ${EXE_NAME}_versions/${newest##*/} (${line})"
	done
}
fListTests(){
	local title="$1" lines="" each=()
	shift
	lines="$("${here}/utility/test-id.bash" --list --root "${root}" "$@")" || fDie "can't list the tests in $*"
	fEcho_Clean
	fEcho_Clean "${title}: $(grep -c . <<< "${lines}" || true) test(s)"
	[[ -z "${lines}" ]] || { mapfile -t each <<< "${lines}"; printf '  %s\n' "${each[@]}"; }
}
fCpuPlan(){ fEcho_Clean "Cores ...............: ${BUILD_JOBS} of ${cpuCores}, ${HEAVY_JOBS} for the hard steps (load ${cpuLoad:-unknown}), at low priority"
	if [[ "${CICD_MEM_SCOPED:-none}" != none ]]; then fEcho_Clean "Memory cap ..........: ${CICD_MEM_SCOPED^^}, no swap (CICD_MEM_CAP; a step over it exits 137)"
	elif [[ "${memCap}" == none ]]; then fEcho_Clean "Memory cap ..........: none (CICD_MEM_CAP=none)"
	else fEcho_Clean "Memory cap ..........: none (no systemd user scope here)"; fi
}
fRunStep(){
	fStep "$1"
	case "$1" in
		lint)  fStageLint ;;
		build) fNativeBuild ;;
		unit)  fUnitTests ;;
		dogfood) fDogfood ;;
	esac
	fStepEnd
}
fListStep(){
	case "$1" in
		lint|build|dogfood) fEcho_Clean; fEcho_Clean "$(fStepOf "$1")  ${stepTitle[$1]}: no test IDs" ;;
		unit)       fListTests "$(fStepOf "$1")  ${stepTitle[$1]}" go ;;
	esac
}

#•••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••
## --backlog-run-quick has no prompt, log, dogfood, or publish.
if ((gate)); then
	gateOff=()
	for a in "${gateAreasAll[@]}"; do
		if ((! ${#gateAreas[@]})) || [[ " ${gateAreas[*]} " == *" ${a} "* ]]; then stepList+=("${a}"); else gateOff+=("${a}"); fi
	done
	stepTotal="${#stepList[@]}"
	fEcho_Clean
	fEcho_Clean "${APP_NAME} backlog quick run: ${stepList[*]}"
	fEcho_Clean "Repo root ...........: ${root}"
	fCpuPlan
	((! ${#gateOff[@]})) || fEcho_Clean "Left out ............: ${gateOff[*]} (not named)"
	if ((listOnly)); then
		for a in "${stepList[@]}"; do fListStep "${a}"; done
		fEcho_Clean
		exit 0
	fi
	for a in "${stepList[@]}"; do fRunStep "${a}"; done
	fSection "${APP_NAME} backlog quick run: passed."
	fEcho_Clean
	exit 0
fi

#•••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••••
((! doLint))  || stepList+=(lint)
((! doBuild)) || stepList+=(build)
((! doTest))  || stepList+=(unit)
## Dogfood runs only after this run's build, so an old one is never passed off as new.
dogfoodOff=""
if [[ -n "${handsOff}" ]]; then dogfoodOff="(${handsOff} never dogfoods)"
elif ((! doDogfood)); then dogfoodOff="(skipped --no-dogfood)"
elif ((! doBuild)); then dogfoodOff="(skipped, since --no-build leaves nothing new)"
else stepList+=(dogfood); fi
stepTotal="${#stepList[@]}"
fOffWhy(){ echo "(skipped --no-$1)" ;}

fEcho_Clean
if [[ -n "${handsOff}" ]]; then
	fEcho_Clean "${APP_NAME} ${handsOff#--}: every check of a plain run; nothing is synced, dogfooded, published or rewritten"
else
	fEcho_Clean "${APP_NAME} local CI/CD"
fi
fEcho_Clean
fEcho_Clean "Repo root ...........: ${root}"
fCpuPlan
fEcho_Clean "Container ...........: none yet, everything runs on this box"
fEcho_Clean "Remote sync .........: none yet"
if ((doLint)); then fEcho_Clean "Lint ................: gofmt, go vet, golangci-lint, shellcheck, test IDs  (+ staticcheck, markdownlint if installed)"
else fEcho_Clean "Lint ................: $(fOffWhy lint)"; fi
if ((doBuild)); then fEcho_Clean "Build ...............: ${GO_MODULE_DIR}/${EXE_NAME}, stamped with the commit time"
else fEcho_Clean "Build ...............: $(fOffWhy build)"; fi
if ((doTest)); then fEcho_Clean "Tests ...............: go test -race"
else fEcho_Clean "Tests ...............: $(fOffWhy test)"; fi
fEcho_Clean "Leak checks .........: none yet${leakOpt:+ (${leakOpt} has nothing to change)}"
fEcho_Clean "Other hosts .........: none yet"
if [[ -z "${dogfoodOff}" ]]; then fEcho_Clean "Dogfood .............: ${DOGFOOD_DIRS[*]/%//${DOGFOOD_LINK}}, linked to the newest in ${EXE_NAME}_versions/"
else fEcho_Clean "Dogfood .............: ${dogfoodOff}"; fi
fEcho_Clean "Publish .............: none yet${cliMessage:+ (the message goes unused)}"
fEcho_Clean
fEcho_Clean "Fail-fast: any error aborts before the next step."

if ((listOnly)); then
	for a in "${stepList[@]}"; do fListStep "${a}"; done
	fEcho_Clean
	exit 0
fi

## Tee the rest of the run to a gitignored log, for lint-report.bash.
if [[ -n "${LINT_LOG_DIR:-}" ]] && mkdir -p "${root}/${LINT_LOG_DIR}" 2>/dev/null; then
	gfs_rotate "${root}/${LINT_LOG_DIR}" run log >/dev/null 2>&1 || true
	exec > >(tee "${root}/${LINT_LOG_DIR}/run_${stamp}.log") 2>&1
	## Wait for tee to drain, else the prompt comes back mid-flush.
	teePid=$!
	trap 'fRunTmpDone "$?"; exec 1>&- 2>&-; wait "${teePid}" 2>/dev/null' EXIT
fi

for a in "${stepList[@]}"; do fRunStep "${a}"; done

fSection "${APP_NAME} CI/CD: done."
fEcho_Clean


##	History:
##		- 2026-12-14: Created, trimmed from flisty's: the standard flags, step lines, temp folder, lint, build, and tests. No container, sync, dogfood, publish, fuzz, leak checks, or other hosts yet.
##		- 2026-12-15: Dogfood step, into a GFS-rotated ~/.local/bin/tuksnap_versions/ with dogfood_tuksnap linked to the newest. --no-dogfood skips it.

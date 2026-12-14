#!/usr/bin/env bash
# shellcheck disable=SC2317  ## unreachable-after-exit false positives in dispatchers

##	Purpose:
##		- One-line installer for tuksnap. Finds the newest stable or dev release on GitHub, checks the binary for this OS and CPU against the release's sums file, and puts it in /usr/local/sbin, or in ~/.local/bin for one account.
##		- Says what it'll do and asks first, unless given --yes. When the same bytes are already in place it changes nothing, so it's safe to run again.
##		- Runs on Bash 3.2 and up, so no namerefs, mapfile, or associative arrays. Needs curl or wget, and one of sha256sum, shasum, or openssl.
##	Syntax:
##		bash <(curl -fsSL https://raw.githubusercontent.com/tukzedo/tuksnap/main/install.bash) [--help]
##	Exit: 0 = installed, already in place, or declined. 1 = refused or failed.
##	History: At bottom of script.

##	Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)
##	Licensed under The MIT License (MIT). Full text at:
##		https://mit-license.org/
##	SPDX-License-Identifier: MIT


##	Per-project settings.
installerVersion="1.0.0"
ghRepo="tukzedo/tuksnap"
appName="tuksnap"
exeName="tuksnap"

##	System is the default since root's cron runs it, and root shouldn't run a binary that an ordinary account can overwrite.
defaultTarget="system"
systemBinDir="/usr/local/sbin"
userBinDir="${HOME}/.local/bin"

##	{exe} {version} {os} {arch} are filled in. {os} is linux, macos, freebsd, or illumos, and {arch} is x86_64 or arm64.
assetPattern="{exe}-{version}-{os}-{arch}"
sumsPattern="{exe}-{version}-sha256sums.txt"

apiBase="https://api.github.com/repos/${ghRepo}"
dlBase="https://github.com/${ghRepo}/releases/download"
rawBase="https://raw.githubusercontent.com/${ghRepo}/main"
buildUrl="https://github.com/${ghRepo}#diy"


##	fFail "message" ["hint" ...] - one error line, then any hints, then exit. A blank line first, unless nothing but the opening one has been printed.
outputStarted=0
function fFail() {
	local first="${1}"; shift
	[[ "${outputStarted}" = "0" ]] || echo >&2
	echo "Error: ${first}" >&2
	while [[ "$#" -gt 0 ]]; do echo "  ${1}" >&2; shift; done
	echo >&2
	exit 1
}

function fHelp() {
	cat <<EOF
${appName} installer ${installerVersion}

Downloads the newest ${appName} release from GitHub, checks its sha256, and
installs it. It prints what it's about to do and asks first, and it does
nothing at all when the installed copy is already current.

Usage:
  bash <(curl -fsSL ${rawBase}/install.bash) [options]

Options:
  --release stable|dev   stable (default): newest full release
                         dev:              newest release, pre-releases included
  --target  system|user  system (default): ${systemBinDir} (uses sudo)
                         user:             ${userBinDir}, no root needed
  --yes, -y              skip the confirmation prompt
  --version              print this installer's version and exit
  --help, -h             show this text

A user install is fine for listing snapshots. The cron job runs as root, so
use a system install for that.

The operating system, the CPU architecture, and the matching release asset are
all detected, so there's nothing to pass for them.

EOF
}

##	\${x,,} is bash 4.
function fLower() { echo "${1}" | tr '[:upper:]' '[:lower:]'; }


##	fGet <url> <outfile> - quiet fetch. Fails on any HTTP or transport error rather than writing a "404: not found" page to the file.
function fGet() {
	local url="${1}" out="${2}"
	if [[ "${dlTool}" = "curl" ]]; then
		curl -fsSL "${httpsOnly_curl[@]}" -o "${out}" "${url}"
	else
		wget -qO "${out}" "${httpsOnly_wget[@]}" "${url}"
	fi
}

##	Https on every redirect too, or one can drop to plain http and the checksum stops meaning anything.
httpsOnly_curl=(--proto '=https' --proto-redir '=https')
httpsOnly_wget=(--https-only)

##	The token goes in a 0600 file in a private dir, since 'ps' shows a command line to every account. The EXIT trap removes it.
authDir=""
authFile=""
function fAuthInit() {
	[[ -n "${apiToken}" ]] || return 0
	authDir="$(mktemp -d 2>/dev/null)" || return 1
	chmod 700 "${authDir}" 2>/dev/null
	authFile="${authDir}/auth"
	##	Only curl's config takes quotes. wget's rc takes everything after the '=' as is.
	if [[ "${dlTool}" = "curl" ]]; then
		( umask 077; printf 'header = "Authorization: Bearer %s"\n' "${apiToken}" >"${authFile}" )
	else
		( umask 077; printf 'header = Authorization: Bearer %s\n' "${apiToken}" >"${authFile}" )
	fi
}

##	fApi <url> <outfile> - an API call, with the optional token. Only the API is rate-limited per IP, so downloads stay anonymous. The body is kept whatever the status, since GitHub says why in it, and other error text goes to <outfile>.err.
function fApi() {
	local url="${1}" out="${2}" code="" rc=0
	if [[ "${dlTool}" = "curl" ]]; then
		if [[ -n "${authFile}" ]]; then
			code="$(curl -sSL "${httpsOnly_curl[@]}" --config "${authFile}" -o "${out}" -w '%{http_code}' "${url}" 2>"${out}.err")" || rc=$?
		else
			code="$(curl -sSL "${httpsOnly_curl[@]}" -o "${out}" -w '%{http_code}' "${url}" 2>"${out}.err")" || rc=$?
		fi
		[[ "${rc}" = "0" ]] || return 1
		case "${code}" in 2??) return 0 ;; esac
		echo "HTTP ${code}" >>"${out}.err"
		return 1
	fi
	##	wget takes a header only from a config file. -nv is quiet on success and still names a failure.
	if [[ -n "${authFile}" ]]; then
		WGETRC="${authFile}" wget -nv --content-on-error -O "${out}" "${httpsOnly_wget[@]}" "${url}" 2>"${out}.err"
	else
		wget -nv --content-on-error -O "${out}" "${httpsOnly_wget[@]}" "${url}" 2>"${out}.err"
	fi
}

##	fGet with a progress bar, for the binary.
function fGetShown() {
	local url="${1}" out="${2}"
	if [[ "${dlTool}" = "curl" ]]; then
		curl -fSL "${httpsOnly_curl[@]}" --progress-bar -o "${out}" "${url}"
	else
		wget -q "${httpsOnly_wget[@]}" --show-progress -O "${out}" "${url}"
	fi
}

##	The release signing key, as one allowed_signers line. Empty until there's a key, and then the sums file is only trusted with a good signature by it.
releaseSignPubkey=""
releaseSignIdentity="releases@tuksnap"
releaseSignNamespace="tuksnap-release"

##	The sums vouch for everything else, so this one signature covers the release.
function fVerifySignature() {
	local dir="${1}" sums="${2}" tag="${3}"
	if [[ -z "${releaseSignPubkey}" ]]; then
		echo "Note: this release isn't signed; the download is checked against its checksums only."
		return 0
	fi
	command -v ssh-keygen >/dev/null 2>&1 \
		|| fFail "ssh-keygen not found, and this release is signed" \
			"Install OpenSSH (openssh-client) and re-run."
	fGet "${dlBase}/${tag}/${sums}.sig" "${dir}/${sums}.sig" \
		|| fFail "release ${tag} doesn't have a signature (${sums}.sig)" \
			"This installer only accepts signed releases." \
			"Release page: https://github.com/${ghRepo}/releases/tag/${tag}"
	printf '%s %s\n' "${releaseSignIdentity}" "${releaseSignPubkey}" > "${dir}/allowed_signers"
	ssh-keygen -Y verify -f "${dir}/allowed_signers" -I "${releaseSignIdentity}" \
		-n "${releaseSignNamespace}" -s "${dir}/${sums}.sig" < "${dir}/${sums}" >/dev/null 2>&1 \
		|| fFail "the release signature doesn't verify, so nothing was installed" \
			"The checksums file wasn't signed by the release key." \
			"Don't use this download; report it."
	echo "Signature OK."
}

function fSha256() {
	if [[ -n "${shaTool}" ]]; then
		case "${shaTool}" in
			sha256sum) sha256sum "${1}" | awk '{print $1}' ;;
			shasum)    shasum -a 256 "${1}" | awk '{print $1}' ;;
			openssl)   openssl dgst -sha256 "${1}" | awk '{print $NF}' ;;
		esac
	fi
}

##	One line per release: tag, draft or -, pre or full. No jq, so the body goes on one line and each "tag_name" starts a new one. An escaped quote in the notes can't match, since the pattern needs a bare quote after the name.
function fReleaseRows() {
	tr -d '\r\n' | sed 's/"tag_name"/\
"tag_name"/g' | awk '/^"tag_name"/ {
		tag = $0
		sub(/^"tag_name"[ \t]*:[ \t]*"/, "", tag); sub(/".*/, "", tag)
		draft = ($0 ~ /"draft"[ \t]*:[ \t]*true/) ? "draft" : "-"
		pre = ($0 ~ /"prerelease"[ \t]*:[ \t]*true/) ? "pre" : "full"
		if (tag != "") print tag, draft, pre
	}'
}

##	fFieldCmp <a> <b> - sets cmpOut to -1, 0 or 1 for one dotted field. Numbers sort below words, and beta10 is above beta3. A global, since a $( ) per field forks for every release compared.
cmpOut=""
function fFieldCmp() {
	local a="${1}" b="${2}" num='^[0-9]+$' word='^([^0-9]*)([0-9]+)$'
	if [[ ${a} =~ ${num} ]] && [[ ${b} =~ ${num} ]]; then
		if ((10#${a} > 10#${b})); then cmpOut=1; elif ((10#${a} < 10#${b})); then cmpOut=-1; else cmpOut=0; fi
		return 0
	fi
	if [[ ${a} =~ ${num} ]]; then cmpOut=-1; return 0; fi
	if [[ ${b} =~ ${num} ]]; then cmpOut=1; return 0; fi
	local aStem="" aNum="" bStem="" bNum=""
	if [[ ${a} =~ ${word} ]]; then aStem="${BASH_REMATCH[1]}"; aNum="${BASH_REMATCH[2]}"; fi
	if [[ ${b} =~ ${word} ]]; then bStem="${BASH_REMATCH[1]}"; bNum="${BASH_REMATCH[2]}"; fi
	if [[ -n "${aNum}" ]] && [[ -n "${bNum}" ]] && [[ "${aStem}" = "${bStem}" ]]; then
		fFieldCmp "${aNum}" "${bNum}"
		return 0
	fi
	if [[ ${a} < ${b} ]]; then cmpOut=-1; elif [[ ${a} > ${b} ]]; then cmpOut=1; else cmpOut=0; fi
}

##	fListCmp <a> <b> <missing> - dotted lists into cmpOut. <missing> is what a short list counts as: -1 for a pre-release, 0 for the core, where 1.0 is 1.0.0.
function fListCmp() {
	local a="${1}" b="${2}" missing="${3}"
	while [[ -n "${a}" ]] || [[ -n "${b}" ]]; do
		if [[ -z "${a}" ]]; then
			if [[ "${missing}" = "0" ]]; then a="0"; else cmpOut=-1; return 0; fi
		fi
		if [[ -z "${b}" ]]; then
			if [[ "${missing}" = "0" ]]; then b="0"; else cmpOut=1; return 0; fi
		fi
		fFieldCmp "${a%%.*}" "${b%%.*}"
		[[ "${cmpOut}" = "0" ]] || return 0
		case "${a}" in *.*) a="${a#*.}" ;; *) a="" ;; esac
		case "${b}" in *.*) b="${b#*.}" ;; *) b="" ;; esac
	done
	cmpOut=0
}

##	fNewer <a> <b> - true when tag <a> is higher in semver order. 1.0.0-alpha.2 is below 1.0.0, where sort -V and git put it above.
function fNewer() {
	local a="${1#v}" b="${2#v}" aPre="" bPre=""
	a="${a%%+*}"; b="${b%%+*}"
	case "${a}" in *-*) aPre="${a#*-}"; a="${a%%-*}" ;; esac
	case "${b}" in *-*) bPre="${b#*-}"; b="${b%%-*}" ;; esac
	fListCmp "${a}" "${b}" 0
	[[ "${cmpOut}" = "0" ]] || { [[ "${cmpOut}" = "1" ]]; return; }
	##	Same core: a release is above any of its pre-releases.
	[[ -n "${aPre}" ]] || { [[ -n "${bPre}" ]]; return; }
	[[ -n "${bPre}" ]] || return 1
	fListCmp "${aPre}" "${bPre}" -1
	[[ "${cmpOut}" = "1" ]]
}

##	fPickTag <stable|dev> - the highest version on stdin, skipping drafts, and pre-releases too for stable. Prints nothing if none.
function fPickTag() {
	local want="${1}" tag draft pre best=""
	while read -r tag draft pre; do
		[[ "${draft}" = "-" ]] || continue
		[[ "${want}" = "dev" ]] || [[ "${pre}" = "full" ]] || continue
		if [[ -z "${best}" ]] || fNewer "${tag}" "${best}"; then best="${tag}"; fi
	done
	[[ -z "${best}" ]] || echo "${best}"
}

##	True when the deepest existing parent of $1 is writable by us.
function fCanWrite() {
	local dir="${1}"
	while [[ -n "${dir}" ]] && [[ "${dir}" != "/" ]] && [[ ! -e "${dir}" ]]; do
		dir="$(dirname "${dir}")"
	done
	[[ -w "${dir}" ]]
}

##	fPathNote <dir> <file> <target> - how to run it when <dir> isn't on PATH. A non-root PATH often leaves out sbin, and sudo's has it.
function fPathNote() {
	case ":${PATH}:" in *":${1}:"*) return 0 ;; esac
	echo
	if [[ "${3}" = "system" ]]; then
		echo "Note: ${1} isn't on this account's PATH. Run it as 'sudo ${exeName}', or in full: ${2}"
		return 0
	fi
	echo "Note: ${1} isn't on your PATH, so '${exeName}' won't be found by name yet."
	echo "  Add it with:  echo 'export PATH=\"${1}:\$PATH\"' >> ~/.profile"
	echo "  Until then, run it in full:  ${2}"
}

##	Global, since the EXIT trap fires after fMain returns, and `set -u` would fail a good install on a local gone out of scope.
tmpDir=""
function fCleanup() {
	[[ -z "${tmpDir}" ]]  || rm -rf "${tmpDir}"
	[[ -z "${authDir}" ]] || rm -rf "${authDir}"
}

##	0 = yes, 1 = no, 2 = couldn't ask. The terminal comes first, since with `curl | bash` stdin is the script itself. Stdin is the fallback for `echo y | ...`, and skipped when the script is on it.
scriptOnStdin=0
function fConfirm() {
	local answer=""
	printf "%s [y/N]: " "${1}"
	if { : </dev/tty; } 2>/dev/null; then
		read -r answer </dev/tty || { echo; return 2; }
	elif [[ "${scriptOnStdin}" = "1" ]]; then
		echo; return 2
	else
		read -r answer || { echo; return 2; }
	fi
	case "${answer}" in y|Y|yes|Yes|YES) return 0 ;; *) return 1 ;; esac
}


function fMain() {

	echo

	##	Detect the platform first, but hold back an "unsupported" failure until --help and --version have run.
	local osName osToken="" archToken="" osProblem="" machine
	osName="$(uname -s 2>/dev/null || echo unknown)"
	machine="$(uname -m 2>/dev/null || echo unknown)"
	case "$(fLower "${osName}")" in
		linux)                       osToken="linux" ;;
		darwin)                      osToken="macos" ;;
		freebsd)                     osToken="freebsd" ;;
		openbsd)                     osToken="openbsd" ;;
		netbsd)                      osToken="netbsd" ;;
		dragonfly)                   osToken="dragonfly" ;;
		##	illumos's uname -m says i86pc on every x86, so the kernel's ISA is asked instead.
		sunos)                       osToken="illumos"; machine="$(isainfo -k 2>/dev/null || echo "${machine}")" ;;
		mingw*|msys*|cygwin*)        osProblem="${appName} doesn't run on Windows (this shell is ${osName})" ;;
		*)                           osProblem="unrecognized operating system: ${osName}" ;;
	esac
	case "$(fLower "${machine}")" in
		x86_64|amd64|x64)            archToken="x86_64" ;;
		aarch64|arm64)               archToken="arm64" ;;
		i386|i486|i586|i686|i86pc)   [[ -n "${osProblem}" ]] || osProblem="32-bit x86 isn't supported" ;;
		arm*)                        [[ -n "${osProblem}" ]] || osProblem="32-bit ARM isn't supported" ;;
		*)                           [[ -n "${osProblem}" ]] || osProblem="unrecognized CPU architecture: ${machine}" ;;
	esac

	local release="stable" target="${defaultTarget}" assumeYes=0
	while [[ "$#" -gt 0 ]]; do case "${1}" in
		--release)   [[ "$#" -ge 2 ]] || fFail "--release needs a value: stable or dev"; release="${2}"; shift 2 ;;
		--release=*) release="${1#*=}"; shift ;;
		--target)    [[ "$#" -ge 2 ]] || fFail "--target needs a value: system or user"; target="${2}"; shift 2 ;;
		--target=*)  target="${1#*=}"; shift ;;
		--yes|-y)    assumeYes=1; shift ;;
		--version)   echo "${appName} installer ${installerVersion}"; echo; exit 0 ;;
		-h|--help)   fHelp; exit 0 ;;
		*)           fFail "unknown option: ${1}" "Run with --help to see the options." ;;
	esac; done
	case "${release}" in stable|dev) : ;; *) fFail "--release must be stable or dev (got '${release}')" ;; esac
	case "${target}" in user|system) : ;; *) fFail "--target must be system or user (got '${target}')" ;; esac

	[[ -z "${osProblem}" ]] || fFail "${osProblem}" \
		"No ${appName} build is published for this platform." \
		"Building from source: ${buildUrl}"

	##	Either curl or wget will do. A hash tool is required, since an unverified binary is never installed.
	local dlTool="" shaTool=""
	if command -v curl >/dev/null 2>&1; then dlTool="curl"
	elif command -v wget >/dev/null 2>&1; then dlTool="wget"
	else fFail "neither curl nor wget is installed" "Install one of them and re-run (for example: sudo apt install curl)."
	fi
	if command -v sha256sum >/dev/null 2>&1; then shaTool="sha256sum"
	elif command -v shasum >/dev/null 2>&1; then shaTool="shasum"
	elif command -v openssl >/dev/null 2>&1; then shaTool="openssl"
	else fFail "no sha256 tool found (looked for sha256sum, shasum, openssl)" "The download can't be verified without one, so nothing will be installed."
	fi

	##	Optional, and only lifts the API's per-IP rate limit.
	local apiToken="${GITHUB_TOKEN:-}"

	##	A signal becomes an ordinary exit so the EXIT trap still runs, which bash skips otherwise.
	trap fCleanup EXIT
	trap 'exit 130' HUP INT TERM
	fAuthInit || fFail "couldn't create a temporary directory"

	tmpDir="$(mktemp -d 2>/dev/null)" || fFail "couldn't create a temporary directory"

	##	Stable falls back to the newest pre-release when there's no full release, so a project with only betas still installs. A failed call is an error, never "no release".
	echo "Looking up the newest ${release} release of ${appName} ..."
	outputStarted=1
	local tag="" listFile="${tmpDir}/releases.json"
	if ! fApi "${apiBase}/releases?per_page=100" "${listFile}"; then
		if grep -qi 'rate limit' "${listFile}" 2>/dev/null; then
			fFail "GitHub's API rate limit is exhausted for this IP" \
				"Wait an hour, or set GITHUB_TOKEN to a personal access token and re-run."
		fi
		fFail "couldn't read the release list from github.com/${ghRepo}" \
			"Check your network or HTTPS_PROXY, and that the repository still exists." \
			"Detail: $(paste -sd ' ' - 2>/dev/null <"${listFile}.err")"
	fi
	tag="$(fReleaseRows <"${listFile}" | fPickTag "${release}")"
	if [[ -z "${tag}" ]] && [[ "${release}" = "stable" ]]; then
		tag="$(fReleaseRows <"${listFile}" | fPickTag dev)"
		if [[ -n "${tag}" ]]; then
			echo "There's no full release yet, so this installs the newest pre-release."
			release="dev"
		fi
	fi
	[[ -n "${tag}" ]] || fFail "github.com/${ghRepo} has no release published yet" \
		"Building from source: ${buildUrl}"
	local version="${tag#v}"

	local asset sums
	##	'|' as the delimiter, so a value with a '/' can't break it.
	asset="$(echo "${assetPattern}" | sed -e "s|{exe}|${exeName}|g" -e "s|{version}|${version}|g" \
		-e "s|{os}|${osToken}|g" -e "s|{arch}|${archToken}|g")"
	sums="$(echo "${sumsPattern}" | sed -e "s|{exe}|${exeName}|g" -e "s|{version}|${version}|g")"

	##	The sums file first. It's small, lists this release's platforms, and lets a current install finish without downloading the binary.
	fGet "${dlBase}/${tag}/${sums}" "${tmpDir}/${sums}" 2>/dev/null \
		|| fFail "release ${tag} has no checksums file (${sums})" \
			"Nothing can be verified without it, so nothing will be installed." \
			"Release page: https://github.com/${ghRepo}/releases/tag/${tag}"

	fVerifySignature "${tmpDir}" "${sums}" "${tag}"

	local wantSha
	wantSha="$(awk -v want="${asset}" '{ name = $2; sub(/^\*/, "", name); if (name == want) { print $1; exit } }' "${tmpDir}/${sums}")"
	if [[ -z "${wantSha}" ]]; then
		echo >&2
		echo "Error: release ${tag} has no build for ${osToken}-${archToken}." >&2
		echo "  Expected asset: ${asset}" >&2
		echo "  What it does have:" >&2
		awk '{ name = $2; sub(/^\*/, "", name); print "    " name }' "${tmpDir}/${sums}" >&2
		echo "  Building from source: ${buildUrl}" >&2
		echo >&2
		exit 1
	fi

	local destDir destFile sudoCmd=""
	if [[ "${target}" = "user" ]]; then
		destDir="${userBinDir}"
	else
		destDir="${systemBinDir}"
		if [[ "$(id -u)" != "0" ]]; then
			command -v sudo >/dev/null 2>&1 \
				|| fFail "a system install needs root, and sudo isn't installed" \
					"Re-run as root, or use --target user to install under \$HOME instead."
			sudoCmd="sudo"
		fi
	fi
	destFile="${destDir}/${exeName}"

	if [[ -f "${destFile}" ]] && [[ "$(fSha256 "${destFile}")" = "${wantSha}" ]]; then
		echo
		echo "Already up to date: ${destFile} is ${tag}. Nothing to do."
		fPathNote "${destDir}" "${destFile}" "${target}"
		echo
		exit 0
	fi

	##	Catch a permission problem before the download rather than after.
	if [[ -z "${sudoCmd}" ]] && ! fCanWrite "${destDir}"; then
		if [[ "${target}" = "user" ]]; then
			fFail "no permission to write to ${destDir}" \
				"Check who owns it: ls -ld ${destDir}"
		else
			fFail "no permission to write to ${destDir}" \
				"Re-run under sudo, or use --target user to install under \$HOME instead."
		fi
	fi

	echo
	echo "Plan:"
	echo "  Program:  ${appName} ${tag} (${release})"
	echo "  Platform: ${osToken}-${archToken}"
	echo "  Download: ${dlBase}/${tag}/${asset}"
	echo "  Verify:   sha256 against ${sums}"
	echo "  Install:  ${destFile}"
	[[ -z "${sudoCmd}" ]] || echo "  Elevation: the install steps run under sudo"
	[[ "${target}" != "user" ]] || echo "  Note:     root's cron job needs a system install, so this one is for listing only"
	echo
	if [[ "${assumeYes}" != "1" ]]; then
		local answered=0
		fConfirm "Proceed?" || answered=$?
		if [[ "${answered}" = "2" ]]; then
			fFail "there's no terminal here to ask for confirmation" \
				"Re-run with --yes to install without being asked."
		fi
		if [[ "${answered}" != "0" ]]; then
			echo "Canceled. Nothing was changed."; echo; exit 0
		fi
		echo
	fi

	echo "Downloading ${asset} ..."
	fGetShown "${dlBase}/${tag}/${asset}" "${tmpDir}/${asset}" \
		|| fFail "download failed" \
			"The release lists this asset, so this is most likely a network problem." \
			"URL: ${dlBase}/${tag}/${asset}"
	local haveSha; haveSha="$(fSha256 "${tmpDir}/${asset}")"
	if [[ "${haveSha}" != "${wantSha}" ]]; then
		fFail "checksum mismatch, so nothing was installed" \
			"expected ${wantSha}" \
			"got      ${haveSha}" \
			"The download was corrupted or tampered with. Try again; if it repeats, report it."
	fi
	echo "Checksum OK."

	##	Staged beside the target and renamed into place, since a rename is atomic and can replace a running binary, where a copy over one fails with ETXTBSY.
	echo
	echo "Installing ..."
	local staged="${destDir}/.${exeName}.new.$$"
	${sudoCmd} mkdir -p "${destDir}" || fFail "couldn't create ${destDir}"
	${sudoCmd} cp "${tmpDir}/${asset}" "${staged}" || fFail "couldn't write to ${destDir}"
	${sudoCmd} chmod 0755 "${staged}"
	${sudoCmd} mv -f "${staged}" "${destFile}" || {
		${sudoCmd} rm -f "${staged}"
		fFail "couldn't replace ${destFile}"
	}

	echo "Installed ${appName} ${tag} to ${destFile}"
	fPathNote "${destDir}" "${destFile}" "${target}"
	echo
}


set -u -e -E -o pipefail
shopt -s inherit_errexit 2>/dev/null || true
if [[ "${BASH_SOURCE[0]:-}" = "${0}" ]] || [[ -z "${BASH_SOURCE[0]:-}" ]]; then
	##	Whether bash reads the script from stdin, as with curl | bash. bash 4 and up put s in $-, and 3.2 only leaves BASH_SOURCE empty, as bash -c does too.
	case "$-" in *s*) scriptOnStdin=1 ;; *c*|*i*) ;; *) [[ -n "${BASH_SOURCE[0]:-}" ]] || scriptOnStdin=1 ;; esac
	##	A bare "$@" is unbound under `set -u` on bash 3.2.
	if [[ "$#" -gt 0 ]]; then fMain "${@}"; else fMain; fi
fi

##	History:
##		- 20261214: Created. Installs to /usr/local/sbin by default.

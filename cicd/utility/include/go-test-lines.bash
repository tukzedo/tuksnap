#!/usr/bin/env bash

#  shellcheck enable=require-variable-braces  ## Every expansion braced: "${var}", not "$var".

## fGoTestIds MODULE_DIR: "TestName id" per Test or Fuzz func under MODULE_DIR. The ID is a "// [id]" line in the comment right above the func, or a trailing one on the func line.
fGoTestIds(){
	find "$1" -name '*_test.go' -type f -exec awk '
		FNR == 1 { cid = "" }
		/^\/\/ \[[0-9A-Za-z]+\]/ { cid = $2; gsub(/[][]/, "", cid); next }
		/^\/\// { next }
		/^func (Test|Fuzz)[A-Za-z0-9_]*\(/ {
			name = substr($0, 6); sub(/\(.*/, "", name); id = cid
			if (match($0, /\/\/ \[[0-9A-Za-z]+\][[:space:]]*$/)) { id = substr($0, RSTART + 4); sub(/\].*/, "", id) }
			print name, (id == "" ? "-" : id); cid = ""; next
		}
		{ cid = "" }' {} + 2>/dev/null || true
}

## fGoTestLines LOG MODULE_DIR: one line per top-level test in a 'go test -v' log, as "  PASS <id> TestName", or FAIL or SKIP.
fGoTestLines(){
	local ids=""
	ids="$(fGoTestIds "$2")"
	## Subtests are indented in the log, so they don't match.
	IDS="${ids}" awk '
		BEGIN { n = split(ENVIRON["IDS"], l, "\n"); for (i = 1; i <= n; i++) { split(l[i], f, " "); if (f[2] != "-") id[f[1]] = f[2] " " } }
		/^--- (PASS|FAIL|SKIP): / { print "  " substr($2, 1, 4) " " id[$3] $3 }' "$1"
}


##	History:
##		- 2026-12-14: Copied from flisty. The ID can be on the comment line above the func, as tuksnap's tests have it.

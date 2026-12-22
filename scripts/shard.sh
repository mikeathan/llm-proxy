#!/usr/bin/env bash
# scripts/shard.sh — print one part of the lines on standard input, so that CI can share a list of packages between jobs.
#
#   go list ./... | scripts/shard.sh 1/2     the 1st, 3rd, 5th ... line
#   scripts/shard.sh --self-test
#
# Every line is in exactly one part. No input is an error, not an empty part: a list that could not be read must not
# look like a job that had nothing to test.
set -euo pipefail

shard() { # $1 = part/parts
  [[ "$1" =~ ^([1-9][0-9]*)/([1-9][0-9]*)$ ]] || { echo "shard.sh: expected <part>/<parts>, got '$1'" >&2; return 2; }
  local part="${BASH_REMATCH[1]}" parts="${BASH_REMATCH[2]}"
  (( part <= parts )) || { echo "shard.sh: there is no part $part of $parts" >&2; return 2; }
  awk -v part="$part" -v parts="$parts" '
    NF { n++; if ((n - 1) % parts == part - 1) { print; printed++ } }
    END { if (!printed) { print "shard.sh: nothing to do in part " part " of " parts > "/dev/stderr"; exit 1 } }'
}

self_test() {
  local list all i parts
  list="$(printf 'pkg/%s\n' a b c d e f g)"
  for parts in 1 2 3 7; do
    all="$(for ((i = 1; i <= parts; i++)); do shard "$i/$parts" <<<"$list"; done | sort)"
    [[ "$all" == "$list" ]] || { echo "FAIL: $parts parts do not add up to the list" >&2; return 1; }
  done
  for i in 0/2 3/2 x/2 1 ''; do
    if shard "$i" <<<"$list" >/dev/null 2>&1; then echo "FAIL: accepted '$i'" >&2; return 1; fi
  done
  if shard 1/2 </dev/null 2>/dev/null; then echo 'FAIL: an empty list passed' >&2; return 1; fi
  echo 'PASS: every line is in exactly one part'
}

if [[ "${1:-}" == --self-test ]]; then self_test; else shard "${1:-}"; fi

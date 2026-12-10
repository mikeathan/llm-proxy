#!/usr/bin/env bash
set -euo pipefail

# scripts/tidy-go-modules.sh — keep the repo's Go modules tidy, in dependency order.
#
#   ./scripts/tidy-go-modules.sh           run `go mod tidy` in every module (fixes drift)
#   ./scripts/tidy-go-modules.sh --check   change nothing; exit 1 and name each module that is not tidy
#
# Why a script: backend/go.mod `replace`s every module under stacks/, and each stack `replace`s stacks/sdk. Go wants the
# backend to list at least the version of a library that any module it replaces requires. Dependabot resolves each
# directory on its own, so one weekly PR can bump a library in the backend to one version and in a stack to a newer one;
# the build then stops with "go: updates to go.mod needed; go mod tidy" (seen on #412: golang.org/x/sys v0.50.0 in the backend
# against v0.51.0 in stacks/radio). Tidying the dependencies first and the backend last raises the backend to the highest
# version any of them needs. Runs with GOWORK=off: each module on its own, as CI builds them.

PRJ_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$PRJ_ROOT"

mode="fix"
case "${1:-}" in
  "") ;;
  --check) mode="check" ;;
  *) echo "usage: $0 [--check]" >&2; exit 2 ;;
esac

# stacks/sdk first (the others replace it), the other stacks next, the backend last (it replaces them all).
modules=(stacks/sdk)
for gomod in stacks/*/go.mod; do
  dir="$(dirname "$gomod")"
  [ "$dir" = "stacks/sdk" ] || modules+=("$dir")
done
modules+=(backend)

# If a module is added in a layout this script does not know, say so rather than skipping it silently.
for gomod in $(find . -name go.mod -not -path './node_modules/*' -not -path './frontend/*' | sed 's#^\./##'); do
  dir="$(dirname "$gomod")"
  case " ${modules[*]} " in *" $dir "*) ;; *) echo "error: $dir has a go.mod this script does not tidy; add it to the list" >&2; exit 2 ;; esac
done

untidy=()
for dir in "${modules[@]}"; do
  if [ "$mode" = "check" ]; then
    if ! (cd "$dir" && GOWORK=off go mod tidy -diff >/dev/null 2>&1); then
      untidy+=("$dir")
      echo "::error title=go.mod is not tidy::$dir needs 'go mod tidy'. Run ./scripts/tidy-go-modules.sh and commit the result."
    fi
  else
    echo "tidying $dir"
    (cd "$dir" && GOWORK=off go mod tidy)
  fi
done

if [ "$mode" = "check" ]; then
  if [ "${#untidy[@]}" -gt 0 ]; then
    echo
    echo "Not tidy: ${untidy[*]}"
    echo "Fix: ./scripts/tidy-go-modules.sh   (then commit go.mod and go.sum of each module it changed)"
    exit 1
  fi
  echo "All ${#modules[@]} Go modules are tidy."
fi

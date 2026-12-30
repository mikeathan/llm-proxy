#!/usr/bin/env bash
set -euo pipefail

# scripts/build.sh — compile the llm-proxy binary (frontend assets + backend).
#
# Single build implementation: setup.sh and launch.sh both call this script, and
# it runs standalone for manual builds.
#
# Callers that render its output inside their own UI (whiptail/dialog panels)
# set BUILD_INLINE=1 for lean output and NO_COLOR=1 so the captured log is plain
# text — matching the two modes:
#   ./scripts/build.sh                     # pretty standalone build
#   BUILD_INLINE=1 NO_COLOR=1 ./scripts/build.sh   # lean, plain, for a TUI box
# BUILD_PROGRESS=1 adds the marker lines setup.sh draws its progress bar from (lib/progress.sh).

PRJ_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN_NAME="llm-proxy"
INLINE=${BUILD_INLINE:-0}
START_SECONDS=$SECONDS

# shellcheck source=lib/ui.sh
source "$PRJ_ROOT/scripts/lib/ui.sh"
# shellcheck source=lib/toolchain.sh
source "$PRJ_ROOT/scripts/lib/toolchain.sh"
# shellcheck source=lib/progress.sh
source "$PRJ_ROOT/scripts/lib/progress.sh"

cd "$PRJ_ROOT"

if [[ $INLINE != 1 ]]; then
  ui_header "llm-proxy · build" "frontend assets + backend binary"
fi

# --- Repo ownership guard ----------------------------------------------------
# Root-owned files in the tree (typically left behind by an earlier root-run
# build) make vite/npm fail mid-build with EACCES. Fail fast with the fix, or
# self-heal when the script itself runs as root.
if find . -user root -print -quit 2>/dev/null | grep -q .; then
  if [[ $EUID -eq 0 && -n "${SUDO_USER:-}" ]]; then
    ui_info "Repairing root-owned files (from an earlier root-run build)..."
    chown -R "${SUDO_USER}":"$(id -gn "$SUDO_USER")" "$PRJ_ROOT"
    ui_ok "repo ownership repaired"
  else
    ui_err "Found root-owned files in the repo (vite will fail with EACCES)."
    ui_detail "Fix:  sudo chown -R \"$(id -un)\":\"$(id -gn)\" $PRJ_ROOT"
    exit 1
  fi
fi

# --- What a build needs --------------------------------------------------------
# Asked before anything is built, and all at once: a missing program used to show only after a minute of building.
MIN_FREE_MB=1500
MIN_FREE_MB_AGAIN=500 # the interface's packages are already there

node_is_supported() { # what the interface's bundler (vite) runs on; $1 = version such as 22.12.0
  local major minor
  IFS=. read -r major minor _ <<<"$1"
  [[ "$major" =~ ^[0-9]+$ && "$minor" =~ ^[0-9]+$ ]] || return 1
  (( (major == 20 && minor >= 19) || (major == 22 && minor >= 12) || major > 22 ))
}

check_build_needs() {
  local -a missing=()
  local go_bin node_version need=$MIN_FREE_MB free
  # Go can be installed where only another shell's configuration looks (a zsh .zshrc is invisible to `bash -l`).
  if ! ui_have go && go_bin="$(find_go_bin)"; then
    PATH="$(dirname "$go_bin"):$PATH"; export PATH
  fi
  ui_have go || missing+=("Go is not installed, or not where this script looks: https://go.dev/dl")
  if ! ui_have node || ! ui_have npm; then
    missing+=("Node.js with npm is not installed: https://nodejs.org (version 22.12 or newer)")
  else
    node_version="$(node -p process.versions.node 2>/dev/null || true)"
    node_is_supported "$node_version" || missing+=("Node.js ${node_version:-of an unknown version} is too old for the interface: 20.19, or 22.12 or newer")
  fi
  [[ ! -d frontend/node_modules ]] || need=$MIN_FREE_MB_AGAIN
  free="$(free_mb "$PRJ_ROOT")"
  [[ -z "$free" ]] || (( free >= need )) || missing+=("Only ${free} MB is free in $PRJ_ROOT; a build needs about ${need} MB")
  (( ${#missing[@]} )) || return 0
  ui_err "This computer is not ready for a build:"
  local line
  for line in "${missing[@]}"; do ui_detail "- $line" >&2; done
  exit 1
}
progress_mark 1 "Checking what a build needs"
check_build_needs

# --- Versioning (from git tags) ----------------------------------------------
ui_info "Retrieving version from Git tags..."
progress_mark 2 "Reading the version"
# Release tags are pushed by GitHub Actions a few seconds after a merge, so a
# deploy that pulls straight away can miss the new tag: fetch tags first. Best
# effort and non-interactive — an offline build keeps the tags it already has.
# Set BUILD_SKIP_TAG_FETCH=1 to skip it (and the wait below).
fetch_tags() {
  GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND="ssh -o BatchMode=yes -o ConnectTimeout=5" \
    git fetch --tags --quiet 2>/dev/null
}
if [[ "${BUILD_SKIP_TAG_FETCH:-0}" != 1 ]]; then
  fetch_tags || ui_warn "could not fetch tags; using the local ones"
  # HEAD is the tip of origin/main but not yet tagged: it is a merge whose release tag is still on its way, so
  # wait for it (up to ~30 s) rather than stamp the previous release plus a commit count. Any other commit
  # (a feature branch, local work) is never tagged by CI and builds straight away.
  if [[ "$(git rev-parse HEAD 2>/dev/null)" == "$(git rev-parse -q --verify refs/remotes/origin/main 2>/dev/null)" ]] \
    && ! git describe --tags --exact-match --match 'v[0-9]*' >/dev/null 2>&1; then
    ui_info "Waiting for this merge's release tag..."
    progress_mark 4 "Waiting for the release tag"
    for _ in 1 2 3 4 5 6; do
      sleep 5
      fetch_tags || break
      git describe --tags --exact-match --match 'v[0-9]*' >/dev/null 2>&1 && break
    done
  fi
fi
# The nearest release tag reachable from HEAD: exactly "v0.8.0" for a tagged
# commit, "v0.8.0-2-gabc1234" for a commit after it — a build never claims a
# release it is not. Only v<digit> tags count (the repo has other tags).
VERSION=$(git describe --tags --match 'v[0-9]*' 2>/dev/null || true)
[[ -n "$VERSION" ]] || VERSION="dev"
COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)
ui_ok "Version ${VERSION} (commit ${COMMIT})"

# --- Frontend build ----------------------------------------------------------
ui_info "Building frontend assets..."
progress_mark 8 "Fetching packages"
(cd frontend && npm install --no-audit --no-fund) || ui_die "The interface's packages could not be fetched."

# What `npm run build` does, as three jobs side by side: lint, types and the bundle need nothing from each other. Lint and types
# keep what they learned in node_modules, so a later build only looks again at what changed; CI runs the uncached `npm run build`.
# Each check's output waits in a file, so that the jobs do not mix and a failure is the last thing in the log.
progress_mark 18 "Building the interface"
CHECK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/${BIN_NAME}-check.XXXXXX")"
checks=(lint:cached types:cached)
check_pids=()
trap '(( ${#check_pids[@]} == 0 )) || kill "${check_pids[@]}" 2>/dev/null; rm -rf "$CHECK_DIR"' EXIT
for check in "${checks[@]}"; do
  (cd frontend && npm run "$check") >"$CHECK_DIR/$check" 2>&1 &
  check_pids+=($!)
done
bundle_rc=0; checks_failed=0
(cd frontend && npm run bundle) || bundle_rc=$?
for i in "${!checks[@]}"; do
  wait "${check_pids[$i]}" || { cat "$CHECK_DIR/${checks[$i]}"; checks_failed=1; }
done
check_pids=()
(( checks_failed == 0 )) || ui_die "The interface did not pass its checks (lint, types)."
(( bundle_rc == 0 )) || ui_die "The interface could not be bundled."
ui_ok "Interface built and checked."

# --- Backend compilation -----------------------------------------------------
ui_info "Compiling backend binary..."
progress_mark 58 "Compiling the service"

cd backend

LDFLAGS="-X main.Version=${VERSION} -X main.Commit=${COMMIT} -X main.BuildDate=${BUILD_DATE}"

# Built from go.mod as it is committed (CI checks that it is tidy), so a deploy changes no tracked file.
if go build -ldflags "$LDFLAGS" -o "./${BIN_NAME}" .; then
  ui_ok "Backend binary created at backend/${BIN_NAME}"
else
  ui_die "Backend compilation failed!"
fi

# The privileged helper (ADR-0034) is a separate binary of the same module, built with every build so an installed helper never lags the
# service it answers. It is installed only by the operator (setup.sh --helper, scripts/install-helper.sh); building it changes nothing.
HELPER_NAME="llm-proxy-helper"
progress_mark 92 "Compiling the helper"
if go build -o "./${HELPER_NAME}" "./cmd/${HELPER_NAME}"; then
  ui_ok "Helper binary created at backend/${HELPER_NAME}"
else
  ui_die "Helper compilation failed!"
fi

# --- Keep the committed page --------------------------------------------------
# The binary embedded the page it was just built with, so the tracked index.html on disk is no longer needed by it. A
# different Node version names the bundle differently (vertex on Node 20 makes index-D2IzYLA9.js where the committed
# file, built on Node 26, names index-Bj9taPdJ.js), which left index.html modified after every deploy and blocked the
# next pull. When the frontend sources are the committed ones, that difference is the toolchain's alone, so the committed
# file is put back. A build after a frontend edit keeps its new index.html, to be committed with the edit. The file is
# read from git with `git show`, which changes neither the index nor anything else.
cd "$PRJ_ROOT"
INDEX_HTML="backend/internal/transport/http/frontend_dist/index.html"
if git rev-parse --is-inside-work-tree >/dev/null 2>&1 \
  && git diff --quiet HEAD -- frontend 2>/dev/null \
  && ! git diff --quiet HEAD -- "$INDEX_HTML" 2>/dev/null; then
  if git show "HEAD:$INDEX_HTML" >"$INDEX_HTML.tmp" 2>/dev/null; then
    mv "$INDEX_HTML.tmp" "$INDEX_HTML"
    ui_info "Kept the committed index.html (this Node version names the bundle differently; the binary has its own copy)."
  else
    rm -f "$INDEX_HTML.tmp"
  fi
fi

# --- Summary -----------------------------------------------------------------
ELAPSED=$((SECONDS - START_SECONDS))

if [[ $INLINE == 1 ]]; then
  ls -lh "backend/${BIN_NAME}"
  exit 0
fi

ui_header "Build complete" "finished in ${ELAPSED}s"
ls -lh "backend/${BIN_NAME}"
ui_detail "Next step — point your systemd unit at the served binary:"
ui_detail "WorkingDirectory=$(pwd)/backend"
ui_detail "ExecStart=$(pwd)/backend/${BIN_NAME}"
ui_rule 54

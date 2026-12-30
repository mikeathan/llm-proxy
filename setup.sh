#!/usr/bin/env bash
# setup.sh — interactive installer/uninstaller for the llm-proxy systemd
# service (host provisioning). LINUX ONLY (systemd). macOS production
# deployment uses the dedicated-user launchd daemon instead —
# docs/services/llm-proxy.launchd.plist (+ docs/service_setup.md → macOS).
#
# UI: native `dialog`/`whiptail` panels when available; falls back to a
# plain-ANSI TUI otherwise. Zero required deps.
#
# Subcommands (TUI menu shown when run bare):
#   ./setup.sh update     rebuild and restart with the settings of the last
#                         install; asks nothing
#   ./setup.sh install    install flow (build binary + register systemd)
#   ./setup.sh register   register systemd only (binary already built)
#   ./setup.sh build      build binary only
#   ./setup.sh uninstall  remove service (asks about data)
#   ./setup.sh purge      uninstall + erase EVERYTHING (typed confirmation)
#   ./setup.sh access     let the service read external model/binary paths,
#                         and save downloaded models when you say so
#   ./setup.sh key        let systemd hold the master key instead of a file in
#                         the data folder, put it back, or enter your copy
#   ./setup.sh service    start/stop/restart/status + view service logs
#
# Flags (for CI / unattended runs; skip the TUI entirely):
#   --install     install flow with defaults
#   --uninstall   uninstall flow with defaults (data is KEPT)
#   --build       build the binary first (scripts/build.sh)
#   --force       overwrite binary + unit even when identical
#   --yes         accept all prompts with defaults
#   --unattended  never prompt; reuse the installed unit's settings, print the
#                 resolved configuration, then apply it (needs a subcommand)
#   --helper      also install the privileged helper (ADR-0034, off unless asked):
#                 every class (net and radio) by default, or only the ones named:
#                 --helper=net, --helper=radio, --helper=net,radio. Installing a
#                 class switches nothing on: each action stays off until the
#                 operator turns it on with the passphrase.
#                 It scans only the ranges declared in the Network settings (the
#                 service holds every call to them) and only the actions you turn on
#                 in the admin interface. Remembered: later --unattended installs
#                 keep it and refresh its binary. --no-helper removes it.
#
# Admin pages behind a tunnel or reverse proxy (Cloudflare Tunnel, Caddy, nginx): the interactive
# install asks for the public name and the proxy's address and writes them into the service unit
# (LLM_PROXY_ALLOWED_HOSTS / LLM_PROXY_TRUSTED_PROXIES). They are remembered in the saved selections,
# so --unattended installs keep them; answering 'none' in a later interactive run clears them.
#
# Contributor dev setup (gitleaks + git hooks) lives in
# scripts/setup-gitleaks.sh — different job, different machine.
set -euo pipefail

PRJ_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_NAME="llm-proxy"

# Defaults (overridable via interactive prompts)
SVC_USER="llm-proxy"
SVC_ROOT="/var/lib/llm-proxy"
INSTALL_BIN="/usr/local/bin/${BIN_NAME}"
UNIT_FILE="/etc/systemd/system/${BIN_NAME}.service"
# Written only when the owner lets the service save models into a folder outside the data root (allow_model_downloads).
MODEL_DROPIN="${UNIT_FILE}.d/model-folder.conf"
# Written only when the owner lets systemd hold the master key (key_flow, ADR-0166).
KEY_DROPIN="${UNIT_FILE}.d/master-key.conf"
# Selections made in an interactive run, replayed by --unattended. Root-owned and
# outside the data root: the service user owns SVC_ROOT, and a file it could
# rewrite must never steer what root does (ACL grants, build, start).
SELECTIONS_DIR="/etc/${BIN_NAME}"
SELECTIONS_FILE="${SELECTIONS_DIR}/setup.conf"
KEY_CRED="${SELECTIONS_DIR}/master.key.cred" # the master key, encrypted for this computer

FORCE=0; DO_BUILD=0; ASSUME_YES=0; PURGE=0; UNATTENDED=0; UPDATE=0; MODE=""

HELPER=0; NO_HELPER=0
HELPER_NEW=0 # this run put the helper on a host that had none
# Names the admin pages are served under behind a tunnel or reverse proxy, and the proxy addresses the service believes
# (comma-separated, validated by clean_exposure_list). Empty: none.
ALLOWED_HOSTS=""; TRUSTED_PROXIES=""
HELPER_CLASSES_GIVEN=0
HELPER_CLASSES="net,radio" # the classes --helper installs; --helper=LIST narrows it
# Each class installs every one of its own actions (install-helper.sh's default); each is still off until the operator turns it on with the passphrase.
HELPER_BIN_INSTALLED="/usr/local/bin/llm-proxy-helper"

while [[ $# -gt 0 ]]; do
  arg="$1"; shift
  case "$arg" in
    install)     MODE="install" ;;
    register)    MODE="install" ;;
    update)      MODE="install"; UPDATE=1; DO_BUILD=1; UNATTENDED=1; ASSUME_YES=1 ;;
    uninstall)   MODE="uninstall" ;;
    purge)       MODE="purge" ;;
    build)       MODE="build" ;;
    service)     MODE="service" ;;
    access)      MODE="access" ;;
    key)         MODE="key" ;;
    --install)   MODE="install" ;;
    --uninstall) MODE="uninstall" ;;
    --build)     DO_BUILD=1 ;;
    --force)     FORCE=1 ;;
    --yes)       ASSUME_YES=1 ;;
    --unattended) UNATTENDED=1; ASSUME_YES=1 ;;
    --helper)       HELPER=1 ;;
    --helper=*)     HELPER=1; HELPER_CLASSES="${arg#--helper=}"; HELPER_CLASSES_GIVEN=1 ;;
    --no-helper)    NO_HELPER=1 ;;
    -h|--help)   sed -n '2,/^set -euo pipefail$/p' "$0" | sed '$d'; exit 0 ;;
    *) echo "unknown arg: $arg (-h for usage)" >&2; exit 1 ;;
  esac
done
if [[ $HELPER == 1 || $NO_HELPER == 1 ]]; then
  [[ $HELPER == 1 && $NO_HELPER == 1 ]] && { echo "--helper and --no-helper contradict each other" >&2; exit 1; }
  [[ "$MODE" == "install" ]] || { echo "--helper and --no-helper apply to an install (--install)" >&2; exit 1; }
fi

for class in ${HELPER_CLASSES//,/ }; do
  [[ "$class" == net || "$class" == radio ]] || { echo "--helper=$HELPER_CLASSES: a class is net or radio" >&2; exit 1; }
done

INTERACTIVE=1
[[ $ASSUME_YES == 1 || -n "$MODE" || -t 0 ]] || {
  echo "non-interactive shell: pass --install/--uninstall (+--yes) or run from a terminal" >&2
  exit 1
}
[[ $ASSUME_YES == 1 ]] && INTERACTIVE=0
if [[ $UNATTENDED == 1 && -z "$MODE" ]]; then
  echo "--unattended needs an explicit subcommand: install|register|build|access" >&2
  echo "  e.g. sudo ./setup.sh --install --unattended" >&2
  exit 1
fi

# =============================================================================
# UI LAYER
# Two backends implement the same five primitives. Logic below calls ONLY
# these; it never talks to dialog/whiptail/ANSI directly.
#   ui_menu    <title> <tag> <desc> ...   -> selected tag on stdout
#   ui_input   <prompt> <default>         -> entered value on stdout
#   ui_confirm <prompt>                   -> exit 0 = yes (default no if prompt
#                                            contains "[y/N]")
#   ui_msgbox  <text>                     -> blocking notice
#   ui_pause   <text>                     -> non-blocking one-line status
# =============================================================================

# Pick the richest available backend.
if command -v whiptail >/dev/null 2>&1; then
  UI_BACKEND="whiptail"
elif command -v dialog >/dev/null 2>&1; then
  UI_BACKEND="dialog"
else
  UI_BACKEND="ansi"
fi

# Shared status helpers stay available for build output; setup owns its brand
# palette, matching frontend/src/styles/tokens.css (retro-dark-soft).
# shellcheck source=scripts/lib/ui.sh
source "$PRJ_ROOT/scripts/lib/ui.sh"
# shellcheck source=scripts/lib/toolchain.sh
source "$PRJ_ROOT/scripts/lib/toolchain.sh"
# shellcheck source=scripts/lib/progress.sh
source "$PRJ_ROOT/scripts/lib/progress.sh"
BOLD=; TEXT=; GREEN=; YELLOW=; RED=; DIM=; NC=
UI_BRAND=; UI_SELECTED=
if [[ -t 2 && -z "${NO_COLOR:-}" && "${TERM:-dumb}" != dumb ]]; then
  BOLD=$'\033[1m'; NC=$'\033[0m'
  if [[ ${COLORTERM:-} == *truecolor* || ${COLORTERM:-} == *24bit* || ${TERM:-} == *-direct* ]]; then
    TEXT=$'\033[38;2;242;237;227m'
    DIM=$'\033[38;2;178;172;162m'
    UI_BRAND=$'\033[38;2;255;106;61m'
    UI_SELECTED=$'\033[48;2;59;57;54m'
    GREEN=$'\033[38;2;47;212;163m'
    YELLOW=$'\033[38;2;232;207;74m'
    RED=$'\033[38;2;255;112;124m'
  else
    TEXT=$'\033[37m'; DIM=$'\033[37m'
    UI_BRAND=$'\033[33m'; UI_SELECTED=$'\033[40m'
    GREEN=$'\033[32m'; YELLOW=$'\033[33m'; RED=$'\033[31m'
  fi
fi
ACCENT=$UI_BRAND
PROGRESS_ACCENT=$UI_BRAND; PROGRESS_DIM=$DIM; PROGRESS_NC=$NC
UI_MARK='◖◗'
UI_IDENTITY="$UI_MARK llm-proxy / HOST SETUP"

# Native widgets have only sixteen colour slots: yellow is the nearest
# distinct approximation of persimmon; ANSI uses the exact brand RGB above.
if [[ -z "${NO_COLOR:-}" && "${TERM:-dumb}" != dumb ]]; then
  if [[ $UI_BACKEND == whiptail ]]; then
    export NEWT_COLORS='
      root=white,black
      window=white,black
      border=white,black
      title=yellow,black
      textbox=white,black
      button=white,black
      compactbutton=white,black
      actbutton=black,yellow
      checkbox=white,black
      actcheckbox=black,yellow
      entry=white,black
      actentry=black,white
      label=white,black
      listbox=white,black
      actlistbox=black,white
      helpline=white,black
      roottext=yellow,black
    '
  elif [[ $UI_BACKEND == dialog ]]; then
    export DIALOGRC="$PRJ_ROOT/scripts/lib/setup.dialogrc"
  fi
fi

# Text equivalents of the web UI's line icons; no special icon font needed.
setup_icon() {
  case "$1" in
    install|start) printf '⊕' ;;
    update) printf '↻' ;;
    register|status) printf '≡' ;;
    build|logs|follow) printf '>_' ;;
    service|restart) printf '⚙' ;;
    access) printf '↗' ;;
    uninstall|stop) printf '−' ;;
    purge) printf '!' ;;
    quit|back) printf '×' ;;
    *) printf '·' ;;
  esac
}

# ONE LINE — an install that asks nothing, on a terminal, is a single progress line from the build to the running service. Steps move the
# line and what they did is not listed; warnings and errors get a row of their own. Everywhere else (questions, a log, CI) every step is listed.
ONE_LINE=0
ONE_LINE_AT=0          # percent
ONE_LINE_STEP=0        # percent a step adds
ONE_LINE_BUILD=80      # percent the build takes of it
ONE_LINE_TITLE=""      # what the line says, so a row printed above it can put it back

one_line_start() {
  [[ $INTERACTIVE == 0 ]] && on_terminal || return 0
  ONE_LINE=1; ONE_LINE_AT=0; PROGRESS_BEGAN=$SECONDS
  # Eleven steps at most. With a build, the ones before it do not move the line and the nine after it share what the build leaves.
  if [[ $DO_BUILD == 1 ]]; then ONE_LINE_STEP=0; else ONE_LINE_STEP=9; fi
}
one_line_step() { # $1 = title
  ONE_LINE_AT=$((ONE_LINE_AT + ONE_LINE_STEP))
  (( ONE_LINE_AT <= 99 )) || ONE_LINE_AT=99
  ONE_LINE_TITLE="${1%% (*}"
  one_line_draw
}
one_line_draw() { [[ $ONE_LINE == 0 ]] || progress_draw "$ONE_LINE_AT" "$ONE_LINE_TITLE" $((SECONDS - PROGRESS_BEGAN)); }
one_line_clear() { [[ $ONE_LINE == 0 ]] || printf '\r\033[K'; } # room for a row of text; the next step draws the line again
one_line_stop() { one_line_clear; ONE_LINE=0; }                 # from here on everything is listed
one_line_done() {
  [[ $ONE_LINE == 1 ]] || return 0
  progress_draw 100 "Done" $((SECONDS - PROGRESS_BEGAN)); printf '\n'
  ONE_LINE=0
}

info()    { [[ $ONE_LINE == 1 ]] || printf '  %s•%s %s%s%s\n' "$ACCENT" "$NC" "$TEXT" "$1" "$NC"; }
success() { [[ $ONE_LINE == 1 ]] || printf '  %s✓%s %s%s%s\n' "$GREEN" "$NC" "$TEXT" "$1" "$NC"; }
warn()    { one_line_clear; printf '  %s!%s %s%s%s\n' "$YELLOW" "$NC" "$TEXT" "$1" "$NC"; one_line_draw; }
fail()    { one_line_clear >&2; printf '  %s✗%s %s%s%s\n' "$RED" "$NC" "$TEXT" "$1" "$NC" >&2; exit 1; }

# run_quiet <command...> — on the one line, keep a command's own chatter off the screen. When it fails, all it said is shown, on rows of
# its own, and its status comes back. Success is silent there, so this is only for commands whose success says nothing worth reading.
# Everywhere else the command speaks for itself.
run_quiet() {
  [[ $ONE_LINE == 1 ]] || { "$@"; return; }
  local out rc=0
  out="$("$@" 2>&1)" || rc=$?
  if (( rc != 0 )); then
    one_line_stop >&2
    [[ -z "$out" ]] || sed 's/^/    /' <<<"$out" >&2
  fi
  return "$rc"
}

# --- whiptail / dialog backend ---------------------------------------------
# Sizing: menus/boxes get a fixed comfortable geometry; whiptail and dialog
# accept the same subset used here (title, height, width, list height).
# The 3>&1 1>&2 2>&3 dance swaps stdout/stderr so the rendered widget goes to
# the terminal while only the RESULT lands on stdout for $(...) capture.

# dialog leaves its box on the screen, so the screen is cleared: on standard error, because a caller captures standard output, and
# keeping the widget's own status, because Cancel and Esc are not answers.
run_dialog() {
  local rc=0
  dialog --backtitle "$UI_IDENTITY" --clear "$@" 3>&1 1>&2 2>&3 || rc=$?
  clear >&2 || true
  return "$rc"
}

ui_menu() { # $1 title, then tag/desc pairs
  local title="$1"; shift
  local items=("$@") list_h i
  for ((i=0; i<${#items[@]}; i+=2)); do
    items[$((i+1))]="$(setup_icon "${items[$i]}")  ${items[$((i+1))]}"
  done
  list_h=$(( (${#items[@]} / 2) > 12 ? 12 : ${#items[@]} / 2 ))
  case "$UI_BACKEND" in
    whiptail) whiptail --backtitle "$UI_IDENTITY" --title "$title" --menu "" 20 70 "$list_h" "${items[@]}" 3>&1 1>&2 2>&3 ;;
    dialog)   run_dialog --title "$title" --menu "" 20 70 "$list_h" "${items[@]}" ;;
    ansi)     ansi_menu "$title" "${items[@]}" ;;
  esac
}

# Arrow-key menu for the ANSI fallback. Renders to stderr, prints the selected
# TAG (odd positions) to stdout — same contract as whiptail/dialog backends.
ansi_menu() {
  local title="$1"; shift
  local items=("$@") n sel=1 i key seq
  n=$(( ${#items[@]} / 2 ))
  if [[ $INTERACTIVE == 0 ]]; then echo "${items[0]}"; return; fi
  local esc_t=1; (( BASH_VERSINFO[0] > 3 )) && esc_t=0.1
  while true; do
    printf '%s┌─ %s%s / %s%s\n' "$DIM" "$TEXT" "$UI_IDENTITY" "$title" "$NC" >&2
    for ((i=0; i<n; i++)); do
      local desc="${items[$((i*2+1))]}"
      if (( i+1 == sel )); then
        printf '%s│ %s%s%s▌ %s%s\n' "$DIM" "$UI_SELECTED" "$ACCENT" "$BOLD" "$desc" "$NC" >&2
      else
        printf '%s│   %s%s%s\n' "$DIM" "$TEXT" "$desc" "$NC" >&2
      fi
    done
    printf '%s└─ ↑/↓ navigate · Enter select · q quit%s\n' "$DIM" "$NC" >&2
    IFS= read -rsn1 key || exit 0
    if [[ $key == $'\x1b' ]]; then
      read -rsn2 -t "$esc_t" seq || true
      case "$seq" in
        '[A') (( sel = sel == 1 ? n : sel-1 )) ;;
        '[B') (( sel = sel == n ? 1 : sel+1 )) ;;
      esac
    elif [[ $key == "" ]]; then
      break
    elif [[ $key == "q" ]]; then
      echo -e "${DIM}bye.${NC}" >&2; exit 0
    fi
    printf '\033[%dA\033[J' $((n+2)) >&2
  done
  echo "${items[$(( (sel-1)*2 ))]}"
}

ui_input() { # $1 prompt, $2 default
  case "$UI_BACKEND" in
    whiptail) whiptail --backtitle "$UI_IDENTITY" --title "llm-proxy" --inputbox "$1" 9 65 "$2" 3>&1 1>&2 2>&3 ;;
    dialog)   run_dialog --title "llm-proxy" --inputbox "$1" 9 65 "$2" ;;
    ansi)     local val; read -r -e -p "$1 [$2] " val || true; echo "${val:-$2}" ;;
  esac
}

# The rows a question's box needs to show all of it, as far as the terminal has them.
confirm_rows() { # $1 = text
  local rows have
  rows=$(( $(printf '%s\n' "$1" | fold -s -w 61 | wc -l) + 6 ))
  have="$(tput lines 2>/dev/null || echo 24)"
  (( rows <= have - 2 )) || rows=$((have - 2))
  (( rows >= 8 )) || rows=8
  printf '%d' "$rows"
}

ui_confirm() {
  local default_no=0
  [[ "$1" == *"[y/N]"* ]] && default_no=1
  if [[ $INTERACTIVE == 0 ]]; then
    [[ $default_no == 0 ]]
  elif [[ $UI_BACKEND == ansi ]]; then
    local ans
    read -r -p "  $1 " ans || return 1 # nobody is there to say yes
    if [[ $default_no == 1 ]]; then [[ "$ans" =~ ^[Yy] ]]; else [[ ! "$ans" =~ ^[Nn] ]]; fi
  else
    local -a start=()
    [[ $default_no == 0 ]] || start=(--defaultno)
    case "$UI_BACKEND" in
      whiptail) whiptail --backtitle "$UI_IDENTITY" --title "llm-proxy" ${start[@]+"${start[@]}"} --yesno "$1" "$(confirm_rows "$1")" 65 3>&1 1>&2 2>&3 ;;
      dialog)   run_dialog --title "llm-proxy" ${start[@]+"${start[@]}"} --yesno "$1" "$(confirm_rows "$1")" 65 ;;
    esac
  fi
}

ui_msgbox() { # $1 text
  if [[ $INTERACTIVE == 0 ]]; then echo "  $1"; return; fi
  if [[ $UI_BACKEND == ansi ]]; then echo "  $1" >&2; return; fi # a caller may be capturing an answer
  # Same fd swap as ui_menu/ui_input: newt/dialog draw on stdout, so without
  # the swap the widget renders into a command-substitution pipe (invisible)
  # and the script appears to hang. 20x70 so longer texts fit comfortably.
  case "$UI_BACKEND" in
    whiptail) whiptail --backtitle "$UI_IDENTITY" --title "llm-proxy" --msgbox "$1" 20 70 3>&1 1>&2 2>&3 || true ;; # Esc closes it too
    dialog)   run_dialog --title "llm-proxy" --msgbox "$1" 20 70 || true ;;
  esac
}

# Display a file's contents in a scrollable textbox. Used for command output
# (systemctl status, journalctl) inside service_flow: printing to the
# terminal would be instantly covered by the next menu redraw.
ui_textbox() { # $1 = file, $2 = title
  local file="$1" title="${2:-llm-proxy}"
  case "$UI_BACKEND" in
    whiptail) whiptail --backtitle "$UI_IDENTITY" --title "$title" --textbox "$file" 24 76 3>&1 1>&2 2>&3 || true ;;
    dialog)   run_dialog --title "$title" --textbox "$file" 24 76 || true ;;
    ansi)
      cat "$file"
      read -r -p "  (Enter to continue)" _ || true
      ;;
  esac
}

ui_pause() { # non-blocking status line (progress feedback during work)
  info "$1"
}

# =============================================================================
# LOGIC LAYER — calls ui_* only. All steps are idempotent.
# =============================================================================

check_env() {
  if ! command -v systemctl >/dev/null 2>&1; then
    if [[ "$(uname -s)" == "Darwin" ]]; then
      fail "macOS deployment is NOT covered by setup.sh (Linux/systemd only) — see docs/service_setup.md → macOS: dedicated-user launchd daemon via docs/services/llm-proxy.launchd.plist."
    fi
    fail "systemd not found — this script targets Linux servers (see docs/service_setup.md)."
  fi
  [[ -f "docs/services/${BIN_NAME}.service" ]] || fail "docs/services/${BIN_NAME}.service missing — run from the repo root."
  [[ $EUID -eq 0 ]] || fail "run with sudo: sudo ./setup.sh"
}

# -----------------------------------------------------------------------------
# PREVIOUS SETTINGS — an installed unit file is the authoritative record of how
# this host was configured (user, data root, binary). Unattended runs reuse it
# instead of silently falling back to the defaults, which would repoint an
# existing install.
# -----------------------------------------------------------------------------
# Validate and normalize a list of admin-page names (hosts) or proxy addresses (proxies): lower case, comma-separated, no
# repeats. The values are written into a root-owned unit with sed, so only plain DNS names (or addresses and ranges) pass:
# anything else returns 1 and prints nothing. An empty list is valid and prints nothing.
clean_exposure_list() { # $1 = hosts|proxies, $2 = value
  local kind="$1" raw="${2,,}" re item out=""
  local -a items=()
  case "$kind" in
    hosts)   re='^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$' ;;
    proxies) re='^[0-9a-f:.]+(/[0-9]{1,3})?$' ;;
    *) return 1 ;;
  esac
  [[ "$raw" != *$'\n'* ]] || return 1
  IFS=$', \t' read -ra items <<< "$raw" || true
  for item in ${items[@]+"${items[@]}"}; do
    [[ -n "$item" ]] || continue
    [[ "$item" =~ $re ]] || return 1
    # An IP address is always allowed and needs no entry; the service would skip it.
    if [[ $kind == hosts && "$item" =~ ^[0-9]+(\.[0-9]+){3}$ ]]; then return 1; fi
    # A proxy entry is an IPv6 address (it has a colon) or a dotted IPv4 address or range, not a bare hex word.
    if [[ $kind == proxies && "$item" != *:* && ! "$item" =~ ^[0-9]+(\.[0-9]+){3}(/[0-9]{1,2})?$ ]]; then return 1; fi
    [[ ",${out}," == *",${item},"* ]] || out="${out:+${out},}${item}"
  done
  printf '%s' "$out"
}

# The value of an uncommented Environment=KEY= line of a unit file; empty when absent.
unit_env_value() { # $1 = unit file, $2 = variable name
  sed -n "s/^Environment=$2=//p" "$1" 2>/dev/null | tail -n 1 || true
}

resolve_unit_settings() { # [unit-file] — assigns SVC_USER/SVC_ROOT/INSTALL_BIN (and the admin names, when set)
  local unit="${1:-$UNIT_FILE}" u r b h p
  [[ -f "$unit" ]] || return 1
  u="$(sed -n 's/^User=//p' "$unit" 2>/dev/null || true)"
  r="$(sed -n 's/^Environment=LLM_PROXY_HOME=//p' "$unit" 2>/dev/null || true)"
  b="$(sed -n 's/^ExecStart=//p' "$unit" 2>/dev/null || true)"
  [[ -n "$u" ]] && SVC_USER="$u"
  [[ -n "$r" ]] && SVC_ROOT="$r"
  [[ -n "$b" ]] && INSTALL_BIN="$b"
  # A name or proxy the unit already carries stays through a re-install; a value that is not plain is ignored.
  h="$(clean_exposure_list hosts "$(unit_env_value "$unit" LLM_PROXY_ALLOWED_HOSTS)" 2>/dev/null)" && [[ -n "$h" ]] && ALLOWED_HOSTS="$h"
  p="$(clean_exposure_list proxies "$(unit_env_value "$unit" LLM_PROXY_TRUSTED_PROXIES)" 2>/dev/null)" && [[ -n "$p" ]] && TRUSTED_PROXIES="$p"
  return 0
}

# Render the unit template with the configured user/root/binary. ExecStart is
# rendered too: it is what resolve_unit_settings reads back, so a custom binary
# path survives re-runs only if the unit records it.
render_unit() { # $1 = template path
  # SupplementaryGroups=utmp names a group that must exist or the unit fails to start (status 216/GROUP); a host without it loses
  # the failed-login watch's access, nothing else.
  local utmp_edit='s|^SupplementaryGroups=utmp$|&|' # no change
  getent group utmp >/dev/null 2>&1 || utmp_edit='/^SupplementaryGroups=utmp$/d'
  # The template ships the two admin-name lines commented out; chosen names uncomment them. Validated again here: a
  # value that is not plain must never reach a root-owned unit, whatever set the variable.
  local hosts_edit='s|^#Environment=LLM_PROXY_ALLOWED_HOSTS=.*|&|' proxies_edit='s|^#Environment=LLM_PROXY_TRUSTED_PROXIES=.*|&|' clean
  if [[ -n "$ALLOWED_HOSTS" ]]; then
    clean="$(clean_exposure_list hosts "$ALLOWED_HOSTS")" || fail "admin names must be plain host names such as llm.example.com, separated by commas: '${ALLOWED_HOSTS}'"
    hosts_edit="s|^#Environment=LLM_PROXY_ALLOWED_HOSTS=.*|Environment=LLM_PROXY_ALLOWED_HOSTS=${clean}|"
  fi
  if [[ -n "$TRUSTED_PROXIES" ]]; then
    clean="$(clean_exposure_list proxies "$TRUSTED_PROXIES")" || fail "trusted proxies must be addresses or ranges such as 127.0.0.1,::1 or 10.0.0.0/8, separated by commas: '${TRUSTED_PROXIES}'"
    proxies_edit="s|^#Environment=LLM_PROXY_TRUSTED_PROXIES=.*|Environment=LLM_PROXY_TRUSTED_PROXIES=${clean}|"
  fi
  sed -e "$utmp_edit" \
      -e "$hosts_edit" \
      -e "$proxies_edit" \
      -e "s|^User=.*|User=${SVC_USER}|" \
      -e "s|^Group=.*|Group=${SVC_USER}|" \
      -e "s|^Environment=LLM_PROXY_HOME=.*|Environment=LLM_PROXY_HOME=${SVC_ROOT}|" \
      -e "s|^WorkingDirectory=.*|WorkingDirectory=${SVC_ROOT}|" \
      -e "s|^ReadWritePaths=.*|ReadWritePaths=${SVC_ROOT}|" \
      -e "s|^ExecStart=.*|ExecStart=${INSTALL_BIN}|" \
      "$1"
}

# SAVED SELECTIONS — plain KEY=value lines, read with sed and never sourced, so
# the file cannot execute anything. Unattended runs refuse a file that is not
# root-owned.
file_owner() { stat -c '%u' "$1" 2>/dev/null || stat -f '%u' "$1" 2>/dev/null || echo "?"; }

selection() { # $1 = key — last saved value, empty when absent
  [[ -f "$SELECTIONS_FILE" ]] || return 0
  sed -n "s/^$1=//p" "$SELECTIONS_FILE" | tail -n 1
}

save_selection() { # $1 = key, $2 = value (single line)
  [[ "$2" != *$'\n'* ]] || fail "selection $1 must be a single line"
  install -d -m 0700 "$SELECTIONS_DIR"
  local tmp
  tmp="$(mktemp "${SELECTIONS_DIR}/.setup.XXXXXX")"
  { [[ -f "$SELECTIONS_FILE" ]] && grep -v "^$1=" "$SELECTIONS_FILE" || true; printf '%s=%s\n' "$1" "$2"; } > "$tmp"
  chmod 0600 "$tmp"
  mv "$tmp" "$SELECTIONS_FILE"
}

# Load the saved selections for an unattended run. --build on the command line
# still forces a build; everything else falls back to what was chosen last.
load_selections() {
  [[ -f "$SELECTIONS_FILE" ]] || return 1
  [[ "$(file_owner "$SELECTIONS_FILE")" == 0 ]] \
    || fail "${SELECTIONS_FILE} is not owned by root — refusing to reuse it"
  [[ "$(selection DO_BUILD)" == 1 ]] && DO_BUILD=1
  [[ "$(selection START_NOW)" == 0 ]] && START_NOW=0
  # A saved answer, blank included (the operator chose none), replaces what the unit carried; no saved answer leaves it.
  if grep -q '^ALLOWED_HOSTS=' "$SELECTIONS_FILE"; then
    ALLOWED_HOSTS="$(clean_exposure_list hosts "$(selection ALLOWED_HOSTS)")" || fail "${SELECTIONS_FILE}: ALLOWED_HOSTS is not a list of plain host names"
  fi
  if grep -q '^TRUSTED_PROXIES=' "$SELECTIONS_FILE"; then
    TRUSTED_PROXIES="$(clean_exposure_list proxies "$(selection TRUSTED_PROXIES)")" || fail "${SELECTIONS_FILE}: TRUSTED_PROXIES is not a list of addresses or ranges"
  fi
  if [[ "$(selection HELPER)" == 1 && $NO_HELPER == 0 ]]; then
    HELPER=1
    # A remembered install keeps its classes unless this run names others (an install from before the classes were saved was net only).
    [[ "$HELPER_CLASSES_GIVEN" == 1 ]] || HELPER_CLASSES="$(selection HELPER_CLASSES)"; HELPER_CLASSES="${HELPER_CLASSES:-net}"
  fi
  return 0
}

# Print the configuration an install is about to apply. Unattended runs have no
# prompts, so this is the log of what was applied: every value names where it
# came from, and an empty saved choice says so instead of printing a blank.
print_settings() { # $1 = where the unit values came from
  local model llama
  model="$(selection MODEL_DIR_PATH)"
  llama="$(selection LLAMA_BIN_PATH)"
  step "Configuration (${1})"
  info "service user:    ${SVC_USER}"
  info "data root:       ${SVC_ROOT}"
  info "install binary:  ${INSTALL_BIN}"
  info "source binary:   ${PRJ_ROOT}/backend/${BIN_NAME}"
  info "build binary:    $([[ $DO_BUILD == 1 ]] && echo yes || echo "no (pass --build to include new changes)")"
  info "start service:   $([[ ${START_NOW:-1} == 1 ]] && echo yes || echo no)"
  info "model directory: ${model:-(none saved — run ./setup.sh once to record)}"
  info "save models:     $([[ "$(selection MODEL_DIR_ACCESS)" == write ]] && echo "yes, into the model directory" || echo no)"
  info "llama-server:    ${llama:-(none saved — run ./setup.sh once to record)}"
  info "admin names:     ${ALLOWED_HOSTS:-(none)}"
  info "trusted proxies: ${TRUSTED_PROXIES:-(none)}"
  info "saved choices:   ${SELECTIONS_FILE} $([[ -f "$SELECTIONS_FILE" ]] && echo '(found)' || echo '(not found)')"
}

# -----------------------------------------------------------------------------
# ADMIN NAMES — the name a tunnel or reverse proxy serves the admin pages under, and the proxy's address. The service
# refuses the admin pages under any name it does not know (DNS-rebinding guard), and it trusts a proxy's "this was https"
# note only from a listed address. Answers go into the unit and the saved selections, so --unattended keeps them.
# -----------------------------------------------------------------------------
prompt_exposure() {
  step "Admin pages through a tunnel or reverse proxy"
  # A message box first, as the service-user question does: in whiptail/dialog mode lines printed with info/warn are
  # hidden behind the widget, so what the questions mean must be in a box, and a refusal goes into the next prompt's text.
  ui_msgbox "Admin pages through a tunnel or reverse proxy

A tunnel or proxy (Cloudflare Tunnel, Caddy, nginx...) reaches the admin pages under a name of its own, such as llm.example.com. The service refuses any name it does not know, so name it here and the installer allows it.

Leave the name blank (or type none to remove one set earlier) to reach the pages by this machine's address only. Your answers are remembered for later --unattended installs."
  local hosts proxies default_hosts default_proxies note="" tries
  # Defaults: what an earlier run saved (a blank answer counts), else what the installed unit carries.
  if [[ -f "$SELECTIONS_FILE" ]] && grep -q '^ALLOWED_HOSTS=' "$SELECTIONS_FILE"; then
    default_hosts="$(selection ALLOWED_HOSTS)"; default_proxies="$(selection TRUSTED_PROXIES)"
  elif [[ -f "$UNIT_FILE" ]]; then
    default_hosts="$(unit_env_value "$UNIT_FILE" LLM_PROXY_ALLOWED_HOSTS)"; default_proxies="$(unit_env_value "$UNIT_FILE" LLM_PROXY_TRUSTED_PROXIES)"
  else
    default_hosts=""; default_proxies=""
  fi
  # A default that is not plain (a hand-edited unit) is dropped, so a retry can always be answered with Enter; three
  # wrong answers in a row end the question with no name rather than looping.
  default_hosts="$(clean_exposure_list hosts "$default_hosts" 2>/dev/null || true)"
  default_proxies="$(clean_exposure_list proxies "$default_proxies" 2>/dev/null || true)"
  ALLOWED_HOSTS=""
  for tries in 1 2 3; do
    hosts="$(ui_input "${note}Public name for the admin pages, e.g. llm.example.com (blank or 'none' for none):" "$default_hosts")"
    [[ "${hosts,,}" == none ]] && hosts=""
    if ALLOWED_HOSTS="$(clean_exposure_list hosts "$hosts")"; then break; fi
    ALLOWED_HOSTS=""
    note="'${hosts}' is not a plain host name (no https://, port, path, wildcard or IP address). "
    if [[ $tries == 3 ]]; then
      warn "no name set; run the installer again to set one"
      ui_msgbox "No admin name was set: three answers were not plain host names. Run the installer again to set one."
    fi
  done
  TRUSTED_PROXIES=""
  note=""
  if [[ -n "$ALLOWED_HOSTS" ]]; then
    for tries in 1 2 3; do
      proxies="$(ui_input "${note}Address of the tunnel or proxy; 127.0.0.1,::1 when it runs on this machine:" "${default_proxies:-127.0.0.1,::1}")"
      [[ "${proxies,,}" == none ]] && proxies=""
      if TRUSTED_PROXIES="$(clean_exposure_list proxies "$proxies")"; then break; fi
      TRUSTED_PROXIES=""
      note="'${proxies}' is not an address or range. "
      if [[ $tries == 3 ]]; then
        warn "no proxy trusted; the name is allowed but the connection will not count as https"
        ui_msgbox "No proxy was trusted: three answers were not addresses. The name is allowed, but the connection will not count as https. Run the installer again to set it."
      fi
    done
  fi
  save_selection ALLOWED_HOSTS "$ALLOWED_HOSTS"
  save_selection TRUSTED_PROXIES "$TRUSTED_PROXIES"
}

# -----------------------------------------------------------------------------
# SERVICE USER CHOICE — dedicated hardened account (default) vs the invoking
# user's own account. The screen spells out the trade-off before deciding.
# Returns the chosen username on stdout.
# -----------------------------------------------------------------------------
choose_service_user() {
  local invoking="${SUDO_USER:-$(id -un)}"
  if [[ $INTERACTIVE != 1 ]]; then
    echo "$SVC_USER" # non-interactive: keep the default (llm-proxy)
    return
  fi
  ui_msgbox "Who should run the llm-proxy service?

  DEDICATED USER (recommended — '${SVC_USER}')
    A locked system account (no password, no login) that owns nothing
    except the data root. If the proxy is ever compromised, the damage
    is contained: it cannot read your home directory unless you later
    grant access to specific model/binary paths (the installer offers
    that next, via read-only ACLs).

  YOUR OWN ACCOUNT ('${invoking}')
    No access grants ever needed — model dirs and binaries anywhere in
    your home just work. But the proxy and every agent session it spawns
    run with YOUR full identity: they can read everything you can
    (SSH keys, credentials, git tokens, your whole dev tree). A proxy
    bug or a runaway agent touches your files, not a sandbox.

  Pick YOUR OWN ACCOUNT only on a personal, single-user machine where
  the convenience outweighs the exposure."
  local choice
  choice="$(ui_menu "Run the service as:" \
    dedicated "${SVC_USER} — dedicated hardened account (recommended)" \
    current   "${invoking} — your own account (zero setup, broader exposure)" \
    custom    "Another username (system account will be created)")"
  case "$choice" in
    dedicated) echo "$SVC_USER" ;;
    current)   echo "$invoking" ;;
    custom)
      local u
      u="$(ui_input "System username:" "$SVC_USER")"
      [[ -n "$u" ]] || fail "service user cannot be empty"
      echo "$u"
      ;;
  esac
}

# -----------------------------------------------------------------------------
# EXTERNAL PATH ACCESS — explicit opt-in (./setup.sh access): let the service
# user read model dirs / binaries that live outside the data root.
#
# The unit keeps ProtectHome=read-only (no widening of the sandbox: read-only
# everywhere, writable only under the data root), so for reading the only blocker is
# classic Unix permissions. Saving downloaded models needs more, and is a choice
# of its own: see allow_model_downloads. We grant the service user ACLs:
#   - rX (read files, read+traverse dirs) recursively on the target path
#   - x (traverse only) on every parent up to / — reachability WITHOUT
#     listing rights, so /home/<user> stays private
# Nothing is copied or moved; the paths stay where the user put them.
grant_read_access() { # $1 = service user, $2 = path
  local user="$1" path="$2"
  if [[ ! -e "$path" ]]; then
    warn "not found: $path (skipping)"
    return
  fi
  if ! command -v setfacl >/dev/null 2>&1; then
    warn "setfacl not available — install the 'acl' package and re-run (skipping $path)"
    return
  fi
  one_line_clear
  setfacl -R -m "u:${user}:rX" "$path"
  one_line_draw
  # Traverse-only on the parent chain: stop at / (root is traversable already).
  local parent
  parent="$(dirname "$(realpath "$path")")"
  while [[ "$parent" != "/" ]]; do
    # Only where it cannot pass yet: an entry of its own replaces what everyone may do there, so on a shared folder such as
    # /tmp it would take rights away.
    if ! runuser -u "$user" -- ls -d "$parent/." >/dev/null 2>&1 && setfacl -m "u:${user}:x" "$parent" 2>/dev/null; then
      info "  traverse granted on $parent"
    fi
    parent="$(dirname "$parent")"
  done
  success "${user} can now read $path (parents traverse-only)"
}

# The systemd drop-in that makes one folder writable for the service. Prints nothing and fails on a path that cannot be written into a
# root-owned unit safely. The "-" keeps the service starting when the folder is away (an unplugged disk).
render_model_dropin() { # $1 = absolute path
  local dir="$1"
  [[ "$dir" == /* && "$dir" != / && "$dir" != *[\"\\]* && "$dir" != *[[:cntrl:]]* ]] || return 1
  printf '# Written by setup.sh: the service may save downloaded models here.\n[Service]\nReadWritePaths="-%s"\n' "${dir//%/%%}"
}

# Let the service save models into the model folder (Models > Find models). Two things stand in the way, so both are changed: the
# folder's permissions, and the unit's read-only view of everything outside the data root. The service cannot change files that are
# already there, but whoever may write to a folder may also delete or rename what is in it. The folder's owner keeps full access to what the service saves.
allow_model_downloads() { # $1 = service user, $2 = path
  local user="$1" dir owner rendered
  if [[ ! -d "$2" ]]; then
    warn "not a folder: $2 — downloads stay off"
    return
  fi
  if ! command -v setfacl >/dev/null 2>&1; then
    warn "setfacl not available — install the 'acl' package and re-run; downloads stay off"
    return
  fi
  dir="$(realpath "$2")"
  if ! rendered="$(render_model_dropin "$dir")"; then
    warn "the path has a character systemd cannot take: $dir — downloads stay off"
    return
  fi
  owner="$(stat -c '%u' "$dir")"
  one_line_clear
  find "$dir" -type d -exec setfacl -m "u:${user}:rwx,d:u:${user}:rwX,d:u:${owner}:rwX" {} +
  one_line_draw
  install -d -m 0755 "$(dirname "$MODEL_DROPIN")"
  printf '%s\n' "$rendered" > "$MODEL_DROPIN"
  chmod 0644 "$MODEL_DROPIN"
  systemctl daemon-reload
  success "${user} can now save downloaded models in $dir"
}

# Take the unit's write access back. The folder's own permissions go back to read-only with the next grant_read_access.
remove_model_dropin() {
  [[ -f "$MODEL_DROPIN" ]] || return 0
  rm -f "$MODEL_DROPIN"
  rmdir "$(dirname "$MODEL_DROPIN")" 2>/dev/null || true # kept when it holds the owner's own drop-ins
  systemctl daemon-reload
  success "the service can no longer save files in the model folder"
}

# Apply what was chosen for the model folder: read it, and with "write" also save downloads into it. An account that owns the folder needs
# no grant to read it, but the unit still keeps it from writing.
apply_model_access() { # $1 = service user, $2 = path (may be blank), $3 = read|write
  if [[ -n "$2" && "$3" != write ]] && [[ -f "$MODEL_DROPIN" ]] && [[ -d "$2" ]] && command -v setfacl >/dev/null 2>&1; then
    find "$(realpath "$2")" -type d -exec setfacl -x "d:u:$1" {} + 2>/dev/null || true
  fi
  if [[ -z "$2" || "$3" != write ]]; then
    remove_model_dropin
  fi
  [[ -n "$2" ]] || return 0
  grant_read_access "$1" "$2"
  if [[ "$3" == write ]]; then
    allow_model_downloads "$1" "$2"
  fi
}

# Ask whether the service may save models into the folder; the last answer comes first, and the first time that is no.
ask_model_write() { # $1 = path, $2 = last answer
  local -a no=(read "No — only read the models in it") yes=(write "Yes — also save models downloaded in Find models")
  if [[ "$2" == write ]]; then
    ui_menu "Let the service save models in $1?" "${yes[@]}" "${no[@]}"
  else
    ui_menu "Let the service save models in $1?" "${no[@]}" "${yes[@]}"
  fi
}

# -----------------------------------------------------------------------------
# ACCESS — grant the service user read access to external paths (models,
# llama-server binary). Explicit opt-in, never part of install.
# -----------------------------------------------------------------------------
access_flow() {
  # Take the user from the installed unit so the grants go to the account the
  # service actually runs as.
  resolve_unit_settings || true
  if [[ $UNATTENDED == 1 ]]; then
    load_selections || true
  fi
  offer_access_grants
  # A new writable folder reaches the service only when it starts again.
  if [[ $INTERACTIVE == 1 ]] && systemctl is-active --quiet "${BIN_NAME}.service" \
    && ui_confirm "Restart the service now, so that this takes effect? A running chat or job stops."; then
    systemctl restart "${BIN_NAME}.service" || fail "the service did not start again — see: journalctl -u ${BIN_NAME}.service"
    success "service restarted"
  else
    info "restart the service afterwards: sudo systemctl restart ${BIN_NAME}.service"
  fi
}

# Prompt for model dir + llama-server binary paths and grant the service user
# read access via ACLs, and write access to the model dir when chosen. Used by install (dedicated/custom user chosen) and by
# the explicit `access` mode. Saves answers in $SELECTIONS_FILE (root-owned,
# 0600) so later runs prefill them. Interactive runs prompt; unattended runs re-apply
# the saved paths.
offer_access_grants() {
  # Defaults from a previous run, so re-runs don't retype paths.
  local MODEL_DIR_PATH LLAMA_BIN_PATH MODEL_DIR_ACCESS
  MODEL_DIR_PATH="$(selection MODEL_DIR_PATH)"
  MODEL_DIR_ACCESS="$(selection MODEL_DIR_ACCESS)"
  LLAMA_BIN_PATH="$(selection LLAMA_BIN_PATH)"
  if [[ $INTERACTIVE == 1 ]]; then
    step "External model & runtime paths"
    MODEL_DIR_PATH="$(ui_input "Model directory the service should read (blank to skip):" "${MODEL_DIR_PATH:-}")"
    if [[ -n "$MODEL_DIR_PATH" ]]; then
      MODEL_DIR_ACCESS="$(ask_model_write "$MODEL_DIR_PATH" "$MODEL_DIR_ACCESS")"
    fi
    LLAMA_BIN_PATH="$(ui_input "llama-server binary path (blank to skip):" "${LLAMA_BIN_PATH:-}")"
    save_selection MODEL_DIR_PATH "$MODEL_DIR_PATH"
    save_selection MODEL_DIR_ACCESS "${MODEL_DIR_ACCESS:-read}"
    save_selection LLAMA_BIN_PATH "$LLAMA_BIN_PATH"
    success "saved for next run: $SELECTIONS_FILE"
    apply_model_access "$SVC_USER" "$MODEL_DIR_PATH" "${MODEL_DIR_ACCESS:-read}"
    [[ -z "$MODEL_DIR_PATH" && -z "$LLAMA_BIN_PATH" ]] && { info "nothing to do"; return; }
    if [[ -n "$LLAMA_BIN_PATH" ]]; then
      grant_read_access "$SVC_USER" "$LLAMA_BIN_PATH"
    fi
  elif [[ $UNATTENDED == 1 ]]; then
    step "External model & runtime paths"
    if [[ -z "$MODEL_DIR_PATH" && -z "$LLAMA_BIN_PATH" ]]; then
      info "no saved paths in ${SELECTIONS_FILE} — nothing to grant"
      return 0
    fi
    info "reusing saved paths from ${SELECTIONS_FILE}"
    apply_model_access "$SVC_USER" "$MODEL_DIR_PATH" "${MODEL_DIR_ACCESS:-read}"
    if [[ -n "$LLAMA_BIN_PATH" ]]; then
      grant_read_access "$SVC_USER" "$LLAMA_BIN_PATH"
    fi
  else
    info "non-interactive — grant manually with:"
    info "  setfacl -R -m u:${SVC_USER}:rX <path>   (+ traverse on parent dirs)"
  fi
}

# -----------------------------------------------------------------------------
# MASTER KEY (ADR-0166) — the key that opens secrets.json lies beside it, in the data folder. Here the owner can let systemd
# hold it instead: encrypted for this computer in KEY_CRED, and handed to the service at each start through KEY_DROPIN.
# Only ever by hand: the owner has to keep a copy, so an unattended run never moves the key. An update leaves both files alone.
# The key is never an argument of a program (others could read it in the process list) and never in a widget (same reason).
# -----------------------------------------------------------------------------
CRED_NAME="master.key" # the agents' tools refuse any path with this name, so the handed-over file is covered as well

as_service() { runuser -u "$SVC_USER" -- "$@"; } # the data folder is the service user's: root does not write through its links
key_file() { printf '%s/master.key' "$SVC_ROOT"; }
key_is_valid() { [[ "$1" =~ ^[0-9a-f]{64}$ ]]; }

# Whether this is the key the saved keys were made with. Without a hash to compare, the service decides at its start.
key_matches() { # $1 = key
  local expected
  expected="$(as_service cat "$(key_file).hash" 2>/dev/null | tr -d '[:space:]')" || true
  [[ -n "$expected" ]] || return 0
  # shellcheck disable=SC2059 # the key as bytes, not as text
  [[ "$(printf "$(printf '%s' "$1" | sed 's/../\\x&/g')" | sha256sum | cut -d' ' -f1)" == "$expected" ]]
}

read_key_file() { as_service cat "$(key_file)" | tr -d '[:space:]'; }

write_key_file() { # the key on standard input
  # shellcheck disable=SC2016 # expanded by the inner shell
  as_service sh -c 'umask 077; cat > "$1.new" && mv -f "$1.new" "$1"' _ "$(key_file)"
}

open_cred() { systemd-creds decrypt --name="$CRED_NAME" "$1" -; } # $1 = file

# seal_key — encrypt the key for this computer and prove that it opens again. With the TPM chip when there is one: then a copy of
# the disk does not open it either. It is tied to the chip, not to the firmware's state (--tpm2-pcrs=): that changes with a
# firmware update, and the service would not start after one.
KEY_HOLDER=""
seal_key() { # $1 = key
  local new="${KEY_CRED}.new"
  install -d -m 0700 "$SELECTIONS_DIR"
  if systemd-creds has-tpm2 >/dev/null 2>&1 && seal_with "$1" "$new" --with-key=host+tpm2 --tpm2-pcrs=; then
    KEY_HOLDER="this computer's TPM chip"
  elif seal_with "$1" "$new" --with-key=host; then
    KEY_HOLDER="a key of this system in /var/lib/systemd"
  else
    rm -f "$new"
    return 1
  fi
  mv -f "$new" "$KEY_CRED"
}
seal_with() { # $1 = key, $2 = file, then options
  local key="$1" file="$2"; shift 2
  rm -f "$file"
  printf '%s' "$key" | (umask 077; systemd-creds encrypt --name="$CRED_NAME" "$@" - "$file") 2>/dev/null \
    && [[ "$(open_cred "$file" 2>/dev/null)" == "$key" ]]
}

write_key_dropin() {
  install -d -m 0755 "$(dirname "$KEY_DROPIN")"
  # %d is the folder systemd puts the opened credential in: in memory, readable by the service alone.
  printf '# Written by setup.sh (setup.sh key): systemd holds the master key.\n[Service]\nLoadCredentialEncrypted=%s:%s\nEnvironment=LLM_MASTER_KEY_FILE=%%d/%s\n' \
    "$CRED_NAME" "$KEY_CRED" "$CRED_NAME" > "$KEY_DROPIN"
  chmod 0644 "$KEY_DROPIN"
  systemctl daemon-reload
}
remove_key_dropin() {
  rm -f "$KEY_DROPIN"
  rmdir "$(dirname "$KEY_DROPIN")" 2>/dev/null || true # kept when it holds other drop-ins
  systemctl daemon-reload
}

key_tip() {
  if [[ -f "$KEY_DROPIN" ]]; then
    echo "The key that opens your saved keys and tokens is held by systemd, encrypted for this computer."
  else
    printf '%s\n' "The key that opens your saved keys and tokens is ${SVC_ROOT}/master.key." \
      "To let systemd hold it, encrypted for this computer: sudo ./setup.sh key"
  fi
}

key_flow() {
  [[ $INTERACTIVE == 1 ]] || fail "the master key is only moved by hand, because you have to keep a copy of it: sudo ./setup.sh key"
  resolve_unit_settings || fail "there is no installed service here. Without one, the key is master.key in the data folder, or the file LLM_MASTER_KEY_FILE names."
  [[ "$(systemctl show -p Environment --value "${BIN_NAME}.service" 2>/dev/null || true)" != *LLM_MASTER_KEY=* ]] \
    || fail "the service gets its key from LLM_MASTER_KEY in the unit, which comes before every other place. Take that line out first."
  step "Master key"
  local held=0 in_folder=0
  [[ ! -f "$KEY_DROPIN" || ! -f "$KEY_CRED" ]] || held=1
  ! as_service test -f "$(key_file)" || in_folder=1
  if [[ $held == 1 && $in_folder == 1 ]]; then
    info "systemd holds the key already; the file in the data folder is still there"
    finish_key_move
  elif [[ $held == 1 ]]; then
    case "$(ui_menu "systemd holds the master key" \
      back "Leave it so" \
      folder "Put it back into the data folder" \
      enter "Enter my own copy (after moving to another computer)")" in
      folder) key_back_to_folder ;;
      enter)  enter_key ;;
      *)      info "nothing changed" ;;
    esac
  elif [[ $in_folder == 1 ]]; then
    move_key_to_system
  else
    warn "there is no master key: neither in $(key_file) nor held by systemd"
    enter_key
  fi
}

move_key_to_system() {
  command -v systemd-creds >/dev/null 2>&1 || fail "this systemd cannot hold a key (it takes version 250 or newer). The key stays in $(key_file)."
  grep -qa LLM_MASTER_KEY_FILE "$INSTALL_BIN" || fail "the installed version cannot take the key from systemd yet. Update first: sudo ./setup.sh update"
  ui_msgbox "The master key opens your saved API keys and tokens. It lies beside them, in ${SVC_ROOT}: whoever copies that folder can open them.

systemd can hold it instead, encrypted for this computer. You then see the key once and must keep a copy, in a password manager for example. Without it, another computer, or this one after a new installation of the system, cannot open the saved keys.

The service restarts. A running chat or job stops."
  ui_confirm "Let systemd hold the master key? [y/N]" || { info "nothing changed"; return 0; }
  local key
  key="$(read_key_file)" || fail "could not read $(key_file). Nothing was changed."
  key_is_valid "$key" || fail "$(key_file) does not hold a key. Nothing was changed."
  key_matches "$key" || fail "$(key_file) is not the key the saved keys were made with. Nothing was changed."
  seal_key "$key" || fail "systemd could not encrypt the key and open it again. The key stays in $(key_file)."
  write_key_dropin
  info "restarting, and waiting until the service answers"
  if ! bring_up; then
    journalctl -u "${BIN_NAME}.service" -n "$START_LOG_LINES" --no-pager 2>/dev/null | sed 's/^/    /' >&2 || true
    remove_key_dropin
    rm -f "$KEY_CRED"
    bring_up || fail "the service did not start with the key from systemd, nor as before. The key is still in $(key_file). See: journalctl -u ${BIN_NAME}.service"
    fail "the service did not start with the key from systemd, so everything is as before and it runs again"
  fi
  success "systemd holds the key, encrypted with ${KEY_HOLDER}, and the service answers"
  finish_key_move
}

# The file in the data folder goes only when the owner shows that a copy is kept.
finish_key_move() {
  local key answer
  key="$(open_cred "$KEY_CRED" 2>/dev/null)" || fail "systemd cannot open the key it holds. The file in the data folder stays."
  [[ "$(read_key_file)" == "$key" ]] || fail "the key in the data folder is not the one systemd holds. Nothing was deleted; keep both until you know which one opens your saved keys."
  printf '\n  Your master key. Keep it somewhere safe, away from this computer:\n\n    %s%s%s\n\n' "$BOLD" "$key" "$NC"
  read -r -p "  Type its last 6 characters to say that you have a copy (Enter to do this later): " answer || true
  [[ ! -t 1 ]] || printf '\033[H\033[2J\033[3J' # off the screen and out of its history
  if [[ "${answer,,}" != "${key: -6}" ]]; then
    warn "the file stays: $(key_file). Until it is gone, a copy of the folder still opens your keys. Finish with: sudo ./setup.sh key"
    return 0
  fi
  as_service rm -f "$(key_file)"
  success "$(key_file) is deleted; only systemd and your copy have the key now"
  info "older copies of the folder still hold it"
}

key_back_to_folder() {
  local key
  key="$(open_cred "$KEY_CRED" 2>/dev/null)" || fail "systemd cannot open the key it holds. Enter your own copy instead: sudo ./setup.sh key"
  use_key_from_folder "$key"
}

enter_key() {
  local key
  printf '\n'
  read -rs -p "  Your copy of the master key (64 characters, not shown): " key || true
  printf '\n'
  key="$(printf '%s' "${key,,}" | tr -d '[:space:]')"
  key_is_valid "$key" || fail "that is not a master key: it has 64 characters, 0 to 9 and a to f. Nothing was changed."
  key_matches "$key" || fail "that is a master key, but not the one the saved keys here were made with. Nothing was changed."
  use_key_from_folder "$key"
  info "to let systemd hold it again: sudo ./setup.sh key"
}

use_key_from_folder() { # $1 = key
  printf '%s' "$1" | write_key_file || fail "could not write $(key_file)"
  [[ ! -f "$KEY_DROPIN" ]] || remove_key_dropin
  info "restarting, and waiting until the service answers"
  bring_up || fail "the service did not start with the key in $(key_file). See: journalctl -u ${BIN_NAME}.service"
  rm -f "$KEY_CRED" # only now: until here it was the way back
  success "the key is in $(key_file), and the service answers"
}

# -----------------------------------------------------------------------------
# SERVICE CONTROL — start/stop/restart/status + logs, for visibility when the
# service has failed. Run with sudo (systemd/journalctl need root).
# -----------------------------------------------------------------------------
service_flow() {
  if [[ $UNATTENDED == 1 ]]; then
    fail "unattended mode has no service menu — use: sudo systemctl <start|stop|restart|status> ${BIN_NAME}.service"
  fi
  local UNIT_NAME="${BIN_NAME}.service"
  if ! command -v systemctl >/dev/null 2>&1; then
    fail "systemd not found on this host"
  fi
  # Every action's output is shown in a scrollable textbox, not printed to
  # the terminal: the menu redraws after each action and would cover it.
  local tmp out
  tmp="$(mktemp)"
  trap 'rm -f "$tmp"' RETURN
  while :; do
    local action
    action="$(ui_menu "Service control — ${UNIT_NAME}" \
      start   "Start the service" \
      stop    "Stop the service" \
      restart "Restart the service (clears failed-state first)" \
      status  "Status — active state, PID, enablement" \
      logs    "Logs — last 100 lines" \
      follow  "Logs — follow live (Ctrl+C to exit)" \
      back    "Back")"
    case "$action" in
      start | stop | restart)
        [[ $action == restart ]] && systemctl reset-failed "$UNIT_NAME" 2>/dev/null || true
        if out="$(systemctl "$action" "$UNIT_NAME" 2>&1)"; then
          printf 'service %s: OK\n%s' "$action" "${out:-}" > "$tmp"
        else
          printf 'service %s FAILED:\n\n%s\n\nCheck: journalctl -u %s -n 50 --no-pager' \
            "$action" "$out" "$UNIT_NAME" > "$tmp"
        fi
        ui_textbox "$tmp" "Service ${action}"
        ;;
      status)
        systemctl status "$UNIT_NAME" --no-pager >"$tmp" 2>&1 || true
        ui_textbox "$tmp" "Service status"
        ;;
      logs)
        journalctl -u "$UNIT_NAME" -n 100 --no-pager >"$tmp" 2>&1 || true
        ui_textbox "$tmp" "Last 100 log lines"
        ;;
      follow)
        info "following ${UNIT_NAME} — Ctrl+C to stop (service keeps running)"
        journalctl -u "$UNIT_NAME" -n 20 -f || true
        ;;
      *)
        return
        ;;
    esac
  done
}

# -----------------------------------------------------------------------------
# BUILD — scripts/build.sh is the single build implementation (setup.sh and
# launch.sh call it; it also runs standalone). Its output goes to a log; the
# screen shows one progress line, drawn from the stages the script names
# (scripts/lib/progress.sh). The log is shown only when the build fails.
# -----------------------------------------------------------------------------
BUILD_TAIL=25

# Self-heal repo ownership before a user-run build: earlier root-run builds
# leave root-owned files (frontend_dist etc.) that break the build with EACCES.
repair_root_owned() {
  [[ -n "${SUDO_USER:-}" ]] || return 0
  find "$PRJ_ROOT" -user root -print -quit 2>/dev/null | grep -q . || return 0
  ui_pause "repairing root-owned files in the repo (from older root-run builds)..."
  chown -R "$SUDO_USER":"$(id -gn "$SUDO_USER")" "$PRJ_ROOT"
  success "repo ownership repaired (was: root)"
}

# build_command [env-prefix] — the shell command that runs scripts/build.sh as
# the invoking user. Under sudo the toolchain lives in that user's login
# environment and sudo's reset PATH hides it, so go is located explicitly (some
# users only have go on PATH via an interactive shell config `bash -l` never
# reads). A captured build passes "NO_COLOR=1" so the log is plain text.
build_command() {
  local prefix="${1:-}${1:+ }" go_bin user_home
  local script
  script="cd $(printf '%q' "$PRJ_ROOT") && ${prefix}BUILD_INLINE=1 ./scripts/build.sh"
  if [[ -z "${SUDO_USER:-}" ]]; then
    printf '%sBUILD_INLINE=1 bash %q' "$prefix" "$PRJ_ROOT/scripts/build.sh"
    return
  fi
  go_bin="$(sudo -u "$SUDO_USER" bash -lc 'command -v go' 2>/dev/null | tail -n1 || true)"
  # A login shell may print a banner before the path (and "" when go is not on
  # PATH at all), so only trust an executable result; otherwise scan the common
  # install locations.
  if [[ ! -x "$go_bin" ]]; then
    user_home="$(getent passwd "$SUDO_USER" 2>/dev/null | cut -d: -f6 || true)"
    go_bin="$(find_go_bin "$user_home" || true)"
  fi
  if [[ -n "$go_bin" ]]; then
    printf 'sudo -u %q env PATH=%q:%q bash -lc %q' "$SUDO_USER" "$(dirname "$go_bin")" "$PATH" "$script"
  else
    printf 'sudo -u %q bash -lc %q' "$SUDO_USER" "$script"
  fi
}

# build_step — build through scripts/build.sh behind a progress bar.
build_step() {
  repair_root_owned
  local log began=$SECONDS rc=0
  log="$(mktemp "${TMPDIR:-/tmp}/${BIN_NAME}-build.XXXXXX")"
  [[ $ONE_LINE == 0 ]] || PROGRESS_SHARE=$ONE_LINE_BUILD
  progress_run "$log" "$(build_command "NO_COLOR=1 BUILD_PROGRESS=1")" || rc=$?
  ONE_LINE_AT=$ONE_LINE_BUILD; ONE_LINE_STEP=2
  if (( rc != 0 )); then
    local stage; stage="$(progress_stage "$log")"
    one_line_stop # no bar is drawn again in the middle of what went wrong
    grep -v "^$PROGRESS_MARK " "$log" | tail -n "$BUILD_TAIL" | sed 's/^/    /' >&2 || true
    [[ ! -f "$INSTALL_BIN" ]] || warn "nothing was installed: the version that was there stays as it is" >&2
    fail "build failed${stage:+ at \"$stage\"} — the full log is $log"
  fi
  rm -f "$log"
  success "built $(built_version) in $((SECONDS - began))s"
}

# built_version — what the new binary calls itself; plain words when it does not say.
built_version() {
  local v
  v="$(git -C "$PRJ_ROOT" -c safe.directory="$PRJ_ROOT" describe --tags --match 'v[0-9]*' 2>/dev/null || true)"
  printf '%s' "${v:-the service}"
}

# -----------------------------------------------------------------------------
# PRIVILEGED HELPER (opt-in; ADR-0034, Constitution I.11) — installed only when --helper is given, with
# scripts/install-helper.sh, which owns the units and the checks. An installed helper is otherwise left alone.
# -----------------------------------------------------------------------------
helper_installed() { [[ -f "$HELPER_BIN_INSTALLED" ]] || systemctl cat llm-proxy-helper-net.socket >/dev/null 2>&1 || systemctl cat llm-proxy-helper-radio.socket >/dev/null 2>&1; }

helper_step() {
  local built="$PRJ_ROOT/backend/llm-proxy-helper"
  if [[ $NO_HELPER == 1 ]]; then
    save_selection HELPER 0 2>/dev/null || true
    if helper_installed; then
      step "Privileged helper"
      run_quiet "$PRJ_ROOT/scripts/install-helper.sh" net --uninstall || warn "helper removal reported a problem"
    fi
    # The radio unit (Constitution I.16) has its own units; removing the helper removes it too.
    if systemctl cat llm-proxy-helper-radio.socket >/dev/null 2>&1; then
      run_quiet "$PRJ_ROOT/scripts/install-helper.sh" radio --uninstall || warn "radio helper removal reported a problem"
    fi
    return 0
  fi
  if [[ $HELPER == 0 ]]; then
    # The helper and the service share one wire format and one action list, so a helper that is installed follows a rebuild.
    if helper_installed && [[ $DO_BUILD == 1 && -x "$built" ]]; then
      step "Privileged helper"
      install -o root -g root -m 0755 "$built" "$HELPER_BIN_INSTALLED"
      success "installed helper refreshed from this build (its action list is unchanged)"
    fi
    return 0
  fi
  step "Privileged helper"
  [[ -x "$built" ]] || fail "$built not found — build it too: add --build"
  local class
  helper_installed || HELPER_NEW=1
  for class in ${HELPER_CLASSES//,/ }; do
    run_quiet "$PRJ_ROOT/scripts/install-helper.sh" "$class" --install \
      --bin "$built" --group "$SVC_USER" --service-unit "${BIN_NAME}.service" || fail "helper install failed ($class)"
  done
  save_selection HELPER 1
  save_selection HELPER_CLASSES "$HELPER_CLASSES"
  success "helper installed (${HELPER_CLASSES})"
}

# helper_tip is the reminder printed at the end of an install: how to add the helper when it is not there, what to do next when it is.
helper_tip() {
  if helper_installed; then
    printf '%s\n' "PRIVILEGED HELPER is installed (UDP scans, OS detection, Wi-Fi listening). It does nothing until you turn each" \
      "action on: admin interface -> Network -> Settings -> Privileged helper (needs your passphrase)." \
      "It scans only the ranges declared in Network -> Settings, and changes to them apply at once." \
      "Remove it: sudo ./setup.sh --install --unattended --no-helper"
  else
    printf '%s\n' "OPTIONAL: UDP scans and OS detection need the privileged helper (a separate, off-by-default" \
      "process). To add it: sudo ./setup.sh --install --build --unattended --helper" \
      "Help: docs/service_setup.md -> Privileged helper (Network -> Settings shows this too)."
  fi
}

# -----------------------------------------------------------------------------
# REPLACING A RUNNING VERSION — the binary and the unit that worked are kept until the new ones do. When the service was
# running and the new version does not start, they are put back and started again.
# -----------------------------------------------------------------------------
WAS_ACTIVE=0       # the service was running before this install
PREVIOUS_BIN=""    # copy of the binary this install replaced
PREVIOUS_UNIT=""   # text of the unit this install replaced
SETTLE_SECONDS=3   # how long a started service must stay up to count as started
START_LOG_LINES=20

check_install_space() {
  local free need
  need=$(( $(wc -c < "$SRC_BIN") * 2 / 1024 / 1024 + 20 )) # the new binary beside the one it replaces
  free="$(free_mb "$(dirname "$INSTALL_BIN")")"
  [[ -z "$free" ]] || (( free >= need )) || fail "only ${free} MB is free for ${INSTALL_BIN}; about ${need} MB is needed. Nothing was changed."
}

# The new file is written beside the old one and then takes its name, so there is never half a binary under it.
install_binary() {
  if [[ -f "$INSTALL_BIN" && $FORCE != 1 ]] && cmp -s "$SRC_BIN" "$INSTALL_BIN"; then
    success "already installed and identical: $INSTALL_BIN (skipping)"
    return 0
  fi
  if [[ $WAS_ACTIVE == 1 && -f "$INSTALL_BIN" ]]; then
    cp -p "$INSTALL_BIN" "${INSTALL_BIN}.previous" || fail "could not keep a copy of the installed program, so it was not replaced and the service was not restarted."
    PREVIOUS_BIN="${INSTALL_BIN}.previous"
  fi
  if ! { install -m 0755 "$SRC_BIN" "${INSTALL_BIN}.new" && mv -f "${INSTALL_BIN}.new" "$INSTALL_BIN"; }; then
    rm -f "${INSTALL_BIN}.new"
    fail "could not write ${INSTALL_BIN}. The program that was there is still in place, and the service was not restarted."
  fi
  success "installed $INSTALL_BIN"
}

# bring_up — start the service and make sure it stays. The unit is Type=notify: systemctl returns when the service has said that it
# answers (its database and a page), or fails.
bring_up() {
  local unit="${BIN_NAME}.service" pid
  # Clears what a crash loop left behind, or the start is refused as "repeated too quickly".
  systemctl reset-failed "$unit" 2>/dev/null || true
  run_quiet systemctl restart "$unit" || return 1
  pid="$(systemctl show -p MainPID --value "$unit" 2>/dev/null || true)"
  sleep "$SETTLE_SECONDS"
  systemctl is-active --quiet "$unit" && [[ "$(systemctl show -p MainPID --value "$unit" 2>/dev/null || true)" == "$pid" ]]
}

start_service() {
  local unit="${BIN_NAME}.service"
  systemctl enable "$unit" >/dev/null 2>&1 || warn "the service will not start with the computer — see: systemctl enable $unit"
  info "starting, and waiting until it answers"
  if bring_up; then
    success "the service is running and answers — PID $(systemctl show -p MainPID --value "$unit")"
    return 0
  fi
  one_line_stop
  warn "the service did not start. The last lines of its log:" >&2
  journalctl -u "$unit" -n "$START_LOG_LINES" --no-pager 2>/dev/null | sed 's/^/    /' >&2 || true
  [[ $WAS_ACTIVE == 1 && ( -n "$PREVIOUS_BIN" || -n "$PREVIOUS_UNIT" ) ]] \
    || fail "the service is not running. The whole log: journalctl -u $unit"
  info "putting the previous version back" >&2
  if restore_previous; then
    fail "the new version did not start, so the previous one is running again. The whole log: journalctl -u $unit"
  fi
  fail "neither the new version nor the previous one started: the service is NOT running. The whole log: journalctl -u $unit"
}

restore_previous() {
  systemctl stop "${BIN_NAME}.service" 2>/dev/null || true # it may still be trying to start
  if [[ -n "$PREVIOUS_BIN" ]]; then
    mv -f "$PREVIOUS_BIN" "$INSTALL_BIN" || return 1
  fi
  if [[ -n "$PREVIOUS_UNIT" ]]; then
    printf '%s\n' "$PREVIOUS_UNIT" > "$UNIT_FILE" || return 1
    systemctl daemon-reload || return 1
  fi
  bring_up
}

forget_previous() {
  [[ -z "$PREVIOUS_BIN" ]] || rm -f "$PREVIOUS_BIN"
  PREVIOUS_BIN=""; PREVIOUS_UNIT=""
}

# -----------------------------------------------------------------------------
# INSTALL
# -----------------------------------------------------------------------------
install_flow() {
  START_NOW=1
  [[ $UPDATE == 0 || -f "$UNIT_FILE" ]] || fail "there is no installed service to update — run: sudo ./setup.sh install"
  if [[ $UNATTENDED == 1 ]]; then
    local origin="defaults (no previous install found)"
    if resolve_unit_settings; then
      origin="previous install (${UNIT_FILE})"
    fi
    # Same guard as the interactive path: a malformed unit must not make us
    # chown / or write an empty ExecStart.
    [[ "$SVC_ROOT" == "/" || -z "$SVC_ROOT" ]] && fail "data root must be a real directory (not / or empty): '${SVC_ROOT}'"
    [[ -n "$INSTALL_BIN" ]] || fail "binary install path cannot be empty"
    load_selections || true
    # An update always ends with the new version running, whatever the first install chose.
    [[ $UPDATE == 0 ]] || { DO_BUILD=1; START_NOW=1; }
    one_line_start
    print_settings "$origin"
  elif [[ $INTERACTIVE == 1 ]]; then
    step "Configuration"
    # What is installed now is what the questions start from.
    resolve_unit_settings || true
    SVC_ROOT="$(ui_input "Data root:" "$SVC_ROOT")"
    INSTALL_BIN="$(ui_input "Binary install path:" "$INSTALL_BIN")"
    # Refuse values that would corrupt the unit or the filesystem.
    [[ "$SVC_ROOT" == "/" || -z "$SVC_ROOT" ]] && fail "data root must be a real directory (not / or empty)"
    [[ -n "$INSTALL_BIN" ]] || fail "binary install path cannot be empty"
    SVC_USER="$(choose_service_user)"
    info "user=$SVC_USER root=$SVC_ROOT bin=$INSTALL_BIN backend=$UI_BACKEND"
    prompt_exposure
    ui_confirm "Start the service when done?" || START_NOW=0
    save_selection DO_BUILD "$DO_BUILD"
    save_selection START_NOW "$START_NOW"
  else
    one_line_start
    step "Configuration"
    info "user=$SVC_USER root=$SVC_ROOT bin=$INSTALL_BIN backend=$UI_BACKEND"
  fi

  step "Binary"
  if [[ $DO_BUILD == 1 ]]; then
    build_step
  fi
  SRC_BIN="$PRJ_ROOT/backend/${BIN_NAME}"
  [[ -x "$SRC_BIN" ]] || fail "$SRC_BIN not found — build it first (scripts/build.sh) or pick 'Install (with build)'."
  # Put in place further down, just before the service restarts: whatever stops this run until then leaves the installed
  # version alone.
  check_install_space
  success "ready: $SRC_BIN"

  step "Service user (${SVC_USER})"
  if id "$SVC_USER" &>/dev/null; then
    success "user exists (skipping)"
  else
    one_line_clear # useradd and usermod may have something to say: on a row of their own, not on the end of the line
    useradd --system --home-dir "$SVC_ROOT" --shell /usr/sbin/nologin "$SVC_USER"
    success "created system user ${SVC_USER} (no password, nologin — login-locked by design)"
  fi

  # GPU device access. The service launches llama-server as this user, so it
  # must be in the device groups: AMD ROCm /dev/kfd and /dev/dri/renderD* are
  # root:render, generic DRI /dev/dri/card* is root:video. Without them
  # llama.cpp enumerates no GPU and silently falls back to CPU, which then
  # collides with the unit's memory ceiling. Add whichever groups exist;
  # `usermod -aG` is idempotent for an existing member.
  local gpu_group gpu_groups=0
  if command -v getent >/dev/null 2>&1; then
    for gpu_group in render video; do
      if getent group "$gpu_group" >/dev/null 2>&1; then
        one_line_clear
        usermod -aG "$gpu_group" "$SVC_USER"
        success "added ${SVC_USER} to ${gpu_group} (GPU device access)"
        gpu_groups=1
      fi
    done
  fi
  [[ $gpu_groups == 1 ]] || warn "no render/video groups found — a GPU local model may not be visible to the service"

  # External paths (models, llama-server binary) only need explicit grants
  # when the service does NOT run as the invoking user — its own files are
  # readable by definition.
  if [[ "$SVC_USER" != "${SUDO_USER:-$(id -un)}" ]]; then
    offer_access_grants
  else
    step "External model & runtime paths"
    success "service runs as you — model dirs and binaries are readable, no grants needed"
    info "to download models from the admin page, allow saving into the model folder: sudo ./setup.sh access"
  fi

  step "Data root (${SVC_ROOT})"
  if [[ -d "$SVC_ROOT" ]]; then
    # Fix ownership if the dir predates this install or was created by root —
    # the service runs as SVC_USER and must be able to write here.
    local owner
    owner="$(stat -c '%U' "$SVC_ROOT" 2>/dev/null || stat -f '%Su' "$SVC_ROOT" 2>/dev/null || echo "?")"
    if [[ "$owner" != "$SVC_USER" ]]; then
      one_line_clear
      chown -R "$SVC_USER":"$SVC_USER" "$SVC_ROOT"
      one_line_draw
      success "exists — ownership corrected to ${SVC_USER} (was: ${owner})"
    else
      success "exists, owned by ${SVC_USER} (skipping)"
    fi
  else
    install -d -m 0700 -o "$SVC_USER" -g "$SVC_USER" "$SVC_ROOT"
    success "created (0700, owned by ${SVC_USER})"
  fi

  step "Legacy state migration"
  LEGACY_HOME=""
  command -v getent >/dev/null 2>&1 && LEGACY_HOME="$(getent passwd "${SUDO_USER:-}" 2>/dev/null | cut -d: -f6 || true)"
  LEGACY_DIR="${LEGACY_HOME:-}/.config/${BIN_NAME}"
  if [[ -n "$LEGACY_HOME" && -d "$LEGACY_DIR" ]]; then
    if [[ -f "$SVC_ROOT/settings.yml" ]]; then
      success "legacy dir found but $SVC_ROOT is already initialized (skipping)"
    elif ui_confirm "Found legacy state at $LEGACY_DIR — copy it into $SVC_ROOT?"; then
      cp -a "$LEGACY_DIR/." "$SVC_ROOT/"
      one_line_clear
      chown -R "$SVC_USER":"$SVC_USER" "$SVC_ROOT"
      one_line_draw
      success "state migrated (original left untouched)"
    fi
  else
    success "no legacy state found (skipping)"
  fi

  step "settings.yml → workspaces_dir"
  SETTINGS="$SVC_ROOT/settings.yml"
  if [[ ! -f "$SETTINGS" ]]; then
    info "no settings.yml yet — writing a stub"
    printf 'workspaces_dir: workspaces\n' > "$SETTINGS"
    chown "$SVC_USER":"$SVC_USER" "$SETTINGS"; chmod 0600 "$SETTINGS"
    success "created settings.yml with workspaces_dir: workspaces"
  # A present-but-EMPTY value (workspaces_dir: "") is treated as unset by the
  # backend and falls through to the default, so require a non-empty value
  # before declaring the setting done.
  elif grep -Eq '^workspaces_dir:[[:space:]]*[^[:space:]#]+' "$SETTINGS" 2>/dev/null; then
    success "workspaces_dir already set (skipping)"
  elif ui_confirm "Append 'workspaces_dir: workspaces' to $SETTINGS?"; then
    # Guard against appending to a file without a trailing newline (would
    # otherwise merge into the last YAML line).
    if [[ -s "$SETTINGS" ]] && [[ -n "$(tail -c1 "$SETTINGS")" ]]; then
      echo >> "$SETTINGS"
    fi
    echo 'workspaces_dir: workspaces' >> "$SETTINGS"
    success "appended workspaces_dir: workspaces"
  else
    warn "left as-is — agent workspaces may hit a read-only \$HOME under ProtectHome"
  fi

  step "Unit file"
  UNIT="$UNIT_FILE"
  # Render the unit template with the configured user/root. The template
  # ships with defaults; the six tokens below are the only host-specific
  # values. Custom SVC_USER/SVC_ROOT prompts would otherwise produce a unit
  # that runs the wrong user / wrong data root.
  #
  # Hardening is NOT rendered here — it travels with the template so it cannot
  # drift. In particular the template's SystemCallFilter=@system-service also
  # lists the three Landlock syscalls (landlock_create_ruleset,
  # landlock_add_rule, landlock_restrict_self) that the agent OS-sandboxing
  # layer probes at boot and uses to jail agent children. systemd's default
  # action on a non-allowlisted syscall is to KILL the process, so a systemd
  # whose @system-service predates Landlock would crash-loop the service with
  # "code=dumped, status=31/SYS" (SIGSYS). Keep them in the template; editing
  # the template and re-running this flow reinstalls the unit (the cmp below
  # detects the change).
  WAS_ACTIVE=0
  ! systemctl is-active --quiet "$BIN_NAME.service" || WAS_ACTIVE=1
  local first_install=0
  [[ -f "$UNIT" ]] || first_install=1
  local RENDERED
  RENDERED="$(mktemp "${TMPDIR:-/tmp}/${BIN_NAME}-unit.XXXXXX")"
  render_unit "docs/services/${BIN_NAME}.service" > "$RENDERED"
  if [[ -f "$UNIT" ]] && [[ $FORCE != 1 ]] && cmp -s "$RENDERED" "$UNIT" 2>/dev/null; then
    rm -f "$RENDERED"
    success "already installed and identical (skipping)"
  else
    [[ ! -f "$UNIT" ]] || PREVIOUS_UNIT="$(cat "$UNIT")"
    one_line_clear
    install -m 0644 "$RENDERED" "$UNIT"
    rm -f "$RENDERED"
    systemctl daemon-reload
    one_line_draw
    success "installed (User=$SVC_USER, root=$SVC_ROOT) + daemon-reloaded"
  fi

  # A key that an earlier installation gave to systemd is still there: the data folder has none to start with.
  if [[ -f "$KEY_CRED" && ! -f "$KEY_DROPIN" && ! -f "$(key_file)" ]]; then
    write_key_dropin
    success "systemd hands over the master key it kept"
  fi

  step "Install binary"
  install_binary

  if [[ $START_NOW == 1 ]]; then
    step "Enable & start"
    start_service
  fi
  forget_previous

  if command -v systemctl >/dev/null 2>&1 && command -v systemd-analyze >/dev/null 2>&1; then
    SCORE="$(systemd-analyze security "$BIN_NAME.service" 2>/dev/null | tail -1 || true)"
    info "hardening: ${SCORE:-n/a}"
  fi

  helper_step

  # Refresh the dev launcher's env file so ./launch.sh defaults to the same
  # data root the service uses. Values are defaults only — anything exported
  # before ./launch.sh wins.
  printf '# generated by setup.sh — refreshed on every install\nLLM_PROXY_HOME=%q\n' "$SVC_ROOT" > "$PRJ_ROOT/.launch.env"
  success "dev launcher env refreshed: .launch.env (LLM_PROXY_HOME=$SVC_ROOT)"

  one_line_done
  [[ $START_NOW == 1 ]] || info "start skipped — enable later with: sudo systemctl enable --now ${BIN_NAME}"
  if [[ $UPDATE == 1 ]]; then
    printf '\n'
    success "${BIN_NAME} is up to date and running ($(built_version))"
    info "logs: journalctl -u ${BIN_NAME}.service -f"
    helper_next
    return 0
  fi
  # A run without questions on a host that had the service already: what it is and where, not the first-time instructions again.
  if [[ $INTERACTIVE == 0 && $first_install == 0 ]]; then
    short_summary
    return 0
  fi
  ui_msgbox "Install complete.
UI:    http://127.0.0.1:4001 (a new install listens on this machine only)${ALLOWED_HOSTS:+
Name:  https://${ALLOWED_HOSTS%%,*}/admin/ (through your tunnel or proxy)}
Logs:  journalctl -u ${BIN_NAME}.service -f
Data:  ${SVC_ROOT} (single root: settings, DB, logs, workspaces)

NEXT, set the passphrase that signs you in. Until you do, the admin
interface is locked and shows only the setup page:
  sudo ${INSTALL_BIN} auth setup-code
then open /admin/setup in the UI and enter the code with a passphrase.

$(helper_tip)

$(key_tip)

To reach the UI from another computer: use an SSH tunnel
  ssh -L 4001:127.0.0.1:4001 <user>@<host>
or put a TLS front end in front (docs/service_setup.md, Encrypted access),
or set server.bind in ${SVC_ROOT}/settings.yml."
}

# The one thing a newly installed helper still needs from the operator.
helper_next() {
  [[ $HELPER_NEW == 0 ]] || info "helper: declare a scan range and turn each action on in the admin interface (Network -> Settings, and Radio)"
}

short_summary() {
  local state="installed, not started"
  [[ $START_NOW != 1 ]] || state="running"
  printf '\n'
  # The checkout's version is the installed one only when this run built it.
  [[ $DO_BUILD != 1 ]] || state="${state} ($(built_version))"
  success "${BIN_NAME} is ${state}"
  [[ -z "$ALLOWED_HOSTS" ]] || info "name: https://${ALLOWED_HOSTS%%,*}/admin/"
  info "UI:   http://127.0.0.1:4001 (unless server.bind says otherwise)"
  info "logs: journalctl -u ${BIN_NAME}.service -f"
  # A first install that stopped part-way reads as a reinstall when run again, so the way in is named here too.
  info "no passphrase yet? sudo ${INSTALL_BIN} auth setup-code, then open /admin/setup"
  helper_next
}

# -----------------------------------------------------------------------------
# UNINSTALL — also serves the purge flow (PURGE=1: no per-item asks, erase all)
# -----------------------------------------------------------------------------
uninstall_flow() {
  local UNIT="$UNIT_FILE"
  # Read the actually-installed user/root/binary so we tear down what was
  # installed, not today's defaults (a custom binary path survives this way).
  resolve_unit_settings || true

  step "Artifacts found"
  [[ -f "$UNIT" ]]           && info "unit:         $UNIT"        || info "unit:         (not installed)"
  [[ -f "$INSTALL_BIN" ]]    && info "binary:       $INSTALL_BIN"  || info "binary:       (not installed)"
  [[ -d "$SVC_ROOT" ]]       && info "data root:    $SVC_ROOT"     || info "data root:    (not present)"
  id "$SVC_USER" &>/dev/null && info "service user: $SVC_USER"     || info "service user: (not present)"

  if helper_installed; then
    step "Privileged helper"
    "$PRJ_ROOT/scripts/install-helper.sh" net --uninstall || warn "helper removal reported a problem — check: systemctl status llm-proxy-helper-net.socket"
  fi
  if systemctl cat llm-proxy-helper-radio.socket >/dev/null 2>&1; then
    "$PRJ_ROOT/scripts/install-helper.sh" radio --uninstall || warn "radio helper removal reported a problem"
  fi

  step "Stop & disable service"
  if [[ -f "$UNIT" ]]; then
    systemctl stop "$BIN_NAME.service" 2>/dev/null || true
    systemctl disable "$BIN_NAME.service" 2>/dev/null || true
    systemctl reset-failed "$BIN_NAME.service" 2>/dev/null || true
    success "service stopped and disabled"
  else
    success "nothing to stop (skipping)"
  fi

  step "Remove unit file"
  remove_model_dropin
  if [[ -f "$KEY_DROPIN" ]]; then
    remove_key_dropin
    info "the master key stays, encrypted, in $KEY_CRED; installing again uses it"
  fi
  if [[ -f "$UNIT" ]]; then
    rm -f "$UNIT"
    systemctl daemon-reload
    success "unit removed + daemon-reloaded"
  else
    success "no unit file (skipping)"
  fi

  step "Binary"
  if [[ -f "$INSTALL_BIN" ]] && { [[ $PURGE == 1 ]] || ui_confirm "Remove $INSTALL_BIN? [y/N]"; }; then
    rm -f "$INSTALL_BIN"
    success "binary removed"
  else
    info "binary kept"
  fi

  step "Data root (${SVC_ROOT})"
  if [[ ! -d "$SVC_ROOT" ]]; then
    success "not present (skipping)"
  elif [[ $PURGE != 1 ]] && ui_confirm "Keep data at $SVC_ROOT (recommended — DB, secrets, master.key)?"; then
    info "data kept — reinstalling later picks it up automatically"
  elif [[ $PURGE == 1 ]] || ui_confirm "Really delete everything under $SVC_ROOT? IRREVERSIBLE. [y/N]"; then
      # PURGE mode was already gated by the typed PURGE in purge_flow —
      # do not ask twice. Plain uninstall types DELETE here.
      if [[ $PURGE == 1 ]]; then
        rm -rf "$SVC_ROOT"
        success "data root erased (purge)"
      else
        local d=""
        if [[ $UI_BACKEND == ansi ]]; then
          read -r -p "  type DELETE to confirm: " d || true
        else
          d="$(ui_input "Type DELETE to confirm:" "")"
        fi
        if [[ "$d" == "DELETE" ]]; then
          rm -rf "$SVC_ROOT"
          success "data root deleted"
        else
          warn "confirmation did not match DELETE — data kept"
        fi
      fi
  else
    warn "deletion aborted — data kept"
  fi

  # Without the data there is nothing left that this key opens.
  if [[ ! -d "$SVC_ROOT" && -f "$KEY_CRED" ]]; then
    rm -f "$KEY_CRED"
    success "the master key systemd kept is deleted too"
  fi

  step "Service user (${SVC_USER})"
  if id "$SVC_USER" &>/dev/null; then
    if [[ -d "$SVC_ROOT" ]]; then
      info "kept — user stays (it owns $SVC_ROOT)"
    elif [[ "$SVC_USER" == "${SUDO_USER:-}" ]]; then
      # Never delete the invoking user's own account — the service may have
      # been installed to run as them (self-profile choice).
      warn "kept — $SVC_USER is the invoking user (refusing to delete)"
    elif [[ $PURGE == 1 ]] || ui_confirm "Remove system user $SVC_USER? [y/N]"; then
      userdel "$SVC_USER"
      success "user removed"
    fi
  else
    success "not present (skipping)"
  fi

  # Purge-only: also erase the saved setup choices and the legacy
  # pre-relocation config tree.
  if [[ $PURGE == 1 ]]; then
    step "Saved choices (${SELECTIONS_DIR})"
    if [[ -d "$SELECTIONS_DIR" ]]; then
      rm -rf "$SELECTIONS_DIR"
      success "erased: $SELECTIONS_DIR"
    else
      success "not present (skipping)"
    fi
    step "Legacy config (~/.config/${BIN_NAME})"
    LEGACY_HOME=""
    command -v getent >/dev/null 2>&1 && LEGACY_HOME="$(getent passwd "${SUDO_USER:-}" 2>/dev/null | cut -d: -f6 || true)"
    local legacy_dir="${LEGACY_HOME:-}/.config/${BIN_NAME}"
    if [[ -n "$LEGACY_HOME" && -d "$legacy_dir" ]]; then
      rm -rf "$legacy_dir"
      success "legacy config erased: $legacy_dir"
    else
      success "not present (skipping)"
    fi
  fi

  if [[ $PURGE == 1 ]]; then
    ui_msgbox "Purge complete. No llm-proxy artifacts remain."
  else
    ui_msgbox "Uninstall complete."
  fi
}

# -----------------------------------------------------------------------------
# PURGE — uninstall + erase everything, with a full-screen warning up front
# -----------------------------------------------------------------------------
purge_flow() {
  # Resolve what's actually installed for the warning listing.
  resolve_unit_settings || true

  local warning="FULL PURGE — this erases ALL llm-proxy artifacts:

  • service:        stop, disable, remove unit file
  • binary:         ${INSTALL_BIN}
  • DATA ROOT:      ${SVC_ROOT}
    (database, settings, provider secrets, master.key, workspaces)
  • service user:   ${SVC_USER}
  • saved choices:  ${SELECTIONS_DIR}
  • legacy config:  ~/.config/${BIN_NAME} (if present)

This is IRREVERSIBLE. Workspaces are agent files — if any work
product lives there, it is gone forever.

Continue only if you are certain."

  # Hard gate 1: explicit warning acceptance.
  if ! ui_confirm "$warning Continue? [y/N]"; then
    warn "purge aborted — nothing was erased"
    return
  fi
  # Hard gate 2: typed PURGE (works in both backends).
  local d=""
  if [[ $UI_BACKEND == ansi ]]; then
    read -r -p "  type PURGE to erase everything: " d
  else
    d="$(ui_input "Type PURGE to erase everything:" "")"
  fi
  if [[ "$d" != "PURGE" ]]; then
    warn "confirmation did not match PURGE — nothing was erased"
    return
  fi

  warn "full purge starting — everything listed above will be erased"
  PURGE=1 uninstall_flow
}

# =============================================================================
# FLOW CONTROL
# =============================================================================
STEP=0
STEP_TITLE=""
step() {
  STEP=$((STEP+1)); STEP_TITLE="$1"
  if [[ $ONE_LINE == 1 ]]; then one_line_step "$1"; return 0; fi
  printf '\n%s▌%s %s%s%s\n' "$ACCENT" "$NC" "$BOLD$TEXT" "$1" "$NC"
}

print_header() {
  printf '\n  %s◖%s◗%s  %sllm-proxy%s %s/ HOST SETUP%s\n\n' "$TEXT" "$ACCENT" "$NC" "$BOLD$TEXT" "$NC" "$DIM" "$NC"
}

# A command that fails where no message was written for it would end the run without a word (set -e).
unexpected_failure() { # $1 = status, $2 = line, $3 = command
  (( BASH_SUBSHELL == 0 )) || return 0 # the command that started the subshell reports it
  # Esc or Cancel in a question makes the question fail; that is an answer, not a fault.
  if [[ "$3" =~ \$\((ui_menu|ui_input|choose_service_user|ask_model_write) ]]; then
    fail "cancelled${STEP_TITLE:+ at \"$STEP_TITLE\"}. Nothing after that was changed."
  fi
  one_line_stop >&2 # nothing is drawn between the two lines that say what failed
  warn "setup.sh line $2 failed (status $1): $3" >&2
  fail "stopped${STEP_TITLE:+ at \"$STEP_TITLE\"}. It is safe to run this again: finished steps are skipped."
}

main() {
  set -E
  trap 'unexpected_failure "$?" "$LINENO" "$BASH_COMMAND"' ERR
  print_header
  check_env

  case "$MODE" in
    install)   install_flow ;;
    uninstall) uninstall_flow ;;
    purge)     purge_flow ;;
    build)     build_step ;;
    service)   service_flow ;;
    access)    access_flow ;;
    key)       key_flow ;;
    *)
      # On a computer that has the service, updating it is what people come back for.
      local -a first=()
      [[ -f "$UNIT_FILE" ]] && first=(update "Update — rebuild and restart, keeping every setting")
      case "$(ui_menu "What would you like to do?" "${first[@]}" \
        install           "Install — build binary + register systemd service" \
        register          "Register systemd only (binary already built)" \
        build             "Build binary only" \
        service           "Service — start / stop / restart / status / logs" \
        access            "Access — model folder: read models, save downloads" \
        key               "Master key — let systemd hold it, or enter your copy" \
        uninstall         "Uninstall — remove service (asks about data)" \
        purge             "Full purge — uninstall + erase EVERYTHING" \
        quit              "Quit")" in
        update)            UPDATE=1; DO_BUILD=1; UNATTENDED=1; INTERACTIVE=0; install_flow ;;
        install)           DO_BUILD=1; install_flow ;;
        register)          install_flow ;;
        build)             build_step ;;
        service)           service_flow ;;
        access)            access_flow ;;
        key)               key_flow ;;
        uninstall)         if ui_confirm "Uninstall the llm-proxy service? [y/N]"; then uninstall_flow; else warn "aborted"; fi ;;
        purge)             purge_flow ;;
        *) exit 0 ;;
      esac
      ;;
  esac
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi

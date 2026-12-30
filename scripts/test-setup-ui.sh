#!/usr/bin/env bash
# Exercise the sourced UI only; never run host provisioning.
set -euo pipefail
cd "$(dirname "$0")/.."
export NO_COLOR=1
source ./setup.sh --yes
UI_BACKEND=ansi
INTERACTIVE=1
header="$(print_header)"
[[ "$header" == *"◖◗"* ]] || { echo 'FAIL: current split-disc brand mark missing'; exit 1; }
[[ "$header" == *"HOST SETUP"* ]] || { echo 'FAIL: setup identity missing'; exit 1; }
# A menu captured by its caller must return only the selected tag.
selected="$(ui_menu 'Actions' install 'Install' quit 'Quit' <<< '')"
[[ "$selected" == install ]] || { echo 'FAIL: menu output polluted'; exit 1; }
selected="$(ui_menu 'Actions' install 'Install' quit 'Quit' <<< $'\033[B\n')"
[[ "$selected" == quit ]] || { echo 'FAIL: keyboard navigation broken'; exit 1; }
[[ "$UI_BRAND" == '' ]] || { echo 'FAIL: piped output has colour'; exit 1; }
# Verify every native widget gets the brand identity, without launching newt.
whiptail() { [[ "$*" == *"--backtitle ◖◗ llm-proxy / HOST SETUP"* ]]; }
UI_BACKEND=whiptail
ui_menu Actions install Install
ui_input Path /tmp
ui_confirm Continue
ui_msgbox Done
ui_textbox /dev/null Logs
dialog() { [[ "$*" == *"--backtitle ◖◗ llm-proxy / HOST SETUP"* ]]; }
UI_BACKEND=dialog
ui_confirm Continue
# What a caller captures is the answer alone: no text of a message box, no codes that clear the screen.
UI_BACKEND=ansi
[[ "$(SUDO_USER='' choose_service_user <<< '' 2>/dev/null)" == llm-proxy ]] || { echo 'FAIL: the service user question returns more than the user'; exit 1; }
[[ "$(ui_msgbox 'Seen' 2>&1 >/dev/null)" == *Seen* ]] || { echo 'FAIL: a message is not shown'; exit 1; }
UI_BACKEND=dialog
dialog() { printf install >&2; } # the widget gives its answer on standard error
clear() { printf 'CLEARED'; }
[[ "$(ui_menu Actions install Install 2>/dev/null)" == install ]] || { echo 'FAIL: dialog menu answer polluted'; exit 1; }
[[ "$(ui_input Path /tmp 2>/dev/null)" == install ]] || { echo 'FAIL: dialog input answer polluted'; exit 1; }
dialog() { printf BOX; }
[[ -z "$(ui_msgbox Done 2>/dev/null)$(ui_textbox /dev/null Logs 2>/dev/null)" ]] || { echo 'FAIL: dialog notices must not reach a caller'; exit 1; }
dialog() { return 1; }
if ui_menu Actions install Install 2>/dev/null; then echo 'FAIL: Cancel in a dialog menu is an answer'; exit 1; fi
if ui_input Path /tmp 2>/dev/null; then echo 'FAIL: Cancel in a dialog question is an answer'; exit 1; fi
ui_msgbox Done 2>/dev/null || { echo 'FAIL: Esc on a notice is a failure'; exit 1; }
unset -f clear
# A question that says [y/N] is answered no by Enter, by closed input and by the button a widget starts on; one that does not is
# answered yes by Enter, and by nothing at all only when somebody is there.
UI_BACKEND=ansi
says() { if ui_confirm "$1" <<< "$2" 2>/dev/null; then echo yes; else echo no; fi; }
[[ "$(says 'Delete? [y/N]' '')" == no ]] || { echo 'FAIL: Enter must not accept a [y/N] question'; exit 1; }
[[ "$(says 'Delete? [y/N]' 'y')$(says 'Delete? [y/N]' 'Yes')$(says 'Delete? [y/N]' 'x')" == yesyesno ]] || { echo 'FAIL: answers to a [y/N] question'; exit 1; }
[[ "$(says 'Start?' '')$(says 'Start?' 'n')$(says 'Start?' 'y')" == yesnoyes ]] || { echo 'FAIL: answers to an ordinary question'; exit 1; }
if ui_confirm 'Start?' < /dev/null 2>/dev/null; then echo 'FAIL: closed input must not count as yes'; exit 1; fi
asked=""; whiptail() { asked="$*"; }; dialog() { asked="$*"; }
for UI_BACKEND in whiptail dialog; do
  ui_confirm 'Delete? [y/N]'
  [[ "$asked" == *"--defaultno"* ]] || { echo "FAIL: $UI_BACKEND starts on Yes for a [y/N] question"; exit 1; }
  ui_confirm 'Start?'
  [[ "$asked" != *"--defaultno"* && "$asked" == *" 8 65"* ]] || { echo "FAIL: $UI_BACKEND ordinary question ($asked)"; exit 1; }
  # A long question gets a box that shows all of it.
  ui_confirm "$(printf 'line\n%.0s' {1..14}; echo 'Continue? [y/N]')"
  [[ "$asked" == *" 21 65"* ]] || { echo "FAIL: $UI_BACKEND cuts a long question off ($asked)"; exit 1; }
done
# --- unattended mode ---------------------------------------------------------
# --unattended implies non-interactive and requires an explicit subcommand.
out="$(bash -c 'source ./setup.sh --install --unattended && printf "%s/%s/%s" "$UNATTENDED" "$INTERACTIVE" "$MODE"')"
[[ "$out" == "1/0/install" ]] || { echo "FAIL: --unattended parsing ($out)"; exit 1; }
if bash -c 'source ./setup.sh --unattended' >/dev/null 2>&1; then
  echo 'FAIL: --unattended without a subcommand should exit'; exit 1
fi
# --yes keeps its old contract: non-interactive, defaults, no unit reuse.
out="$(bash -c 'source ./setup.sh --install --yes && printf "%s/%s/%s" "$UNATTENDED" "$INTERACTIVE" "$MODE"')"
[[ "$out" == "0/0/install" ]] || { echo "FAIL: --yes parsing ($out)"; exit 1; }

# Previous settings come from the installed unit, not today's defaults.
unit="$(mktemp)"
printf 'User=svc\nEnvironment=LLM_PROXY_HOME=/srv/root\nExecStart=/opt/bin/llm-proxy\n' > "$unit"
SVC_USER=llm-proxy; SVC_ROOT=/var/lib/llm-proxy; INSTALL_BIN=/usr/local/bin/llm-proxy
resolve_unit_settings "$unit" || { echo 'FAIL: unit settings not resolved'; exit 1; }
[[ "$SVC_USER" == svc && "$SVC_ROOT" == /srv/root && "$INSTALL_BIN" == /opt/bin/llm-proxy ]] \
  || { echo 'FAIL: unit settings not reused'; exit 1; }
rm -f "$unit"
if resolve_unit_settings /nonexistent >/dev/null 2>&1; then
  echo 'FAIL: missing unit must not resolve'; exit 1
fi

# The unattended summary must name every value that will be applied.
SVC_USER=svc; SVC_ROOT=/tmp/llm-proxy-summary; INSTALL_BIN=/opt/bin/llm-proxy
DO_BUILD=1; START_NOW=0; STEP=0; UI_BACKEND=ansi
summary="$(print_settings 'previous install')"
[[ "$summary" == *"service user:    svc"* ]] || { echo 'FAIL: summary user'; exit 1; }
[[ "$summary" == *"data root:       /tmp/llm-proxy-summary"* ]] || { echo 'FAIL: summary root'; exit 1; }
[[ "$summary" == *"install binary:  /opt/bin/llm-proxy"* ]] || { echo 'FAIL: summary binary'; exit 1; }
[[ "$summary" == *"source binary:   ${PRJ_ROOT}/backend/llm-proxy"* ]] || { echo 'FAIL: summary source binary'; exit 1; }
[[ "$summary" == *"model directory: (none saved"* && "$summary" == *"llama-server:    (none saved"* ]] \
  || { echo 'FAIL: summary must say when nothing is saved'; exit 1; }
[[ "$summary" == *"build binary:    yes"* ]] || { echo 'FAIL: summary build'; exit 1; }
[[ "$summary" == *"start service:   no"* ]] || { echo 'FAIL: summary start'; exit 1; }
DO_BUILD=0
[[ "$(print_settings x)" == *"no (pass --build"* ]] || { echo 'FAIL: summary must hint at --build'; exit 1; }
DO_BUILD=1

# A custom binary path must round-trip: render the unit, then read it back.
SVC_USER=svc; SVC_ROOT=/srv/root; INSTALL_BIN=/opt/bin/llm-proxy
unit="$(mktemp)"
render_unit docs/services/llm-proxy.service > "$unit"
SVC_USER=x; SVC_ROOT=/x; INSTALL_BIN=/x/bin
resolve_unit_settings "$unit"
[[ "$SVC_USER" == svc && "$SVC_ROOT" == /srv/root && "$INSTALL_BIN" == /opt/bin/llm-proxy ]] \
  || { echo "FAIL: rendered unit does not round-trip ($SVC_USER $SVC_ROOT $INSTALL_BIN)"; exit 1; }
rm -f "$unit"

# Saved selections are plain data: read without sourcing, last value wins, and a
# hostile value must never execute.
dir="$(mktemp -d)"; marker="$dir/pwned"
SELECTIONS_DIR="$dir/etc"; SELECTIONS_FILE="$SELECTIONS_DIR/setup.conf"
[[ -z "$(selection MODEL_DIR_PATH)" ]] || { echo 'FAIL: absent selection not empty'; exit 1; }
save_selection MODEL_DIR_PATH "/data/my models"
save_selection START_NOW 0
save_selection MODEL_DIR_PATH "\$(touch $marker)"
[[ "$(selection START_NOW)" == 0 ]] || { echo 'FAIL: selection lost on rewrite'; exit 1; }
[[ "$(selection MODEL_DIR_PATH)" == "\$(touch $marker)" ]] || { echo 'FAIL: selection not replaced'; exit 1; }
[[ "$(grep -c '^MODEL_DIR_PATH=' "$SELECTIONS_FILE")" == 1 ]] || { echo 'FAIL: duplicate key'; exit 1; }
[[ ! -e "$marker" ]] || { echo 'FAIL: saved value was executed'; exit 1; }
# Unattended applies the saved build/start choices; --build still forces a build.
save_selection DO_BUILD 1
DO_BUILD=0; START_NOW=1
file_owner() { echo 0; } # the real check needs root; stub the owner
load_selections || { echo 'FAIL: root-owned selections not loaded'; exit 1; }
[[ $DO_BUILD == 1 && $START_NOW == 0 ]] || { echo 'FAIL: saved build/start not applied'; exit 1; }
# A file the service user could have written must be refused.
file_owner() { echo 1001; }
if (load_selections) >/dev/null 2>&1; then echo 'FAIL: non-root-owned selections accepted'; exit 1; fi
SELECTIONS_FILE="$dir/missing"
if load_selections; then echo 'FAIL: missing selections must not load'; exit 1; fi
rm -rf "$dir"

# --- progress and update -------------------------------------------------------------------------------------
# Without a terminal each stage is one plain line, the command's own output stays in the log, and its status comes back.
log="$(mktemp)"
out="$(progress_run "$log" 'echo noise; echo "@@progress 10 First"; sleep 0.5; echo "@@progress 60 Second"; echo more noise >&2')"
[[ "$out" == $'   10%  First\n   60%  Second' ]] || { echo "FAIL: progress lines ($out)"; exit 1; }
grep -q 'more noise' "$log" || { echo 'FAIL: output not in the log'; exit 1; }
rc=0; progress_run "$log" 'exit 7' >/dev/null || rc=$?
[[ $rc == 7 ]] || { echo "FAIL: status of the command lost ($rc)"; exit 1; }
rm -f "$log"
# The bar moves within a stage and never says it is finished by itself.
(( $(progress_percent 10 0) == 10 && $(progress_percent 10 30) > 20 && $(progress_percent 92 9999) == 99 )) || { echo 'FAIL: progress percent'; exit 1; }
[[ "$(PROGRESS_ACCENT='' PROGRESS_DIM='' PROGRESS_NC='' progress_bar 50)" == '■■■■■■■■■■■■■■･･････････････' ]] || { echo 'FAIL: progress bar'; exit 1; }
# On a terminal the line is redrawn in place. A frame as wide as the window wraps, and then each redraw adds a row, so every frame
# must stay narrower than the window. A finished run leaves a full bar behind; a failed one leaves none.
python3 - <<'PY' || { echo 'FAIL: progress on a terminal'; exit 1; }
import fcntl, os, pty, re, struct, sys, termios
def start(cols, end):
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm"
        os.execvp("bash", ["bash", "-c", '''
            read -r _   # until the window has its size
            source scripts/lib/progress.sh; PROGRESS_ACCENT=$'\\033[33m'; PROGRESS_NC=$'\\033[0m'
            log="$(mktemp)"; trap 'rm -f "$log"' EXIT
            progress_run "$log" "$1"''', "_",
            'echo "@@progress 8 Fetching the interface\'s packages"; sleep 0.7; echo "@@progress 18 Building the interface"; sleep 0.7; ' + end])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, cols, 0, 0))
    os.write(fd, b"\n")
    return pid, fd
def finish(pid, fd):
    data = b""
    while True:
        try: chunk = os.read(fd, 4096)
        except OSError: break
        if not chunk: break
        data += chunk
    text = data.decode().split("\n", 1)[1]  # after the echoed start signal
    return text, os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
bad = []
# All at once: each run is mostly waiting. 0 columns: the terminal does not say.
runs = [(cols, end, status, start(cols, end)) for cols in (24, 40, 63, 100, 0) for end, status in (("true", 0), ("exit 7", 7))]
for cols, end, status, child in runs:
    text, rc = finish(*child)
    frames = [re.sub(r"\x1b\[[?0-9;]*[A-Za-z]", "", f) for f in re.split(r"[\r\n]+", text)]
    checks = {
        "status": rc == status,
        "too wide": max(map(len, frames)) < (cols or 80),
        "stages shown": len([f for f in frames if "%" in f]) >= 4,
        "rows": text.count("\n") == (1 if status == 0 else 0),
        "100%": ("100%" in text) == (status == 0),
        "cursor back": text.rfind("\x1b[?25h") > text.rfind("\x1b[?25l"),
        "wrapping back": text.rfind("\x1b[?7h") > text.rfind("\x1b[?7l"),
    }
    bad += [f"{cols} columns, {end}: {name}" for name, ok in checks.items() if not ok]
print("\n".join(bad))
sys.exit(bool(bad))
PY
# The build script names its stages only when asked.
[[ -z "$(BUILD_PROGRESS=0 progress_mark 5 x)" && "$(BUILD_PROGRESS=1 progress_mark 5 'x y')" == '@@progress 5 x y' ]] || { echo 'FAIL: progress marks'; exit 1; }
# A failed build says why and where the rest is.
out="$( (repair_root_owned() { :; }; build_command() { echo 'echo the reason; exit 3'; }; build_step) 2>&1 || true)"
[[ "$out" == *'the reason'* && "$out" == *'build failed'* ]] || { echo "FAIL: failed build not explained ($out)"; exit 1; }
rm -f "$(sed -n 's/.*the full log is \(\/[^ ]*\).*/\1/p' <<<"$out")"
# "update" is a full build with the last settings and no questions.
out="$(bash -c 'source ./setup.sh update && printf "%s/%s/%s/%s/%s" "$MODE" "$UPDATE" "$DO_BUILD" "$UNATTENDED" "$INTERACTIVE"')"
[[ "$out" == "install/1/1/1/0" ]] || { echo "FAIL: update parsing ($out)"; exit 1; }
# With no service installed it refuses, and never installs one with settings nobody chose.
if out="$(UPDATE=1; UNIT_FILE=/nonexistent/llm-proxy.service; install_flow 2>&1)"; then echo 'FAIL: update without an installed service'; exit 1; fi
[[ "$out" == *"no installed service to update"* ]] || { echo "FAIL: update must say nothing is installed ($out)"; exit 1; }

# --- replacing a running version -----------------------------------------------------------------------------------
# A whole update in a scratch folder, as this user. Every command that would change the host is a stand-in; the service is a
# file: a binary that says "good" starts, one that says "slow death" starts and then dies, any other does not start.
[[ "$(free_mb /nonexistent/folder/deep)" =~ ^[0-9]+$ ]] || { echo 'FAIL: free space of a folder to be'; exit 1; }
run_update() { # $1 = installed binary, $2 = built binary ("" = the build fails), [$3 = 0: the service was not running]
  dir="$(mktemp -d)"
  mkdir -p "$dir/bin" "$dir/backend" "$dir/data" "$dir/docs/services"
  printf '%s' "$1" > "$dir/bin/llm-proxy"
  cp docs/services/llm-proxy.service "$dir/docs/services/"
  printf 'workspaces_dir: workspaces\n' > "$dir/data/settings.yml"
  printf 'User=%s\nEnvironment=LLM_PROXY_HOME=%s/data\nExecStart=%s/bin/llm-proxy\n# the old unit\n' "$(id -un)" "$dir" "$dir" > "$dir/unit"
  [[ "${3:-1}" == 0 ]] || echo 100 > "$dir/pid"
  out="$(
    source ./setup.sh update
    PRJ_ROOT="$dir"; UNIT_FILE="$dir/unit"; MODEL_DROPIN="$dir/unit.d/x.conf"; SELECTIONS_DIR="$dir/etc"; SELECTIONS_FILE="$dir/etc/setup.conf"
    SETTLE_SECONDS=0; SUDO_USER="$(id -un)"; built="$2"; cd "$dir"
    check_env() { :; }
    [[ -z "${on_tty:-}" ]] || on_terminal() { :; }
    helper_installed() { return 1; }
    eval "${more:-}"
    getent() { return 1; }
    journalctl() { echo 'panic: the reason'; }
    build_command() { if [[ -n "$built" ]]; then printf 'printf %%s %q > %q; chmod +x %q' "$built" "$dir/backend/llm-proxy" "$dir/backend/llm-proxy"; else echo 'echo "@@progress 58 Compiling the service"; exit 1'; fi; }
    systemctl() {
      echo "$*" >> "$dir/calls"
      case "$1" in
        is-active) [[ -f "$dir/pid" ]] ;;
        show) [[ ! -f "$dir/pid" ]] || cat "$dir/pid"
              ! grep -q 'slow death' "$dir/bin/llm-proxy" || rm -f "$dir/pid" ;;
        stop) rm -f "$dir/pid" ;;
        restart) rm -f "$dir/pid"
                 grep -qE 'good|slow death' "$dir/bin/llm-proxy" && echo "$RANDOM" > "$dir/pid" ;;
        *) return 0 ;;
      esac
    }
    main 2>&1
  )" && rc=0 || rc=$?
}
expect() { # $1 = what, $2 = status, $3 = binary now installed, $4 = words the output must have
  [[ $rc == "$2" && "$(cat "$dir/bin/llm-proxy")" == "$3" && "$out" == *"$4"* ]] \
    || { echo "FAIL: $1 (status $rc, installed '$(cat "$dir/bin/llm-proxy")')"; echo "$out"; exit 1; }
  [[ "$(ls "$dir/bin")" == llm-proxy ]] || { echo "FAIL: $1 leaves files behind: $(ls "$dir/bin")"; exit 1; }
  rm -f "$(sed -n 's/.*the full log is \(\/[^ ]*\).*/\1/p' <<<"$out")"
}
run_update 'good v1' 'good v2'
expect 'an update' 0 'good v2' 'the service is running and answers'
! grep -q 'the old unit' "$dir/unit" || { echo 'FAIL: the unit was not updated'; exit 1; }
rm -rf "$dir"
# The new version does not start, or dies right after: the one that worked runs again, with its own unit, and the run fails.
for bad in 'broken v2' 'slow death v2'; do
  run_update 'good v1' "$bad"
  expect "going back from '$bad'" 1 'good v1' 'the previous one is running again'
  [[ "$out" == *'panic: the reason'* && -f "$dir/pid" ]] || { echo "FAIL: '$bad': no reason shown, or nothing runs"; exit 1; }
  grep -q 'the old unit' "$dir/unit" || { echo "FAIL: '$bad': the old unit was not put back"; exit 1; }
  rm -rf "$dir"
done
run_update 'broken v1' 'broken v2'
expect 'neither version starts' 1 'broken v1' 'the service is NOT running'
rm -rf "$dir"
# A service that was not running has nothing proven to go back to.
run_update 'unknown v1' 'broken v2' 0
expect 'a first start that fails' 1 'broken v2' 'the service is not running'
rm -rf "$dir"
# A failed build says where it stopped, and touches neither the service nor what is installed.
run_update 'good v1' ''
expect 'a failed build' 1 'good v1' 'build failed at "Compiling the service"'
[[ ! -e "$dir/calls" && "$(cat "$dir/pid")" == 100 ]] || { echo 'FAIL: a failed build touched the service'; exit 1; }
rm -rf "$dir"
# On a terminal a run without questions is one bar, from the build to the running service, and then the closing lines. What is
# worth reading still gets a row of its own: a warning, and the whole story of a version that does not start.
on_tty=1
rows() { sed -e 's/\x1b\[[?0-9;]*[A-Za-z]//g' -e 's/.*\r//' <<<"$out"; } # what stays on the screen
run_update 'good v1' 'good v2'
expect 'an update on a terminal' 0 'good v2' 'Done'
shown="$(rows | sed '1,/HOST SETUP/d' | grep .)"
grep -v '^  ! ' <<<"$shown" | wc -l | grep -qx 3 || { echo "FAIL: more than a bar and the closing lines"; echo "$shown"; exit 1; }
[[ "$shown" == *'100%  Done'*'up to date and running'*'logs: journalctl'* && "$(grep -c '%' <<<"$shown")" == 1 ]] || { echo "FAIL: one bar"; echo "$shown"; exit 1; }
last=0
for at in $(tr '\r' '\n' <<<"$out" | sed -n 's/.* \([0-9]\{1,3\}\)%  .*/\1/p'); do
  (( at >= last )) || { echo "FAIL: the bar went back from $last to $at"; exit 1; }
  last=$at
done
rm -rf "$dir"
run_update 'good v1' 'broken v2'
expect 'going back on a terminal' 1 'good v1' 'the previous one is running again'
[[ "$out" == *'panic: the reason'* && "$out" == *'putting the previous version back'* && "$out" != *'100%'* ]] || { echo 'FAIL: a failure hidden by the bar'; echo "$out"; exit 1; }
rm -rf "$dir"
run_update 'good v1' ''
expect 'a failed build on a terminal' 1 'good v1' 'build failed at "Compiling the service"'
[[ "$out" != *'100%'* ]] || { echo 'FAIL: a failed build shown as done'; exit 1; }
rm -rf "$dir"
# The privileged helper installer talks a lot. None of it lands on the line; when it fails, all of it is shown.
# shellcheck disable=SC2016 # expanded inside the run
helper_rig='HELPER=1; mkdir -p "$dir/scripts"; printf "#!/bin/sh\nexit 0\n" > "$dir/backend/llm-proxy-helper"
  printf "#!/bin/sh\necho helper chatter\necho helper stderr >&2\nexit %s\n" "$helper_status" > "$dir/scripts/install-helper.sh"
  chmod +x "$dir/backend/llm-proxy-helper" "$dir/scripts/install-helper.sh"'
export helper_status=0; more="$helper_rig"
run_update 'good v1' 'good v2'
expect 'an update with the helper' 0 'good v2' 'declare a scan range'
[[ "$out" != *'helper chatter'* && "$out" != *'helper stderr'* && "$(rows | grep -c '%')" == 1 ]] || { echo 'FAIL: the helper broke the line'; echo "$out"; exit 1; }
rm -rf "$dir"
export helper_status=1
run_update 'good v1' 'good v2'
expect 'a helper that fails' 1 'good v2' 'helper install failed'
[[ "$out" == *'helper chatter'* && "$out" == *'helper stderr'* && "$out" != *'100%'* ]] || { echo 'FAIL: the helper failure is hidden'; echo "$out"; exit 1; }
rm -rf "$dir"
# A warning gets its own row, and the line is drawn again under it.
more='getent() { return 1; }; start_service() { warn "look at this"; }'
run_update 'good v1' 'good v2'
expect 'a warning on the line' 0 'good v2' 'look at this'
[[ "$(sed -n '/look at this/,$p' <<<"$out")" == *%*%* ]] || { echo 'FAIL: the line is not drawn again after a warning'; echo "$out"; exit 1; }
rm -rf "$dir"
# An unattended reinstall ends briefly; a first install still says how to sign in.
more='UPDATE=0'
run_update 'good v1' 'good v2'
expect 'a reinstall' 0 'good v2' 'llm-proxy is running'
[[ "$out" == *'auth setup-code'* ]] || { echo 'FAIL: a reinstall does not name the way in'; echo "$out"; exit 1; }
[[ "$out" != *'Install complete'* ]] || { echo 'FAIL: a reinstall repeats the first-time text'; echo "$out"; exit 1; }
rm -rf "$dir"
more='UPDATE=0; UNIT_FILE="$dir/new-unit"; SVC_USER="$(id -un)"; SVC_ROOT="$dir/data"; INSTALL_BIN="$dir/bin/llm-proxy"'
run_update 'good v1' 'good v2'
expect 'a first install' 0 'good v2' 'auth setup-code'
rm -rf "$dir"
on_tty=""
# Away from a terminal (a log, CI) the helper installer says all it has to say.
export helper_status=0; more="$helper_rig"
run_update 'good v1' 'good v2'
expect 'the helper in a log' 0 'good v2' 'helper chatter'
rm -rf "$dir"
more=""
# No room: refused before anything is replaced.
if out="$(free_mb() { echo 1; }; SRC_BIN=setup.sh; INSTALL_BIN=/usr/local/bin/llm-proxy; check_install_space 2>&1)"; then echo 'FAIL: a full disk accepted'; exit 1; fi
[[ "$out" == *'only 1 MB is free'* ]] || { echo "FAIL: a full disk not explained ($out)"; exit 1; }
# A command nobody expected to fail names itself and its step; a question that is cancelled is not reported as a fault.
fault() { bash -c 'source ./setup.sh build; check_env() { :; }; build_step() { step "Testing"; '"$1"'; echo went on; }; main' 2>&1 || true; }
out="$(fault 'ls /nonexistent-folder')"
[[ "$out" == *'ls /nonexistent-folder'* && "$out" == *'stopped at "Testing"'* && "$out" != *'went on'* ]] || { echo "FAIL: a fault without a message ($out)"; exit 1; }
out="$(fault 'ui_input() { return 1; }; local x; x="$(ui_input Path /tmp)"')"
[[ "$out" == *'cancelled at "Testing"'* && "$out" != *'failed (status'* ]] || { echo "FAIL: a cancelled question ($out)"; exit 1; }
# Closing a message with Esc (the widget's status 255) is not a fault either: "Install complete" must not end as a failure.
for widget in whiptail dialog; do
  out="$(fault "$widget() { return 255; }; clear() { :; }; UI_BACKEND=$widget; INTERACTIVE=1; ui_msgbox Done; ui_textbox /dev/null Logs")"
  [[ "$out" == *'went on'* && "$out" != *'stopped at'* ]] || { echo "FAIL: Esc on a $widget message ($out)"; exit 1; }
done
# What a build needs is asked first and all at once.
node_ok() { bash -c 'eval "$(sed -n "/^node_is_supported()/,/^}/p" scripts/build.sh)"; node_is_supported "$1"' _ "$1"; }
for v in 20.19.0 22.12.0 24.1.0 26.0.0; do node_ok "$v" || { echo "FAIL: Node $v refused"; exit 1; }; done
for v in 18.20.1 20.18.9 21.7.0 22.11.0 '' x; do if node_ok "$v"; then echo "FAIL: Node '$v' accepted"; exit 1; fi; done
dir="$(mktemp -d)"
for tool in bash dirname find grep df awk mktemp rm; do ln -s "$(command -v "$tool")" "$dir/$tool"; done
printf '#!/bin/sh\necho 18.0.0\n' > "$dir/node"; printf '#!/bin/sh\n' > "$dir/npm"; chmod +x "$dir/node" "$dir/npm"
if out="$(PATH="$dir" HOME="$dir" BUILD_INLINE=1 bash scripts/build.sh 2>&1)"; then echo 'FAIL: a build without its tools'; exit 1; fi
[[ "$out" == *'not ready for a build'* && "$out" == *'Node.js 18.0.0 is too old'* ]] || { echo "FAIL: missing tools not named ($out)"; exit 1; }
rm -rf "$dir"

# The build runs lint, types and the bundle side by side; any one of them failing fails the build and shows why, and nothing is
# compiled. Run in a scratch copy with stand-ins for npm, node and go.
dir="$(mktemp -d)"; mkdir -p "$dir/scripts" "$dir/frontend/node_modules" "$dir/backend" "$dir/stubs"
cp -R scripts/build.sh scripts/lib "$dir/scripts/"
printf '#!/bin/sh\necho 24.0.0\n' > "$dir/stubs/node"
printf '#!/bin/sh\nexit 0\n' > "$dir/stubs/git"
printf '#!/bin/sh\necho "$*" >> "%s/go-calls"\n: > backend-built\nwhile [ $# -gt 0 ]; do [ "$1" = -o ] && : > "$2"; shift; done\n' "$dir" > "$dir/stubs/go"
printf '#!/bin/sh\n[ "$2" != "$FAILING" ] || { echo "the reason: $2"; exit 1; }\n' > "$dir/stubs/npm"
chmod +x "$dir"/stubs/*
build_with() { PATH="$dir/stubs:$PATH" FAILING="$1" BUILD_INLINE=1 BUILD_SKIP_TAG_FETCH=1 bash "$dir/scripts/build.sh" 2>&1; }
out="$(build_with none)" || { echo "FAIL: a good build ($out)"; exit 1; }
for bad in lint:cached types:cached bundle; do
  rm -f "$dir/go-calls"
  if out="$(build_with "$bad")"; then echo "FAIL: a build passed with $bad failing"; exit 1; fi
  [[ "$out" == *"the reason: $bad"* && ! -e "$dir/go-calls" ]] || { echo "FAIL: $bad failing is not explained, or the build went on ($out)"; exit 1; }
done
rm -rf "$dir"

# --- the master key held by systemd ---------------------------------------------------------------------------------
# The same scratch service; systemd-creds is a stand-in that writes the key in reverse, and "good" is what understands the new place.
KEY_A="$(printf 'a1%.0s' {1..32})"; KEY_B="$(printf 'b2%.0s' {1..32})"
key_hash() { printf "$(printf '%s' "$1" | sed 's/../\\x&/g')" | sha256sum | cut -d' ' -f1; }
new_key_rig() { # $1 = the installed program
  dir="$(mktemp -d)"; mkdir -p "$dir/bin" "$dir/data"; printf '%s' "$1" > "$dir/bin/llm-proxy"
  printf '%s' "$KEY_A" > "$dir/data/master.key"; key_hash "$KEY_A" > "$dir/data/master.key.hash"
  printf 'User=%s\nEnvironment=LLM_PROXY_HOME=%s/data\nExecStart=%s/bin/llm-proxy\n' "$(id -un)" "$dir" "$dir" > "$dir/unit"
}
run_key() { # $1 = what is typed, [$2 = more setup]
  out="$(
    source ./setup.sh key
    UNIT_FILE="$dir/unit"; MODEL_DROPIN="$dir/unit.d/model.conf"; KEY_DROPIN="$dir/unit.d/key.conf"; SELECTIONS_DIR="$dir/etc"; KEY_CRED="$dir/etc/key.cred"
    SETTLE_SECONDS=0; UI_BACKEND=ansi
    check_env() { :; }
    as_service() { "$@"; }
    journalctl() { echo 'the reason'; }
    systemd-creds() {
      case "$1" in
        has-tpm2) return 1 ;;
        encrypt) rev > "${!#}" ;;
        decrypt) rev < "$3" ;;
      esac
    }
    # The service starts when it finds a key where its unit says, and not at all when the test says so.
    systemctl() {
      case "$1" in
        restart) if [[ -f "$KEY_DROPIN" ]]; then [[ -f "$KEY_CRED" && ! -f "$dir/refuse" ]]; else [[ -f "$dir/data/master.key" ]]; fi ;;
        show) [[ "$*" != *MainPID* ]] || echo 7 ;;
        *) return 0 ;;
      esac
    }
    eval "${2:-}"
    main 2>&1 <<< "$1"
  )" && rc=0 || rc=$?
}
key_state() { # what is there: the file, what systemd holds, the drop-in
  printf '%s/%s/%s' "$(cat "$dir/data/master.key" 2>/dev/null || echo none)" "$([[ -f "$dir/etc/key.cred" ]] && rev < "$dir/etc/key.cred" || echo none)" "$([[ -f "$dir/unit.d/key.conf" ]] && echo unit || echo none)"
}
expect_key() { # $1 = what, $2 = status, $3 = state, $4 = words
  [[ $rc == "$2" && "$(key_state)" == "$3" && "$out" == *"$4"* ]] || { echo "FAIL: $1 (status $rc, $(key_state))"; echo "$out"; exit 1; }
}
new_key_rig 'good LLM_MASTER_KEY_FILE'
run_key $'n\n'; expect_key 'saying no' 0 "$KEY_A/none/none" 'nothing changed'
# Moved, but without a word that a copy is kept: the file stays, and the next run finishes it.
run_key $'y\nwrong\n'; expect_key 'moving without a copy' 0 "$KEY_A/$KEY_A/unit" 'the file stays'
grep -qx 'Environment=LLM_MASTER_KEY_FILE=%d/master.key' "$dir/unit.d/key.conf" || { echo 'FAIL: the unit does not say where the key is'; exit 1; }
run_key "${KEY_A: -6}"; expect_key 'finishing the move' 0 "none/$KEY_A/unit" 'only systemd and your copy'
# Back again: down once, Enter.
run_key $'\033[B\n'; expect_key 'back to the folder' 0 "$KEY_A/none/none" 'the service answers'
# The service does not start with it: everything is as before.
touch "$dir/refuse"; run_key $'y\n'; expect_key 'a move that fails' 1 "$KEY_A/none/none" 'everything is as before'; rm "$dir/refuse"
# systemd cannot open what it encrypted: refused before the unit is touched.
run_key $'y\n' 'open_cred() { return 1; }'; expect_key 'an unusable credential' 1 "$KEY_A/none/none" 'could not encrypt the key'
# A new computer: no key anywhere. Only the right copy is taken, and it is never shown.
rm "$dir/data/master.key"
run_key "$KEY_B"; expect_key 'a wrong copy' 1 'none/none/none' 'not the one the saved keys here were made with'
run_key 'abc'; expect_key 'no key at all' 1 'none/none/none' 'not a master key'
run_key "$KEY_A"; expect_key 'the right copy' 0 "$KEY_A/none/none" 'the service answers'
[[ "$out" != *"$KEY_A"* ]] || { echo 'FAIL: the entered key was shown'; exit 1; }
# A file that belongs to other saved keys, and a version that would not find the key, are left alone.
printf '%s' "$KEY_B" > "$dir/data/master.key"; run_key $'y\n'; expect_key 'a key of another store' 1 "$KEY_B/none/none" 'not the key the saved keys were made with'
rm -rf "$dir"; new_key_rig 'good but old'
run_key $'y\n'; expect_key 'an old version' 1 "$KEY_A/none/none" 'Update first'
rm -rf "$dir"
if out="$(bash -c 'source ./setup.sh key --unattended; check_env() { :; }; main' 2>&1)"; then echo 'FAIL: the key moved unattended'; exit 1; fi
[[ "$out" == *'only moved by hand'* ]] || { echo "FAIL: unattended key ($out)"; exit 1; }

# --- saving downloaded models ---------------------------------------------------------------------------------
# The drop-in goes into a root-owned unit folder: one absolute path, quoted, with systemd's % escaped.
[[ "$(render_model_dropin '/data/my models/100%')" == *$'[Service]\nReadWritePaths="-/data/my models/100%%"' ]] \
  || { echo 'FAIL: model folder drop-in'; exit 1; }
for bad in '' / relative/dir '/data/a"b' '/data/a\b' $'/data/a\nExecStart=/bin/sh'; do
  if render_model_dropin "$bad" >/dev/null; then echo "FAIL: drop-in accepted '$bad'"; exit 1; fi
done
# Asking: Enter keeps the last answer, and the first time that is no.
UI_BACKEND=ansi; INTERACTIVE=1
[[ "$(ask_model_write /data '' <<< '')" == read ]] || { echo 'FAIL: write access is not opt-in'; exit 1; }
[[ "$(ask_model_write /data write <<< '')" == write ]] || { echo 'FAIL: write choice not kept'; exit 1; }
# Applying, as this user on a scratch folder; systemctl is stubbed. A read choice takes the write access back.
if command -v setfacl >/dev/null 2>&1; then
  dir="$(mktemp -d)"; me="$(id -un)"; mkdir -p "$dir/unit" "$dir/models/sub"; touch "$dir/models/sub/a.gguf"
  if setfacl -m "u:nobody:r" "$dir/models" 2>/dev/null; then
    MODEL_DROPIN="$dir/unit/llm-proxy.service.d/model-folder.conf"; reloads=0
    systemctl() { [[ "$1" == daemon-reload ]] && reloads=$((reloads + 1)); }
    acl() { getfacl -cp "$1" 2>/dev/null; }
    apply_model_access nobody "$dir/models" write >/dev/null
    grep -qxF "ReadWritePaths=\"-$(realpath "$dir/models")\"" "$MODEL_DROPIN" || { echo 'FAIL: drop-in not written'; exit 1; }
    [[ "$(acl "$dir/models/sub")" == *"user:nobody:rwx"* ]] || { echo 'FAIL: no write access to the folder'; exit 1; }
    [[ "$(acl "$dir/models")" == *"default:user:${me}:rwx"* ]] || { echo 'FAIL: the owner loses access to downloads'; exit 1; }
    [[ "$(acl "$dir/models/sub/a.gguf")" == *"user:nobody:r--"* ]] || { echo 'FAIL: existing models became writable'; exit 1; }
    apply_model_access nobody "$dir/models" read >/dev/null
    [[ ! -e "$(dirname "$MODEL_DROPIN")" && "$reloads" == 2 ]] || { echo 'FAIL: drop-in not removed'; exit 1; }
    [[ "$(acl "$dir/models")" == *"user:nobody:r-x"* && "$(acl "$dir/models")" != *"default:user:nobody"* ]] \
      || { echo 'FAIL: write access not taken back'; exit 1; }
    unset -f systemctl
  fi
  rm -rf "$dir"
fi

# --- admin-page names (tunnel / reverse proxy) --------------------------------------------------------------
# Values are written into a root-owned unit with sed, so only plain names and addresses are accepted, and the list
# is normalized to comma-separated lower case.
[[ "$(clean_exposure_list hosts 'Vertex.NodeHerder.win, llm.example.com')" == 'vertex.nodeherder.win,llm.example.com' ]] \
  || { echo 'FAIL: host list not normalized'; exit 1; }
[[ "$(clean_exposure_list proxies '127.0.0.1 10.0.0.0/8,::1')" == '127.0.0.1,10.0.0.0/8,::1' ]] \
  || { echo 'FAIL: proxy list not normalized'; exit 1; }
[[ -z "$(clean_exposure_list hosts '')" ]] || { echo 'FAIL: blank host list not blank'; exit 1; }
for bad in 'https://llm.example.com' 'a.example.com;rm -rf /' 'x.example.com|y' '$(touch x).example.com' '*.example.com' 'nodot' 'a&b.example.com' '192.168.1.9'; do
  if clean_exposure_list hosts "$bad" >/dev/null 2>&1; then echo "FAIL: host accepted: $bad"; exit 1; fi
done
for bad in 'not-an-address' 'dead' '10.0.0.0/8;x' '127.0.0.1|x' '$(x)'; do
  if clean_exposure_list proxies "$bad" >/dev/null 2>&1; then echo "FAIL: proxy accepted: $bad"; exit 1; fi
done

# The unit keeps both lines commented until names are chosen, then carries them and reads them back.
SVC_USER=svc; SVC_ROOT=/srv/root; INSTALL_BIN=/opt/bin/llm-proxy
ALLOWED_HOSTS=""; TRUSTED_PROXIES=""
unit="$(mktemp)"
render_unit docs/services/llm-proxy.service > "$unit"
grep -q '^#Environment=LLM_PROXY_ALLOWED_HOSTS=' "$unit" || { echo 'FAIL: unset names must stay commented'; exit 1; }
! grep -q '^Environment=LLM_PROXY_ALLOWED_HOSTS=' "$unit" || { echo 'FAIL: unset names written to the unit'; exit 1; }
ALLOWED_HOSTS="vertex.nodeherder.win"; TRUSTED_PROXIES="127.0.0.1"
render_unit docs/services/llm-proxy.service > "$unit"
grep -qx 'Environment=LLM_PROXY_ALLOWED_HOSTS=vertex.nodeherder.win' "$unit" || { echo 'FAIL: allowed host not in the unit'; exit 1; }
grep -qx 'Environment=LLM_PROXY_TRUSTED_PROXIES=127.0.0.1' "$unit" || { echo 'FAIL: trusted proxy not in the unit'; exit 1; }
ALLOWED_HOSTS=""; TRUSTED_PROXIES=""
resolve_unit_settings "$unit"
[[ "$ALLOWED_HOSTS" == vertex.nodeherder.win && "$TRUSTED_PROXIES" == 127.0.0.1 ]] \
  || { echo "FAIL: names do not round-trip ($ALLOWED_HOSTS / $TRUSTED_PROXIES)"; exit 1; }
# A value that is not a plain name must never reach the unit, whatever put it in the variable.
ALLOWED_HOSTS='x.example.com
ExecStartPre=/bin/evil'
if (render_unit docs/services/llm-proxy.service) >/dev/null 2>&1; then echo 'FAIL: hostile name rendered'; exit 1; fi
rm -f "$unit"

# Interactive answers are saved, and an unattended run applies them; a blank answer saved on purpose clears them.
dir="$(mktemp -d)"; SELECTIONS_DIR="$dir/etc"; SELECTIONS_FILE="$SELECTIONS_DIR/setup.conf"; file_owner() { echo 0; }
ALLOWED_HOSTS=""; TRUSTED_PROXIES=""
save_selection ALLOWED_HOSTS "llm.example.com"; save_selection TRUSTED_PROXIES "127.0.0.1"
load_selections || { echo 'FAIL: selections not loaded'; exit 1; }
[[ "$ALLOWED_HOSTS" == llm.example.com && "$TRUSTED_PROXIES" == 127.0.0.1 ]] || { echo 'FAIL: saved names not applied'; exit 1; }
summary="$(print_settings x)"
[[ "$summary" == *"admin names:     llm.example.com"* && "$summary" == *"trusted proxies: 127.0.0.1"* ]] \
  || { echo 'FAIL: summary must name the admin names and proxies'; exit 1; }
save_selection ALLOWED_HOSTS ""; save_selection TRUSTED_PROXIES ""
load_selections
[[ -z "$ALLOWED_HOSTS" && -z "$TRUSTED_PROXIES" ]] || { echo 'FAIL: a saved blank answer must clear the names'; exit 1; }
[[ "$(print_settings x)" == *"admin names:     (none)"* ]] || { echo 'FAIL: summary must say when no name is set'; exit 1; }
ALLOWED_HOSTS="keep.example.com"; rm -f "$SELECTIONS_FILE"; save_selection START_NOW 1
load_selections
[[ "$ALLOWED_HOSTS" == keep.example.com ]] || { echo 'FAIL: names without a saved answer must be left as they were'; exit 1; }
save_selection ALLOWED_HOSTS 'bad;name.example.com'
if (load_selections) >/dev/null 2>&1; then echo 'FAIL: invalid saved name accepted'; exit 1; fi
rm -rf "$dir"

# The interactive question re-asks on a bad answer, saves what it is given, and never loops forever.
dir="$(mktemp -d)"; SELECTIONS_DIR="$dir/etc"; SELECTIONS_FILE="$SELECTIONS_DIR/setup.conf"; UNIT_FILE="$dir/none.service"
queue="$dir/queue"
# A file queue works inside $( ); a blank answer returns the default, as the terminal widget does.
ui_input() { local a; a="$(head -n1 "$queue")"; sed -i 1d "$queue"; [[ -n "$a" ]] || a="$2"; printf '%s' "$a"; }
printf '%s\n' 'https://bad.example.com' 'Vertex.NodeHerder.win' 'nope!' '127.0.0.1' > "$queue"
prompt_exposure >/dev/null 2>&1
[[ "$ALLOWED_HOSTS" == vertex.nodeherder.win && "$TRUSTED_PROXIES" == 127.0.0.1 ]] || { echo 'FAIL: prompt did not retry to a valid answer'; exit 1; }
[[ "$(selection ALLOWED_HOSTS)" == vertex.nodeherder.win && "$(selection TRUSTED_PROXIES)" == 127.0.0.1 ]] || { echo 'FAIL: prompt answers not saved'; exit 1; }
# Blank keeps what was saved (the default); 'none' clears it.
printf '%s\n' '' '' > "$queue"; prompt_exposure >/dev/null 2>&1
[[ "$ALLOWED_HOSTS" == vertex.nodeherder.win && "$TRUSTED_PROXIES" == 127.0.0.1 ]] || { echo 'FAIL: a blank answer must keep the saved names'; exit 1; }
printf '%s\n' 'None' > "$queue"; prompt_exposure >/dev/null 2>&1
[[ -z "$ALLOWED_HOSTS" && -z "$TRUSTED_PROXIES" ]] || { echo 'FAIL: none must clear the names'; exit 1; }
# A new name with no saved proxy gets the loopback defaults, IPv4 and IPv6.
rm -f "$SELECTIONS_FILE"; printf '%s\n' 'llm.example.com' '' > "$queue"; prompt_exposure >/dev/null 2>&1
[[ "$TRUSTED_PROXIES" == '127.0.0.1,::1' ]] || { echo "FAIL: proxy default is not 127.0.0.1,::1 ($TRUSTED_PROXIES)"; exit 1; }
printf '%s\n' 'bad1!' 'bad2!' 'bad3!' > "$queue"; prompt_exposure >/dev/null 2>&1
[[ -z "$ALLOWED_HOSTS" ]] || { echo 'FAIL: three bad answers must leave no name'; exit 1; }
rm -rf "$dir"

printf 'PASS: setup brand, output isolation, colour policy, native widgets, unattended reuse\n'

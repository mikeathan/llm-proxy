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
[[ "$(PROGRESS_ACCENT='' PROGRESS_DIM='' PROGRESS_NC='' progress_bar 50)" == '━━━━━━━━━━━━━━··············' ]] || { echo 'FAIL: progress bar'; exit 1; }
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

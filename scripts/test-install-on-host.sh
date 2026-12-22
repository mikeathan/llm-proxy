#!/usr/bin/env bash
# scripts/test-install-on-host.sh — run the installer for real: as root, with systemd, on a computer that is thrown away.
#
# CI only. It installs the service, updates it, tries an update that does not start, and uninstalls. test-setup-ui.sh covers
# the same paths with stand-ins and runs anywhere; this one shows that the unit, its sandbox and the readiness signal work
# together on a real host. It refuses to run outside CI, or where the service is already installed.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ "${GITHUB_ACTIONS:-}" == true ]] || { echo "refused: this changes the computer it runs on, and is for CI only" >&2; exit 2; }
for path in /etc/systemd/system/llm-proxy.service /var/lib/llm-proxy /usr/local/bin/llm-proxy; do
  ! sudo test -e "$path" || { echo "refused: $path exists; there is an installation here" >&2; exit 2; }
done

BUILT=backend/llm-proxy
INSTALLED=/usr/local/bin/llm-proxy
bad() { echo "FAIL: $1" >&2; sudo journalctl -u llm-proxy.service -n 40 --no-pager >&2 || true; exit 1; }
build() { (cd backend && go build -ldflags "-X main.Version=$1" -o llm-proxy .); }
main_pid() { systemctl show -p MainPID --value llm-proxy.service; }
answers() { # the service runs, and gives its page to a caller on this computer
  systemctl is-active --quiet llm-proxy.service || bad "$1: the service is not running"
  curl --silent --fail --max-time 5 --output /dev/null http://127.0.0.1:4001/admin/ || bad "$1: the admin page does not answer"
}

echo "== install"
build v0.0.1-test
sudo ./setup.sh --install --yes || bad 'install'
answers 'install'
first="$(main_pid)"

echo "== update to a version that works"
build v0.0.2-test
sudo ./setup.sh --install --unattended || bad 'update'
answers 'update'
[[ "$(main_pid)" != "$first" ]] || bad 'update: the old process still runs'
cmp -s "$BUILT" "$INSTALLED" || bad 'update: the new version is not the one installed'
working="$(sha256sum < "$INSTALLED")"

echo "== update to a version that does not start"
printf '#!/bin/sh\necho "cannot start" >&2\nexit 1\n' > "$BUILT"
if out="$(sudo ./setup.sh --install --unattended 2>&1)"; then echo "$out"; bad 'a version that does not start was accepted'; fi
echo "$out"
[[ "$out" == *'the previous one is running again'* && "$out" == *'cannot start'* ]] || bad 'going back: not explained'
[[ "$(sha256sum < "$INSTALLED")" == "$working" ]] || bad 'going back: the working version is not back'
answers 'going back'

echo "== uninstall"
sudo ./setup.sh --uninstall --unattended || bad 'uninstall'
[[ ! -e /etc/systemd/system/llm-proxy.service ]] || bad 'uninstall: the unit is still there'
sudo test -d /var/lib/llm-proxy || bad 'uninstall: the data was deleted'
echo 'PASS: install, update, going back and uninstall on a real host'

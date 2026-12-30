# systemd Service Setup

> **Automated:** `sudo ./setup.sh` opens a `dialog`/`whiptail` TUI (classic
> setup-screen panels; plain-ANSI fallback) with install / register-only /
> build-only / uninstall / **full purge** options, and is idempotent —
> safe to re-run; it skips what's already done.

The setup UI follows the admin UI's retro style: warm cream text, persimmon
accent, the split-disc brand mark, and terminal equivalents of the action
icons. ANSI terminals with truecolour support use the web palette; dialog and
whiptail approximate it using their sixteen colour slots. No icon font is
required. `NO_COLOR` disables the custom palette.

Checks of the installer (no root privileges or service changes):
`bash scripts/test-setup-ui.sh`. CI runs them too, and also installs, updates, breaks an update and uninstalls for real on
a virtual machine that is thrown away (`scripts/test-install-on-host.sh`, which refuses to run anywhere else).

## Subcommands

| Command | Purpose |
|---|---|
| `update` | Rebuild, install and restart with the previous settings; asks nothing |
| `install` | Build binary + register systemd service (full flow) |
| `register` | Register systemd only (binary already built) |
| `build` | Build the binary only (delegates to `scripts/build.sh`) |
| `service` | Service control: start / stop / restart / status / logs / follow |
| `access` | Grant the service user read access to external paths (ACLs; opt-in) |
| `key` | Master key: let systemd hold it, put it back, or enter your copy |
| `uninstall` | Remove service + binary (asks about data; data kept by default) |
| `purge` | Full purge — typed `PURGE` confirmation behind a full-screen warning |

Unattended flags (skip the TUI): `--install` `--uninstall` `--build` `--force`
`--yes` `--unattended`.

`--unattended` never prompts and needs an explicit subcommand. Run the setup
interactively once and pick what you want; every later `--unattended` run replays
those choices instead of showing screens. It reads the service user, data root and
binary path from the installed unit (`/etc/systemd/system/llm-proxy.service`) and
the remaining choices (build, start when done, model directory, llama-server path)
from `/etc/llm-proxy/setup.conf`. It prints the resolved configuration, re-applies
the saved ACL grants, and applies the install:

```bash
sudo ./setup.sh update                     # rebuild, install and restart with the previous settings
sudo ./setup.sh --install --unattended     # register the service (previous settings)
sudo ./setup.sh --install --build --unattended  # rebuild first, then register
sudo ./setup.sh --uninstall --unattended   # keeps data, binary and service user
sudo ./setup.sh access --unattended        # re-apply saved model/binary grants
```

`update` is what the menu offers first on a computer that has the service. On a terminal, an install that asks nothing
(`update`, `--unattended`, `--yes`) is one progress line from the build to the running service, followed by the closing message; only warnings and
errors get rows of their own. To see every step and the settings it applied, send the output through `cat`: without a terminal (CI, a redirected
run) each build stage and each step is listed, as it is in an install with questions. The build's full output is kept in a log only when it
fails, and the message names the file.

**What an update can and cannot break.** What the build needs (Go, Node 20.19 or 22.12 and newer, free space) is checked first. Until the
new version is ready to be put in place, a failure changes neither the installed binary nor the running service. The service then restarts,
and the installer waits until it says that it answers. If it does not, or it stops within a few seconds, the last lines of its log are
shown, the previous binary and unit are put back and started, and the command ends with an error. That needs a service that was running
before. Settings and data are not rolled back: the previous version runs on the data as the new one left it.

`--build` on the command line forces a rebuild even if the saved choice was not to
build. On a host with no unit file or no saved choices the defaults apply and the
summary says so. `--yes` is unchanged: it accepts prompts with defaults and does
not reuse the installed unit or the saved choices. `--unattended` refuses the `service` menu (use `systemctl`) and never
bypasses the typed `PURGE` confirmation.

## Service user profile (install)

The installer asks **who runs the service**, with an explanatory screen:

- **Dedicated account** (default, `llm-proxy`) — a locked system account that
  owns nothing but the data root. Strongest containment: a compromised proxy
  cannot read your home directory unless you grant specific paths. Because it
  cannot read outside, the installer then offers **External model & runtime
  paths** — model dir + llama-server binary — and applies read-only ACLs
  (`setfacl -R -m u:<user>:rX <path>`, traverse-only on parents up to `/`),
  so your home stays private (traverse, no listing). Answers are saved in
  `/etc/llm-proxy/setup.conf` (root-owned, 0600, plain `KEY=value` lines that are
  read, never executed) to prefill future runs and to replay under `--unattended`; also available
  standalone as `./setup.sh access`.
  - **Saving downloaded models** (Models → Find models) is a separate question, answered no by default. Yes gives the service write access to
    the folder's directories (it cannot change the model files already there, but such access also allows deleting or renaming them), keeps your own account's access to what it saves, and adds the drop-in
    `llm-proxy.service.d/model-folder.conf` with one `ReadWritePaths`. The service must restart once. The answer is saved and replayed by
    `--unattended`; answering no later, or uninstalling, removes the drop-in. A service that runs as you needs this too: the unit, not the
    folder's permissions, is what stops it.
- **Your own account** (the invoking user) — zero grants ever needed; model
  dirs and binaries anywhere in your home just work. The trade-off, spelled
  out on the installer screen: the proxy and every agent session it spawns run
  with your full identity and can read everything you can (SSH keys,
  credentials, dev tree). Choose only on a personal, single-user machine.
- **Custom username** — another name; a locked system account is created
  (same flow as the dedicated profile, including the access-grant step).

**Admin pages behind a tunnel or reverse proxy.** The interactive install then asks for the public **name** the admin pages
are served under (such as `llm.example.com`) and the proxy's **address** (`127.0.0.1,::1` when it runs on this machine; a tunnel that connects to `localhost` may use either). Blank
means this machine's address only. The answers are written into the unit as `LLM_PROXY_ALLOWED_HOSTS` and
`LLM_PROXY_TRUSTED_PROXIES`, which the service merges into `settings.yml` at each start (add-only), and are saved in
`/etc/llm-proxy/setup.conf` so every `--unattended` install keeps them. A later interactive run prefills the saved
answers; answering `none` clears them from the unit (a name already in `settings.yml` stays, as the service never removes
one). Only plain names and addresses are accepted, because the values are written into a root-owned file.

Uninstall refuses to `userdel` the invoking user's account (self-profile
installs) and keeps the user whenever it still owns the data root.

## Running directly (dev, no systemd)

`./launch.sh` runs the binary in the foreground for development:

- Builds first if `backend/llm-proxy` is missing (via `scripts/build.sh`); warns if the embedded frontend assets (`backend/frontend_dist`) were never compiled.
- State root resolution, most specific wins:
  1. anything you export before calling — `LLM_PROXY_HOME=~/dev-state ./launch.sh`
  2. `.launch.env` in the repo root (generated/refreshed by `setup.sh` on every install; gitignored) — mirrors the installed service's data root, so dev and service agree on paths by default
  3. the app's implicit fallback, `~/.config/llm-proxy`
- Extra args pass straight through: `./launch.sh --data /tmp/other`.

Note: dev runs against the *default* home layout use a separate state world
from the service. `.launch.env` (pointing at the service's data root) is what
keeps them aligned; export your own `LLM_PROXY_HOME` to isolate dev runs.

## Manual reference

Subcommands and flags above are what the TUI automates; the manual steps
remain here as reference.

The unit lives at `docs/services/llm-proxy.service` and is hardened for a
dedicated unprivileged deployment: the service runs as `llm-proxy` with its
single root at `/var/lib/llm-proxy` (the app resolves one root via
`LLM_PROXY_HOME` — config, DB, logs, and workspaces all live under it).
`ProtectHome=read-only` + `ProtectSystem=strict` keep every other path
read-only; `ReadWritePaths` grants exactly one writable location.

## 1. Create the service account and root

```bash
sudo useradd --system --home-dir /var/lib/llm-proxy --shell /usr/sbin/nologin llm-proxy
sudo install -d -o llm-proxy -g llm-proxy -m 0700 /var/lib/llm-proxy
```

## 2. Install the binary and unit

```bash
sudo cp backend/llm-proxy /usr/local/bin/llm-proxy
sudo cp docs/services/llm-proxy.service /etc/systemd/system/llm-proxy.service
```

## 3. Point workspaces inside the writable root

In `/var/lib/llm-proxy/settings.yml` set:

```yaml
workspaces_dir: workspaces   # relative → resolves to /var/lib/llm-proxy/workspaces
```

Without this, the default workspace location falls back to `$HOME` (see
`backend/internal/platform/storage/manager.go`), which is read-only under
`ProtectHome` and will fail on first agent run.

## 4. Migrate existing state (single-root layout)

From a previous `~/.config/llm-proxy` deployment, as root:

```bash
cp -a /home/<olduser>/.config/llm-proxy/. /var/lib/llm-proxy/
chown -R llm-proxy:llm-proxy /var/lib/llm-proxy
```

## 5. Enable and start

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now llm-proxy.service
journalctl -u llm-proxy.service -f
```

## Notes

- `Restart=on-failure` + `StartLimitBurst=5` prevent infinite crash loops; a
  persistent failure stops the unit after 5 attempts within 5 minutes.
- **Watchdog** (`Type=notify`, `WatchdogSec=60`): the service tells systemd READY once it serves, then pings every
  20 s while its database answers and a page is served through its own router (in process; `internal/platform/sdnotify`,
  `internal/boot/watchdog.go`). A process that runs but stops answering misses its pings and is killed with SIGABRT
  after 60 s, which prints every goroutine's stack to the journal (`journalctl -u llm-proxy`, look for
  `Watchdog timeout`), then restarted like a crash. It uses only systemd's local socket; no route is added. After
  updating, re-run the installer or copy the unit and run `sudo systemctl daemon-reload` for it to take effect: a binary
  under the old unit just runs without a watchdog. Run directly (no systemd), nothing changes.
- `MemoryDenyWriteExecute=true` is safe for the Go binary; remove it only if a
  future embedded runtime needs executable-mapping memory. It also binds every
  program the service starts, so a tool that builds code in memory (nuclei did)
  cannot run as a guarded program; see ADR-0029.
- **Unix sockets are refused to every program the service starts** (agent shells, one-shot commands, nmap, nmcli) by a seccomp filter in the sandbox runner (SPEC-006 §II.7.6), because the Landlock file jail does not control a connection to a path-based socket. `nmcli` (the Wi-Fi look) is allowed them in code. Programs that make a Unix socket themselves (tmux, an ssh ControlMaster, Playwright or Chromium, Python 3.14's default multiprocessing, a Docker or D-Bus client, `.local` name lookups through avahi) get "permission denied". If something you need breaks, set `sandboxing.unix_sockets: true` on the Security page or in `/var/lib/llm-proxy/settings.yml`, then `sudo systemctl restart llm-proxy`. Before deploying a change to the sandbox, run `sudo scripts/check-sandbox-under-unit.sh` on the server: it runs a small probe as the service user under the installed unit's own hardening (read from the unit, so drift is tested) and prints whether the filter installs and what it refuses; `--print` shows the `systemd-run` command only. After deploying, check that an agent terminal command and a network scan (or a deep check) still run: the filter has been run on arm64 only, and a mistake on another architecture would stop every program the service starts.
- `SupplementaryGroups=utmp` lets the service read the system's record of failed logins (`/var/log/btmp`, group `utmp`) for the
  Network module's "Failed logins, this computer" watch (ADR-0030). Under `ProtectSystem=strict` it is read access to `btmp`,
  `wtmp` and `utmp` and nothing else (not `auth.log`). `setup.sh` leaves the line out on a host with no `utmp` group, where the
  unit would otherwise fail to start (`216/GROUP`). On an installed unit without it, add a drop-in
  (`systemctl edit llm-proxy` with `[Service]` and `SupplementaryGroups=utmp`) and restart; until then the module's Modules-tab
  line says the group is missing. Check it with: `sudo systemd-run --pipe --wait -p User=llm-proxy -p SupplementaryGroups=utmp
  -p ProtectSystem=strict -p NoNewPrivileges=yes -p PrivateTmp=yes -p CapabilityBoundingSet= -- sh -c 'head -c 384 /var/log/btmp | wc -c'`.
- `SystemCallFilter=@system-service` additionally lists the three Landlock
  syscalls — `landlock_create_ruleset`, `landlock_add_rule`,
  `landlock_restrict_self`. The agent OS-sandboxing layer probes Landlock at
  boot and jails every agent child with it, and not every systemd release
  includes those calls in `@system-service`. systemd's default action on a
  non-allowlisted syscall is to **kill** the process (it does not return an
  error), so a missing entry crash-loops the unit at startup:
  `Main process exited, code=dumped, status=31/SYS` (`SIGSYS`) right after
  `Host Shell Manager initialized successfully`. Check what your systemd allows
  with `systemd-analyze syscall-filter @system-service | grep landlock`; if it
  prints nothing, the explicit entries are what keep the service alive. Listing
  syscalls already present in the group is harmless.
- **Where it listens (new installs, since 0.20.0):** the settings file a new install starts with binds `127.0.0.1:4001`,
  this machine only. An install that already has a `settings.yml` keeps its bind, and a factory reset keeps it too. To
  reach the UI from another computer, use an SSH tunnel (`ssh -L 4001:127.0.0.1:4001 user@host`), a TLS front end (see
  *Encrypted access* below), or set `server.bind` (for example `0.0.0.0:4001`) in `settings.yml` and restart.
- After the first start, set the passphrase: `sudo llm-proxy auth setup-code`, then enter the code with a passphrase on
  `/admin/setup`. Until you do, the admin interface is locked: every page is the setup page, and the admin API refuses every request. *Settings → Safety →
  Sign-in & access → Exposure* shows where the server listens and what protects it.
- The service listens on an unprivileged port (:4001 default), so it needs no
  capabilities (`CapabilityBoundingSet=` is empty by design).
- Check effective hardening any time with:
  `systemd-analyze security llm-proxy.service`

## Privileged helper (optional, Linux, off by default)

Some network checks (UDP scans, OS detection) need a raw-packet capability the service deliberately does not have. The privileged helper is a
separate, short-lived process that runs a fixed list of those actions for the service and nothing else (ADR-0034, Constitution I.11). It is
three gates, all off until you turn them on: you install its units (root), you turn each action on (needs your passphrase), and the install
writes a root-owned list of the actions it allows, which the service cannot change. The helper answers only the
service's main process: another process of the same account, such as the assistant's terminal, is refused. `kernel.yama.ptrace_scope` must not
be 0; install and helper both refuse while it is.

**1. Install: your usual command plus one word, once.**
```bash
sudo ./setup.sh --install --build --unattended --helper
```
Every class (net and radio) is installed, so all five actions (`scan_udp`, `os_detect`, `capture_host`, `radio_probe`, `radio_listen`) are present, and each stays off until you turn it on with your passphrase (step 2). The helper scans
only the ranges you declared in the Network settings (Network, Settings, "What may be scanned"): the service holds every call to them, a change
there applies at once, and while none is declared nothing can be scanned. An install made before 2026-12-25 may still list `capture_window`: it was removed (ADR-0190) and the helper ignores it. `--helper` is remembered: later `--install --build --unattended` runs
keep the helper and refresh its binary.
`sudo ./setup.sh --install --unattended --no-helper` removes only the helper; `--uninstall` removes it with the service. Every build also compiles
`backend/llm-proxy-helper`; building installs nothing. Without `setup.sh`: `sudo scripts/install-helper.sh net --install --bin backend/llm-proxy-helper --group llm-proxy` (`--actions` defaults to all of the class's actions).

**Radio class (Wi-Fi listening, Constitution I.16).** `--helper` installs it with the net class; `--helper=net` or `--helper=radio` installs one. Its own unit and socket (`/run/llm-proxy-helper-radio.sock`) carry `radio_probe` and `radio_listen`; it needs `iw` and `ip`. The unit holds `CAP_NET_ADMIN` and `CAP_NET_RAW`, listens only through a USB adapter that carries neither the default route nor an SSH session, sends no frame, and puts the adapter back in managed mode after every window. Installing it switches nothing on: each action stays off until you switch it on with your passphrase, and capture must not be switched on before you have taken advice on the law where you live (ADR-0053). Without `setup.sh`: `sudo scripts/install-helper.sh radio --install --bin backend/llm-proxy-helper --group llm-proxy`. **Not yet run on a real host:** the jailed `ip` and `iw`, the capability set and the unit's system-call filter are checked by tests with fakes only.

**Try it first** on any Linux host with systemd and nmap, before the real install (installs throw-away units for a test service, removes them
afterwards; aim it at one device of yours):
```bash
sudo scripts/check-helper-under-unit.sh --bin backend/llm-proxy-helper --target 192.168.50.10
```
Expect `A` ok with nmap's report, `B` and `C` refused `scope`, `D` refused `disabled`, `E` (a child of the main process) refused `caller`.

**2. Turn an action on.** Open the admin interface, Network, Settings, **Privileged helper**. The card says where the helper stands (not
installed, not ready and why, or ready), shows the ranges it will scan (the ones declared above it), and has one switch per action. Turning one on asks for your passphrase. The card
never installs the helper: a root command does, on purpose, so a compromised service cannot.

To run a scan there is no button yet. In the signed-in admin page, open the browser console and paste (the passphrase prompt appears; step-up lasts 5 minutes):
```js
const r = await fetch('/admin/api/helper/scan_udp',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({target:'192.168.50.10',ports:[53,161]})});
const j = await r.json(); console.log(r.status, j.data ? atob(j.data) : j)
```
If it answers 403 `reauth_required`, confirm your passphrase first:
`await fetch('/admin/api/auth/reauth',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({passphrase:prompt('passphrase')})}).then(r=>r.json())`.

**3. Check the assistant's terminal is refused:** ask the assistant to run
`python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.connect('/run/llm-proxy-helper-net.sock')"`: expect a permission error and no connection.
The helper's log: `sudo journalctl -u 'llm-proxy-helper-net@*' --since -15min`.
The radio class has its own socket, `/run/llm-proxy-helper-radio.sock`: check it the same way.

## macOS (launchd daemon, dedicated user)

The Linux service model (dedicated unprivileged user owning only the data root)
applies to macOS production via a launchd daemon — this is the PRIMARY macOS
containment. Agent commands also run in the macOS sandbox, which needs no setup
(ADR-0186); the dedicated user adds that they own nothing else on the computer.

```bash
# 1. Dedicated user + data root (no login, owns nothing outside the root)
sudo dscl . -create /Users/llm-proxy
sudo dscl . -create /Users/llm-proxy UserShell /usr/bin/false
sudo dscl . -create /Users/llm-proxy UniqueID 410
sudo mkdir -p /var/lib/llm-proxy/logs
sudo chown -R llm-proxy:staff /var/lib/llm-proxy
sudo chmod 700 /var/lib/llm-proxy

# 2. Install the binary + plist (template: docs/services/llm-proxy.launchd.plist)
sudo cp backend/llm-proxy /usr/local/bin/llm-proxy
sudo cp docs/services/llm-proxy.launchd.plist /Library/LaunchDaemons/llm-proxy.plist
# (edit UserName / LLM_PROXY_HOME in the plist if you customized them)

# 3. Start
sudo launchctl bootstrap system /Library/LaunchDaemons/llm-proxy.plist
tail -f /var/lib/llm-proxy/logs/daemon.err.log
```

Credentials are already at rest as encrypted `secrets.json` under the data root
(Constitution III.6) — no Keychain dependency. Workspaces live under the root
(`workspaces_dir: workspaces`), owned by the service user, so agent children
cannot read the operator's home by construction.

**Keep a copy of `master.key` away from this computer.** Without it the saved keys cannot be opened, and a backup leaves both
out. If `secrets.json` and `master.key` do not belong together, the service starts, changes nothing, and Settings → Security →
Saved keys says how to go on (ADR-0165).

**Where the master key is.**

| How it runs | Where the key is |
|---|---|
| Installed with systemd | `master.key` in the data folder, until you run `sudo ./setup.sh key`; then encrypted in `/etc/llm-proxy/master.key.cred`, opened by systemd at each start |
| `launch.sh`, macOS, a container | `master.key` in the data folder (`LLM_PROXY_HOME`, else `~/.config/llm-proxy`), readable by that account only |
| Any of these, by your choice | the file `LLM_MASTER_KEY_FILE` names, or the value of `LLM_MASTER_KEY`, which comes first |

`sudo ./setup.sh key` (systemd 250 or newer) keeps the same key, so everything saved still opens. It restarts the service, shows the key,
and deletes the file only after you type the end of your copy. Updates keep the choice. On another computer, or after installing the
system again, copy the data folder and enter your copy with the same command. `launch.sh` on the service's own data folder no longer
finds a key after the move. The reasons and the limits are in ADR-0166.

## Linux service — resource limits (cgroup v2)

`docs/services/llm-proxy.service` now sets `MemoryMax=8G` / `MemoryHigh=6G` and
`TasksMax=512` (agent-os-sandboxing plan Phase 3): the whole service scope —
backend plus every agent-spawned shell/toolchain child — is bounded by real
cgroup v2 limits; `TasksMax` caps fork-bombs per service without the per-uid
blast radius of `RLIMIT_NPROC`. Re-verify with `systemd-analyze security` and
the Phase-3 acceptance (`node -e`, `go build`, `npm install` under the limits).

## Encrypted access (a TLS front end)

The server speaks plain HTTP, so on a network the passphrase and the session cookie travel in clear. Put a TLS front end
in front of it (Caddy, nginx, or Tailscale) and tell the server which proxy to believe. Two settings in `settings.yml`
(read on every request, no restart). **Settings → Safety → Sign-in & access → Exposure → HTTPS setup help** opens a side guide (one numbered checklist, no picture) for Caddy, Tailscale Serve and nginx: it adds the name ("Allow name") and, on a page opened through a proxy (this machine, or a private
address such as another computer or a Docker network; the latter asks you to confirm the address) that sends
`X-Forwarded-Proto: https`, trusts that one address ("Trust this proxy"), each after the passphrase is asked again
(ADR-0134). It covers Caddy and Cloudflare Tunnel + Access (each also in Docker), Tailscale Serve and nginx. It does not
install or run the proxy, and a public address or a range is still written by hand:

```yaml
server:
  allowed_hosts: [llm.example.com]   # the name the browser uses; any other Host gets 421
  trusted_proxies: [127.0.0.1, "::1"]  # the address the proxy connects from: an address or a range such as 10.0.0.0/24
```

- The proxy must send `X-Forwarded-Proto: https`. The server believes that header **only** from an address in
  `trusted_proxies`; from any other address it is ignored, because anyone can send it. With it believed, the session
  cookie is marked `Secure` and the status reports an encrypted connection. A proxy on another machine means
  listing that machine's address, so bind the server to a network interface only that proxy can reach.
- Check the header really arrives: request `/admin/api/auth/status` through the proxy and read `"encrypted":true`; the "not encrypted"
  sentence in the setup banner disappears when it is. Do not assume a given proxy sends it.
- Caddy: `llm.example.com { reverse_proxy 127.0.0.1:4001 }` (Caddy sets the header). nginx: add
  `proxy_set_header X-Forwarded-Proto $scheme;`, `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`, `proxy_set_header Host $host;` and `proxy_buffering off;` (the live
  event stream is long-lived and must not be buffered), and `proxy_read_timeout 1h;`.
- `X-Forwarded-For` is followed too (since 0.21.0), only from a listed proxy: the sign-in log and the per-address lockout
  use the browser's own address. The list is read from the right and the first address that is not itself a listed proxy
  is the client, so a value a client writes on its own is never believed. The proxy must append to the header (Caddy and
  nginx's `$proxy_add_x_forwarded_for` do); one that does not sends the proxy's address as the client.

# Reaching the running service from an agent session on the server

Non-normative operator guide. When an agent session runs on the machine that hosts the service (the owner's `vertex` box), it can read the
live service, its journal and the MCP servers it is configured with. Check this page and the environment **before** telling the owner that
the live service cannot be reached; the owner should not have to repeat it.

## What is there (verified 2026-12-20)

| Thing | How |
|---|---|
| The service | systemd unit `llm-proxy.service`, binary `/usr/local/bin/llm-proxy`, listens on `0.0.0.0:4001`. `/usr/local/bin/llm-proxy --version` prints version and commit (compare with `git log -1` to know whether a fix is deployed). |
| The journal | `journalctl -u llm-proxy.service --no-pager -n 400` is readable by the owner's user, no sudo. `--since "15:12"` for one run of the process. Filter with `grep`; the service does **not** log admin requests, so a failing Test button leaves no line. |
| The admin API | Needs a sign-in. An agent session has the admin token in the environment as `LLM_PROXY_TOKEN` (check with `env \| grep -c '^LLM_PROXY_TOKEN='`; never print the value). Send it without putting it on the command line, which any program on the machine can read, the service's own agents included (bash and zsh): `curl -s -H @<(printf 'Authorization: Bearer %s' "$LLM_PROXY_TOKEN") http://localhost:4001/admin/api/version`. |
| Logs by API | `GET /admin/api/app-logs/tail`, `GET /admin/api/app-logs`, `GET /admin/api/logs` (`backend/internal/app/routes.go`). |
| MCP servers | `GET /admin/api/mcp/servers`: status, trust, tool names and saved reads. Nodeherder (`http://192.168.50.241/api/mcp`) answers `400` to a bare request: its sign-in is stored sealed, so test it through the service, not with `curl`. |
| Other reads | `GET /admin/api/recordings` and `/recordings/content/<id>` for a run's model input (`.agents/skills/testing-guide/SKILL.md`); `scripts/verify-deployment.py` with `--base http://localhost:4001` (GET only). |

## What an agent session cannot do

- **Step-up routes** (saving a panel or a saved read, the MCP **Test** button `POST /admin/api/mcp/test`, secrets) answer
  `403 "this action needs the passphrase; do it in the interface"` to the token. Do not look for a way around it: ask the owner to press the
  button and read back the message, or read the journal.
- **Writes of any kind** with the token: GET only unless the owner asks. Do not read `secrets.json` or `.env.production` to find a credential.
- **Replacing the running binary** (`/usr/local/bin/llm-proxy`, then `sudo systemctl restart llm-proxy`) is the owner's step: offer it, do not do it.

## Order to try

1. `env | grep -c '^LLM_PROXY_TOKEN='` and this page, then `journalctl -u llm-proxy.service` for the time of the failure.
2. `GET /admin/api/mcp/servers` for the server's state; `app-logs/tail` for the service's own log.
3. Only then ask the owner for the exact message the UI showed.

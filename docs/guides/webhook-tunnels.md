# Receiving Telegram messages through a tunnel

Telegram delivers messages by calling an **https** address on the public internet. A server on your home network has no such
address, and `http://` or a LAN address is refused. A tunnel gives it one without opening a port on your router. This app
supports two; it **guides and checks** them (Settings → Communication → the connector's webhook panel) and does not run them.

| | Cloudflare Tunnel | Tailscale Funnel |
|---|---|---|
| Needs | a domain on Cloudflare (free plan is fine) | a Tailscale account; no domain |
| Address | your own, e.g. `bot.example.com` | `<device>.<tailnet>.ts.net` |
| Stays the same after a restart | yes (named tunnel) | yes |

Pick Tailscale Funnel if you have no domain; pick Cloudflare if you do.

## What may be exposed

Expose **only** `/api/v1/webhooks/`. The admin pages and `/v1/` must not be reachable through a tunnel. Two things keep them
closed: the tunnel's path rule below, and this app's host allow-list (`server.allowed_hosts`), which answers `421` for a host it does not
list. **Do not add the tunnel's host name to `server.allowed_hosts`.**

**Do not rewrite the Host header** (cloudflared's `httpHostHeader` / `originRequest` setting, or a proxy in front of it that sets
`Host` to `localhost` or an IP). The host allow-list reads that header, and an address it takes for local is let through to the admin
sign-in page. The path rule still stops it first, which is why both are kept. After setting up, check that the admin pages are closed from
outside: `curl -sI https://<your-address>/admin/` must answer **404** (the path rule) or **421** (the host rule), never `200`.

The webhook itself needs the connector's webhook secret (Telegram sends it with every call); a call without it is refused.

## Cloudflare Tunnel

1. `cloudflared tunnel login`, then `cloudflared tunnel create my-tunnel`.
2. `cloudflared tunnel route dns my-tunnel bot.example.com`.
3. In `~/.cloudflared/config.yml` (replace the port with the one this app listens on, `4001` by default):

   ```yaml
   tunnel: my-tunnel
   ingress:
     - hostname: bot.example.com
       path: ^/api/v1/webhooks/
       service: http://localhost:4001
     - service: http_status:404
   ```

   The last line is required: it answers `404` to everything else.
4. `sudo cloudflared service install` so it starts at boot.
5. In the webhook panel, enter `bot.example.com` and press **Register**, then **Verify**. Register also sets the bot's command menu
   (`/new` and the app's slash commands), replacing a menu set in BotFather.

Avoid `cloudflared tunnel --url …` (a "quick tunnel", `*.trycloudflare.com`): its address changes at every restart. The panel allows it
with a warning: it has no path rule, so it exposes every page of the app (the host allow-list still refuses `/admin`, but do not rely on that alone).

## Tailscale Funnel

1. In the Tailscale admin console turn on **MagicDNS** and **HTTPS certificates**, and allow **Funnel** for the device.
2. `tailscale funnel --bg --set-path=/api/v1/webhooks/ 4001` (the port this app listens on).
3. `tailscale funnel status` prints your `https://<device>.<tailnet>.ts.net` address.
4. In the webhook panel enter that host and press **Register**, then **Verify**.

Funnel serves on ports 443, 8443 and 10000; Telegram accepts 443 and 8443. Tailscale's docs do not say whether `--set-path` strips the
prefix before forwarding. Check: `curl -i -X POST https://<your-address>/api/v1/webhooks/<connector-name>` (the real connector name) must answer **401**:
the app refusing a call that has no secret. An unknown connector name answers 404 and a GET answers 405, so use POST and the real name. If it answers 404, run the
command again with the target `http://127.0.0.1:4001/api/v1/webhooks/` instead of the bare port.

## When it does not work

The panel turns Telegram's report into a plain explanation and keeps the raw text under **Details**.

| It says | Usually means | Do |
|---|---|---|
| Telegram needs an https:// address | `http://` or no scheme | use the tunnel's https address |
| Not reachable from the internet | `localhost`, a LAN IP, `.local` | use the tunnel's public host name |
| Telegram cannot use that port | a port other than 443/80/88/8443 | drop the port, or use 443/8443 |
| Telegram cannot find that address | DNS | check the spelling; Cloudflare: the DNS route; Tailscale: MagicDNS |
| The secure connection was refused | certificate | use the tunnel's address; Tailscale: HTTPS certificates on |
| The tunnel is up but cannot reach this app (502/503/530) | the tunnel's far end | start this app; check the tunnel's port |
| The connection was refused / nothing answered in time | wrong port, tunnel stopped | restart the tunnel; check the port |
| The webhook secret does not match (401) | secret changed after registering | press **Register** again |
| The request was refused (403) | Cloudflare Access / firewall in front | remove the policy on the webhook path |
| The address was not found (404) | the tunnel does not pass the path | check the path rule and the connector name |
| Telegram does not accept the bot token | wrong or revoked token | save a fresh token from @BotFather |

Approval buttons on your phone need the webhook to be registered by this version or later; the panel tells you to press
**Register** again if Telegram is not sending button presses.

The requests reach this app from the tunnel program on the same machine, so their peer address is local. Nothing in the app trusts a local
peer for access: the webhook is protected by its secret, and the host allow-list is what refuses `/admin` (pinned by `TestGuard_HostRuleOnlyAppliesToTheBrowserSurface`).

## Seeing the state later

Settings → Sign-in → Exposure lists each registered webhook: whether its address can work, when the last message got through (since the app
started) and what Telegram reported at your last **Verify**. It never contacts Telegram itself; press **Verify** in the connector's panel for a fresh answer.

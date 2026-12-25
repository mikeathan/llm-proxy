// Step-by-step guides for putting a TLS front end in front of the admin pages (Settings · Sign-in · Secure access). The app
// guides and checks; it does not install or run any of these (ADR-0133, ADR-0134). Every command below comes from the
// product's own documentation, read on 2026-12-10; a line the documentation does not show verbatim says so in `caution`.
// Links go to the vendors' own pages only.
import type { GuideStep, ProxyGuide } from '../types/proxyGuides'

export const PROXY_PLACEHOLDER_HOST = 'llm.example.com'
/** What a guide shows for this machine's address when the page was not opened by it. */
export const LAN_PLACEHOLDER = '<this-machine-IP>'

const caddyNativeInstall: GuideStep = {
  title: 'Install Caddy',
  body: 'On Debian or Ubuntu the package installs Caddy and starts it as a service called caddy. Other systems: the install page.',
  codeLabel: 'Run in a terminal',
  code: [
    'sudo apt install --yes debian-keyring debian-archive-keyring apt-transport-https curl',
    "curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg",
    "curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list",
    'sudo chmod o+r /usr/share/keyrings/caddy-stable-archive-keyring.gpg',
    'sudo chmod o+r /etc/apt/sources.list.d/caddy-stable.list',
    'sudo apt update',
    'sudo apt install caddy',
  ].join('\n'),
  links: [{ label: 'Caddy: install', url: 'https://caddyserver.com/docs/install' }],
}

export const PROXY_GUIDES: ProxyGuide[] = [
  {
    id: 'caddy',
    name: 'Caddy',
    tagline: 'A small web server that gets and renews its own certificate.',
    suits: 'A real domain name you own, or a name only your own devices use.',
    needs: [
      'A computer that stays on and can run Caddy; the machine this app runs on is the simplest choice.',
      'For a public domain: its DNS record points at this machine, and ports 80 and 443 reach it from the internet.',
    ],
    forwardedProto: 'Caddy sends X-Forwarded-Proto and X-Forwarded-For on its own (Caddy docs, reverse_proxy, “Defaults”).',
    modes: ['native', 'docker'],
    steps: ({ host, port, lan }, mode) => [
      mode === 'docker'
        ? {
            title: 'Run Caddy in Docker',
            body: 'The official caddy image keeps its certificates in /data, so that folder must be a volume: without it Caddy gets a new certificate on every start. Mount the folder that holds the Caddyfile, not the file itself (Docker Hub’s page warns against mounting the file). With --network host (Linux) Caddy shares this machine’s network, so it reaches this app at 127.0.0.1 and this app sees the proxy as 127.0.0.1.',
            codeLabel: 'Run in a terminal, in a folder that holds conf/Caddyfile',
            code: 'docker run -d --name caddy --restart unless-stopped --network host \\\n  -v "$PWD/conf:/etc/caddy" -v caddy_data:/data -v caddy_config:/config caddy',
            caution:
              'Docker Hub shows these volume and network options separately, not in one command. Docker ignores -p ports under --network host (Docker docs). Without host networking, publish -p 80:80 -p 443:443 -p 443:443/udp instead and forward to this machine’s address, ' +
              `${lan}:${port}, in the Caddyfile: the app then sees the proxy at a private Docker address, which the Trust step asks you to confirm. That address belongs to the container (or Docker’s gateway) and can change when the container is recreated, which would leave a stale trusted entry, so prefer --network host on Linux. Docker Desktop (Mac, Windows) needs the second way.`,
            links: [
              { label: 'Docker Hub: caddy image', url: 'https://hub.docker.com/_/caddy' },
              { label: 'Docker: host network driver', url: 'https://docs.docker.com/engine/network/drivers/host/' },
            ],
          }
        : caddyNativeInstall,
      {
        title: 'Point the name at this machine',
        body: 'With a public domain, create an A (and AAAA) record for the name at your DNS provider and make sure ports 80 and 443 reach this machine: Caddy needs both to get a certificate by itself. For a name only your own devices use, add tls internal in the next step; Caddy then makes its own certificate, and each device must trust Caddy’s root certificate (the file Caddy keeps under /var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt) or the browser will warn.',
        links: [
          { label: 'Caddy: automatic HTTPS', url: 'https://caddyserver.com/docs/automatic-https' },
          { label: 'Caddy: tls directive', url: 'https://caddyserver.com/docs/caddyfile/directives/tls' },
        ],
      },
      {
        title: 'Tell Caddy to forward to this app',
        body: 'Open the Caddyfile and put this in it. Use only the name you will open the pages under.',
        codeLabel: mode === 'docker' ? 'conf/Caddyfile' : '/etc/caddy/Caddyfile',
        code: `${host} {\n    reverse_proxy 127.0.0.1:${port}\n}`,
        caution: 'Caddy’s docs show reverse_proxy with a port, and 127.0.0.1:port as a valid upstream, but no page shows this exact line. For a name only your own devices use, add a line  tls internal  inside the braces.',
        links: [{ label: 'Caddy: reverse_proxy quick start', url: 'https://caddyserver.com/docs/quick-starts/reverse-proxy' }],
      },
      mode === 'docker'
        ? {
            title: 'Reload Caddy',
            codeLabel: 'Run in a terminal',
            code: 'docker exec -w /etc/caddy caddy caddy reload\ndocker logs caddy',
            links: [{ label: 'Docker Hub: caddy image', url: 'https://hub.docker.com/_/caddy' }],
          }
        : {
            title: 'Reload Caddy',
            codeLabel: 'Run in a terminal',
            code: 'sudo systemctl reload caddy\nsystemctl status caddy',
            links: [{ label: 'Caddy: running as a service', url: 'https://caddyserver.com/docs/running' }],
          },
    ],
    docs: [{ label: 'Caddy documentation', url: 'https://caddyserver.com/docs/' }],
  },
  {
    id: 'cloudflare',
    name: 'Cloudflare Tunnel + Access',
    tagline: 'Reach the admin pages from anywhere through a tunnel you already run, with a Cloudflare login in front.',
    suits: 'You already use Cloudflare Tunnel (for Jellyfin, say), possibly on another machine, and want one more subdomain.',
    needs: [
      'A domain on Cloudflare and a tunnel that is running (on this machine or another one on your network).',
      'A Cloudflare Zero Trust account: Access is what puts a login in front of the page. Without it the page is open to the internet, protected only by your passphrase.',
      'A second subdomain for any connector that receives messages by webhook: it must not sit behind Access (first step below).',
    ],
    forwardedProto:
      'Cloudflare sets X-Forwarded-Proto to the protocol the visitor used and overwrites a value the visitor sends (Cloudflare header reference). Its pages do not say whether cloudflared passes the header on unchanged, so the Trust step is the proof: if it reports no https, the proxy did not say it.',
    modes: ['native', 'docker'],
    steps: ({ host, port, lan }, mode) => [
      {
        title: 'Choose a name for this page',
        body: `Use ${host} for the admin pages and put it behind Access. A connector that receives messages by webhook needs a different subdomain that is not behind Access, or the service sending to it would be given the login page (the connector’s own help says how). This guide refuses to allow a name that a webhook already uses, so the admin pages can never end up on the open internet by mistake.`,
        caution:
          'Cloudflare can also leave named paths public inside one Access application (“Public path overrides”). It works, but then one name carries both, so two names is the safer layout.',
        links: [{ label: 'Cloudflare: make specific paths public', url: 'https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/' }],
      },
      {
        title: 'Create the Access application first',
        body: 'In the Cloudflare dashboard open Zero Trust → Access controls → Applications → Create new application → “Self-hosted and private” → Add public hostname. Pick your domain, enter the subdomain, then under Access policies create an Allow policy: action Allow, rule Include → Emails → your own address. Set a Session Duration and select Create. Access applications deny everyone who does not match an Allow policy.',
        caution:
          'Do this before adding the route: Cloudflare’s own page warns that a published application with no Access application in place “will be available to anyone on the Internet”. Use the Emails selector. A rule that only says “Login methods: One-time PIN” lets any valid email address in.',
        links: [
          { label: 'Cloudflare: publish a self-hosted application', url: 'https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/' },
          { label: 'Cloudflare: Access policies', url: 'https://developers.cloudflare.com/cloudflare-one/access-controls/policies/' },
        ],
      },
      {
        title: 'Make sure you can sign in to Access',
        body: 'If you already protect Jellyfin or another app with Access, its login method works here too. Otherwise add one: Zero Trust → Integrations → Identity providers → Add new identity provider → One-time PIN. Cloudflare emails a PIN (valid 10 minutes, single use) only when a policy allows the address.',
        caution: 'New Zero Trust accounts do not get One-time PIN added automatically.',
        links: [{ label: 'Cloudflare: One-time PIN', url: 'https://developers.cloudflare.com/cloudflare-one/integrations/identity-providers/one-time-pin/' }],
      },
      mode === 'docker'
        ? {
            title: 'No tunnel yet? Run cloudflared in Docker',
            body: 'Skip this if your tunnel already runs. Create the tunnel in the dashboard (Networking → Tunnels), copy its token, then run this line: it waits for you to paste the token and press Enter, and shows nothing while you do. Inside a container, “localhost” means the container, not this machine: in the next step use this machine’s address, not localhost, unless the container uses --network host.',
            codeLabel: 'Run in a terminal on the machine that will run cloudflared',
            code: 'read -rs TUNNEL_TOKEN && export TUNNEL_TOKEN && docker run -d --name cloudflared --restart unless-stopped -e TUNNEL_TOKEN cloudflare/cloudflared:latest tunnel --no-autoupdate run',
            caution: 'Cloudflare’s page puts the token on the command line, where other programs on the machine can read it. Here cloudflared gets it as TUNNEL_TOKEN instead. -d, --name and --restart are ordinary Docker options.',
            links: [{ label: 'Cloudflare: tunnel run parameters', url: 'https://developers.cloudflare.com/tunnel/reference/run-parameters/' }, { label: 'Cloudflare: create a tunnel (get started)', url: 'https://developers.cloudflare.com/tunnel/get-started/' }],
          }
        : {
            title: 'Your tunnel',
            body: 'Your existing tunnel, on whichever machine runs cloudflared, serves the new name. Nothing to install if it already carries Jellyfin. A tunnel made from the dashboard is “remotely managed” and is changed in the dashboard (next step); one set up with a config.yml on that machine is changed in that file.',
            links: [{ label: 'Cloudflare Tunnel documentation', url: 'https://developers.cloudflare.com/tunnel/' }],
          },
      {
        title: 'Add the route to your tunnel',
        body: `In the dashboard open Networking → Tunnels, select your tunnel, then Routes → Add route → Published application. Enter the subdomain and pick your domain, and set the Service URL to this machine: http://${lan}:${port}. Cloudflare creates the DNS record itself. Use this machine’s network address, not localhost, when cloudflared runs on another machine or in a container.`,
        caution: 'Cloudflare’s pages do not state that cloudflared can reach another machine by address, but give http://192.0.2.1:80 as an example for a web server on a different machine.',
        links: [
          { label: 'Cloudflare: add a route to a tunnel', url: 'https://developers.cloudflare.com/tunnel/get-started/' },
          { label: 'Cloudflare: how routing works', url: 'https://developers.cloudflare.com/tunnel/concepts/routing/' },
        ],
      },
      {
        title: 'Locally managed tunnel? Edit its config.yml instead',
        body: 'Add the hostname above the catch-all rule, which must stay last, then validate and restart cloudflared.',
        codeLabel: 'config.yml on the machine that runs cloudflared',
        code: `ingress:\n  - hostname: ${host}\n    service: http://${lan}:${port}\n  - service: http_status:404`,
        caution: 'Keep your existing rules (Jellyfin) in the list. Then run: cloudflared tunnel ingress validate',
        links: [{ label: 'Cloudflare: configuration file', url: 'https://developers.cloudflare.com/tunnel/features/locally-managed-tunnels/configuration-file/' }],
      },
      {
        title: 'Open it, sign in twice, come back',
        body: `Open https://${host} from a phone or laptop. Cloudflare asks for your Access login first, then this app asks for its passphrase. Open Settings → Safety → Sign-in & access: “3. Trust the proxy” now offers the address of the machine running cloudflared. Check that it is that machine and confirm it.`,
      },
      {
        title: 'Optional: only let that machine reach this app',
        body: `This app listens on every address so cloudflared on another machine can reach it. To stop the rest of your network using the plain http address, allow only the cloudflared machine to port ${port}. This also blocks your own devices from opening it by address.`,
        codeLabel: 'Run on this machine (replace the address with the cloudflared machine’s)',
        code: `sudo ufw allow from <cloudflared-machine-IP> to any port ${port} proto tcp\nsudo ufw deny ${port}/tcp`,
        caution: 'ufw rules are matched in order, so the allow line must be added before the deny line. This is the ufw firewall’s own syntax, not from Cloudflare; use your own firewall if you do not run ufw.',
      },
    ],
    docs: [
      { label: 'Cloudflare Tunnel documentation', url: 'https://developers.cloudflare.com/tunnel/' },
      { label: 'Cloudflare Access: applications', url: 'https://developers.cloudflare.com/cloudflare-one/access-controls/applications/' },
      { label: 'Cloudflare: connection limits and timeouts', url: 'https://developers.cloudflare.com/fundamentals/reference/connection-limits/' },
    ],
  },
  {
    id: 'tailscale',
    name: 'Tailscale Serve',
    tagline: 'Private https on your own tailnet. Not reachable from the open internet.',
    suits: 'Reaching the admin pages from your own phone and laptop, with no domain to buy and no router port to open.',
    needs: [
      'Tailscale installed and signed in on this machine and on the devices you will browse from.',
      'MagicDNS and HTTPS certificates turned on for your tailnet (first step below).',
    ],
    forwardedProto:
      'Tailscale’s Serve pages do not say whether it sends X-Forwarded-Proto. If the Trust step reports that none arrived, use Caddy in front, or leave the connection as it is and keep the server on 127.0.0.1.',
    modes: ['native'],
    steps: ({ port }) => [
      {
        title: 'Turn on MagicDNS and HTTPS certificates',
        body: 'In the Tailscale admin console, open the DNS page, turn on MagicDNS, then under HTTPS Certificates choose Enable HTTPS.',
        caution: 'Machine names and your tailnet name are published in a public certificate log once HTTPS is on. Do not turn it on if a machine name is sensitive.',
        links: [
          { label: 'Tailscale admin console: DNS', url: 'https://console.tailscale.com/admin/dns' },
          { label: 'Tailscale: enabling HTTPS', url: 'https://tailscale.com/kb/1153/enabling-https' },
        ],
      },
      {
        title: 'Share this app over https on your tailnet',
        body: 'This keeps running in the background and comes back after a reboot. Serve is private to your tailnet; do not use “funnel”, which is public.',
        codeLabel: 'Run in a terminal on this machine',
        code: `tailscale serve --bg --https=443 http://127.0.0.1:${port}\ntailscale serve status`,
        caution: 'The flags come from the Tailscale CLI reference, but its pages do not show this exact combination. If the command is refused, run it the way “tailscale serve status” and the reference describe.',
        links: [{ label: 'Tailscale Serve: command reference', url: 'https://tailscale.com/kb/1242/tailscale-serve' }],
      },
      {
        title: 'Use the address it prints',
        body: 'The address looks like https://<machine>.<tailnet>.ts.net. Allow that name in the next step, then open the page through it from a device on your tailnet.',
      },
      {
        title: 'Running Tailscale in Docker instead?',
        body: 'Tailscale documents a container setup: authenticate it with TS_AUTHKEY, keep its state in a volume (TS_STATE_DIR) so it does not appear as a new device each start, and configure Serve with a JSON file named in TS_SERVE_CONFIG. That file must be mounted as a directory, not as a single file. Export the right JSON from a working setup with tailscale serve status --json.',
        caution: 'This guide does not give the container command: Tailscale’s overview page links to separate how-to pages for it, which were not read.',
        links: [
          { label: 'Tailscale: Docker', url: 'https://tailscale.com/kb/1282/docker' },
          { label: 'Tailscale: Docker parameters', url: 'https://tailscale.com/docs/features/containers/docker/docker-params' },
        ],
      },
      {
        title: 'To turn it off again',
        codeLabel: 'Run in a terminal',
        code: `tailscale serve --https=443 http://127.0.0.1:${port} off\n# or clear every Serve setting:\ntailscale serve reset`,
      },
    ],
    docs: [
      { label: 'Tailscale Serve overview', url: 'https://tailscale.com/kb/1312/serve' },
      { label: 'Tailscale Serve: command reference', url: 'https://tailscale.com/kb/1242/tailscale-serve' },
    ],
  },
  {
    id: 'nginx',
    name: 'nginx',
    tagline: 'For when nginx already runs here and you have a certificate for it.',
    suits: 'People who run nginx already, with a certificate from Certbot or their own authority.',
    needs: ['nginx installed, and a certificate and key for the name you will use.'],
    forwardedProto: 'nginx sends nothing extra by default: the proxy_set_header lines above are what make this server see “https”.',
    modes: ['native'],
    steps: ({ host, port }) => [
      {
        title: 'Get a certificate for the name',
        body: 'Certbot is the usual way: it asks for your web server and system and prints the commands for them.',
        links: [{ label: 'Certbot: instructions for your system', url: 'https://certbot.eff.org/instructions' }],
      },
      {
        title: 'Add a server block',
        body: 'Replace the two certificate paths with yours. The buffering and timeout lines keep the live event stream from being cut off.',
        codeLabel: 'In your nginx config (for example /etc/nginx/conf.d/llm.conf)',
        code: [
          'server {',
          '    listen 443 ssl;',
          `    server_name ${host};`,
          '    ssl_certificate     /path/to/fullchain.pem;',
          '    ssl_certificate_key /path/to/privkey.pem;',
          '',
          '    location / {',
          `        proxy_pass http://127.0.0.1:${port};`,
          '        proxy_set_header Host $host;',
          '        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;',
          '        proxy_set_header X-Forwarded-Proto $scheme;',
          '        proxy_buffering off;',
          '        proxy_read_timeout 1h;',
          '    }',
          '}',
        ].join('\n'),
        caution: 'This block is assembled from the directives nginx documents, not copied from one example. The nginx pages do not mention X-Forwarded-Proto, so the Trust step is the proof that it works.',
        links: [
          { label: 'nginx: proxy module', url: 'https://nginx.org/en/docs/http/ngx_http_proxy_module.html' },
          { label: 'nginx: HTTPS servers', url: 'https://nginx.org/en/docs/http/configuring_https_servers.html' },
        ],
      },
      {
        title: 'Test and reload',
        codeLabel: 'Run in a terminal',
        code: 'sudo nginx -t\nsudo systemctl reload nginx',
      },
    ],
    docs: [{ label: 'nginx documentation', url: 'https://nginx.org/en/docs/' }],
  },
]

// Shapes of the proxy setup guides (constants/proxyGuides.ts).

export type ProxyGuideId = 'caddy' | 'tailscale' | 'cloudflare' | 'nginx'

/** How the person runs the proxy: installed on the machine, or as a Docker container. */
export type ProxyMode = 'native' | 'docker'

export interface GuideLink {
  label: string
  url: string
}

export interface GuideStep {
  title: string
  /** Plain-language explanation under the title. */
  body?: string
  /** A command or config to copy. Lines starting with # are comments. */
  code?: string
  /** What the code is, shown above it (a file path or "Run in a terminal"). */
  codeLabel?: string
  /** Something to watch for in this step. */
  caution?: string
  links?: GuideLink[]
}

export interface GuideContext {
  /** The name the person will open the page under, or a placeholder. */
  host: string
  /** The port this server listens on, which the proxy forwards to. */
  port: string
  /** The address of this machine on the network, when the page was opened by it; else a placeholder. A proxy on another machine forwards here. */
  lan: string
}

export interface ProxyGuide {
  id: ProxyGuideId
  name: string
  tagline: string
  /** Who it suits, in one line. */
  suits: string
  /** What must already be true before step 1. */
  needs: string[]
  /** Does the product send X-Forwarded-Proto, which this server needs to see "https"? */
  forwardedProto: string
  /** The ways to run it that the guide covers; a guide with one has no choice to show. */
  modes: ProxyMode[]
  steps: (ctx: GuideContext, mode: ProxyMode) => GuideStep[]
  docs: GuideLink[]
}

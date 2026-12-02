/**
 * Device names on screen only. The owner's names for their devices never go to a model (the inventory's rule: shown on screen
 * only), so an answer names an address; this adds the owner's name beside the first mention of each named address in the
 * rendered answer, as escaped text in a span. It runs on the HTML renderMarkdown already made safe, changes no tag and never
 * touches code, so the label is the program's own words on the owner's screen and nothing the model wrote or will read.
 */

const LABEL_CLASS = 'device-label'
/** An IPv4 address, not part of a longer number, a range (10.0.0.0/24) or a version string. */
const IPV4 = /(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d/]|\.\d)/g
/** An IPv6-looking token: hex groups with at least two colons, not a range. */
const IPV6 = /(?<![\w:])[0-9a-fA-F]{0,4}(?::[0-9a-fA-F]{0,4}){2,7}(?![\w:/])/g
/** Tags whose text is code: left exactly as written. */
const CODE_TAGS = new Set(['code', 'pre'])
const TAG = /(<[^>]*>)/

const ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
const escapeHtml = (s: string) => s.replace(/[&<>"']/g, (c) => ESCAPES[c]!)

/** The tag's name and whether it closes, for an HTML tag string such as `</code>`. */
function tagOf(tag: string): { name: string; closing: boolean } {
  const m = /^<\s*(\/?)\s*([a-zA-Z0-9]+)/.exec(tag)
  return { name: (m?.[2] ?? '').toLowerCase(), closing: m?.[1] === '/' }
}

/**
 * Returns html with "(name)" after the first mention of each address `labels` names (keys are addresses, IPv6 in lower case).
 * With no labels it returns html unchanged.
 */
export function labelAddresses(html: string, labels: ReadonlyMap<string, string>): string {
  if (labels.size === 0 || !html) return html
  const done = new Set<string>()
  let codeDepth = 0
  const label = (address: string) => {
    const name = labels.get(address.includes(':') ? address.toLowerCase() : address)
    if (!name || done.has(address)) return address
    done.add(address)
    return `${address} <span class="${LABEL_CLASS}">(${escapeHtml(name)})</span>`
  }
  return html.split(TAG).map((part) => {
    if (part.startsWith('<')) {
      const { name, closing } = tagOf(part)
      if (CODE_TAGS.has(name)) codeDepth = Math.max(0, codeDepth + (closing ? -1 : 1))
      return part
    }
    if (codeDepth > 0 || !part) return part
    return part.replace(IPV4, label).replace(IPV6, (m) => (m.split(':').length > 2 ? label(m) : m))
  }).join('')
}

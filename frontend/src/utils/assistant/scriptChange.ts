const OFFERED_NAME_CHARS = 48

/** A name from a request in whole words, for a card that came without one. */
export function nameFromRequest(request: string): string {
  const text = request.trim().replace(/\s+/g, ' ')
  if (text.length <= OFFERED_NAME_CHARS) return text
  const cut = text.slice(0, OFFERED_NAME_CHARS + 1)
  const at = cut.lastIndexOf(' ')
  return (at > 0 ? cut.slice(0, at) : cut.slice(0, OFFERED_NAME_CHARS)).replace(/[\s,;:(–-]+$/, '')
}

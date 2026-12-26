/** The value as an address to open when it is a plain http or https one without a user name in it, or ''. */
export function webAddress(value: string | undefined): string {
  if (!value) return ''
  try {
    const u = new URL(value)
    return (u.protocol === 'http:' || u.protocol === 'https:') && !u.username && !u.password ? value : ''
  } catch {
    return ''
  }
}

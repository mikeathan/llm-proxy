import type { SourceForm, SourceProblem } from '../types/panels'

/**
 * What a source form still needs before it can be saved, in the words that tell the owner what to fill in. The form shows each one beside its field
 * (a red border and the sentence) once Save is pressed, and as one line while it is being filled in. `secretRequired` is the detail's rule for
 * whether a key must be typed (a new source, a first key, or a changed address or sign-in).
 */
export function sourceProblems(f: SourceForm, secretRequired: boolean): SourceProblem[] {
  const out: SourceProblem[] = []
  if (f.name.trim() === '') out.push({ field: 'name', text: 'Give the source a name.' })
  if (f.url.trim() === '') out.push({ field: 'url', text: 'Enter its address, for example http://192.168.1.10:9000.' })
  if (f.auth_kind === 'header' && f.auth_header.trim() === '') out.push({ field: 'header', text: 'Name the header the service expects, for example X-API-Key.' })
  if (f.auth_kind !== 'none' && secretRequired && f.secret === '') out.push({ field: 'secret', text: 'Type the key. It is sealed and never shown again.' })
  if (f.auth_kind === 'basic' && f.secret !== '' && !/^[^:\s][^:]*:/.test(f.secret.trim())) out.push({ field: 'secret', text: 'Type the user and the password with a colon between them, such as admin:password.' })
  if (/^https:/i.test(f.url.trim()) && f.cert_pem.trim() !== '' && !certificateShaped(f.cert_pem)) out.push({ field: 'cert', text: 'Paste the certificate only: the text from -----BEGIN CERTIFICATE----- to -----END CERTIFICATE-----, never a key.' })
  if (f.reads.length === 0) out.push({ field: 'reads', text: 'Add at least one read.' })
  f.reads.forEach((r, i) => {
    if (r.name.trim() === '') out.push({ field: 'read-name', read: i, text: `Read ${i + 1} needs a name.` })
    if (r.path.trim() === '') out.push({ field: 'read-path', read: i, text: `Read ${i + 1} needs a path, for example /api/status.` })
  })
  return out
}

/** Whether pasted text looks like certificates only: PEM blocks that are all CERTIFICATE (the server reads it for real and refuses a key). */
export function certificateShaped(text: string): boolean {
  const blocks = [...text.matchAll(/-----BEGIN ([A-Z ]+)-----/g)].map((m) => m[1])
  return blocks.length > 0 && blocks.every((b) => b === 'CERTIFICATE') && /-----END CERTIFICATE-----/.test(text)
}

/** The problems as one short line: "Still needed: a name, an address". */
export function stillNeeded(problems: readonly SourceProblem[]): string {
  const words: Record<SourceProblem['field'], string> = { name: 'a name', url: 'an address', header: 'the header name', secret: 'the key', cert: 'a certificate to paste or none', reads: 'a read', 'read-name': 'a read name', 'read-path': 'a read path' }
  const parts = [...new Set(problems.map((p) => words[p.field]))]
  return parts.length ? `Still needed: ${parts.join(', ')}.` : ''
}

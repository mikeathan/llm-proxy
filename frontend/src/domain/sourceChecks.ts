import { stepProblems } from './signInSteps'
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
  if (f.auth_kind === 'query' && !QUERY_PARAM.test(f.auth_header.trim())) out.push({ field: 'header', text: 'Name the query parameter the service expects the key in, for example X-Plex-Token. It starts with a letter and holds letters, digits, - _ or .' })
  if (f.auth_kind === 'exchange' && (!/^\/(?!\/)[^\s?#{}]*$/.test(f.token_path.trim()) || !/^[A-Za-z][A-Za-z0-9-]{0,31}$/.test(f.token_scheme.trim()))) out.push({ field: 'token', text: 'Give the token path (it starts with /, with no query) and the word the service wants before the key, such as ApiKey.' })
  if (f.auth_kind !== 'none' && f.auth_kind !== 'steps' && secretRequired && f.secret === '') out.push({ field: 'secret', text: 'Type the key. It is sealed and never shown again.', ...(f.auth_kind === 'basic' ? { need: 'the user and password' } : {}) })
  if (f.auth_kind === 'steps') out.push(...stepsProblems(f, secretRequired))
  if (f.auth_kind === 'basic' && f.secret !== '' && !/^[^:\s][^:]*:/.test(f.secret.trim())) out.push({ field: 'secret', text: 'Type the user and the password with a colon between them, such as admin:password.' })
  if (/^https:/i.test(f.url.trim()) && f.cert_pem.trim() !== '' && !certificateShaped(f.cert_pem)) out.push({ field: 'cert', text: 'Paste the certificate only: the text from -----BEGIN CERTIFICATE----- to -----END CERTIFICATE-----, never a key.' })
  if (f.reads.length === 0) out.push({ field: 'reads', text: 'Add at least one read.' })
  f.reads.forEach((r, i) => {
    if (r.name.trim() === '') out.push({ field: 'read-name', read: i, text: `Read ${i + 1} needs a name.` })
    if (r.path.trim() === '') out.push({ field: 'read-path', read: i, text: `Read ${i + 1} needs a path, for example /api/status.` })
    if (f.auth_kind === 'query' && queryNames(r.path).includes(f.auth_header.trim().toLowerCase())) out.push({ field: 'read-path', read: i, text: `Read ${i + 1} names ${f.auth_header.trim()} in its path, which is where the sign-in puts the key: take it out of the path.` })
    if (r.method === 'POST' && !jsonObjectOrList(r.body)) out.push({ field: 'read-body', read: i, text: `Read ${i + 1} is a POST, so it needs a body written as JSON, for example {"query":"{ series { title } }"}. Never put a key in it.` })
  })
  return out
}

/** A steps sign-in's problems: its secrets (all typed when they must be, or none to keep them) and its steps. */
function stepsProblems(f: SourceForm, secretRequired: boolean): SourceProblem[] {
  if (!f.sign_in) return [{ field: 'steps', text: 'Add the sign-in steps, or start from a cloud service.' }]
  const out: SourceProblem[] = stepProblems(f.sign_in).map((text) => ({ field: 'steps' as const, text }))
  const typed = f.sign_in.secrets.filter((name) => (f.secrets[name] ?? '') !== '')
  if ((secretRequired || typed.length > 0) && typed.length < f.sign_in.secrets.length) out.push({ field: 'secret', text: `Type ${f.sign_in.secrets.join(' and ')}. They are sealed and never shown again.`, need: `your ${f.sign_in.secrets.join(' and ')}` })
  return out
}

const QUERY_PARAM = /^[A-Za-z][A-Za-z0-9_.-]{0,39}$/

/** The names (lower-case) of the query parameters in a read's path. */
const queryNames = (path: string): string[] => (path.split('?')[1] ?? '').split('&').filter(Boolean).map((p) => safeDecode((p.split('=')[0] ?? '').replace(/\+/g, ' ')).toLowerCase())

const safeDecode = (text: string): string => {
  try {
    return decodeURIComponent(text)
  } catch {
    return text
  }
}

/** Whether text is a JSON object or list: the shape of a POST read's body (the server checks it for real, and refuses a key in it). */
export function jsonObjectOrList(text: string): boolean {
  try {
    const v: unknown = JSON.parse(text)
    return typeof v === 'object' && v !== null
  } catch {
    return false
  }
}

/** Whether pasted text looks like certificates only: PEM blocks that are all CERTIFICATE (the server reads it for real and refuses a key). */
export function certificateShaped(text: string): boolean {
  const blocks = [...text.matchAll(/-----BEGIN ([A-Z ]+)-----/g)].map((m) => m[1])
  return blocks.length > 0 && blocks.every((b) => b === 'CERTIFICATE') && /-----END CERTIFICATE-----/.test(text)
}

/** The problems as one short line: "Still needed: a name, an address". */
export function stillNeeded(problems: readonly SourceProblem[]): string {
  const words: Record<SourceProblem['field'], string> = { name: 'a name', url: 'an address', header: 'the header name', token: 'the token path and scheme', secret: 'the key', cert: 'a certificate to paste or none', reads: 'a read', 'read-name': 'a read name', 'read-path': 'a read path', 'read-body': 'the JSON body of a POST read', steps: 'the sign-in steps' }
  const parts = [...new Set(problems.map((p) => p.need ?? words[p.field]))]
  return parts.length ? `Still needed: ${parts.join(', ')}.` : ''
}

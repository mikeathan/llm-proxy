import { SOURCE_CATEGORIES } from '../constants/panels'
import type { HttpSource, SourceBody, SourceSignIn, SourceCandidate, SourceCategory, SourceDraft, SourceField, SourceForm, SourceGroup, SourcePreset, SourceReadForm } from '../types/panels'

// The source form's shape and the paths the answer tree offers (ADR-0098). A path follows the stack's closed grammar: keys joined by dots,
// [n] for a list position; a key that holds a dot or a bracket cannot be named, so the tree does not offer it.

const UNNAMEABLE = /[.[\]\s]/

/** Whether a key of an answer can be part of a path. */
export const nameableKey = (key: string): boolean => key !== '' && !UNNAMEABLE.test(key)

/** The path of a child: a key under the parent, or a list position. */
export function childPath(parent: string, key: string | number): string {
  if (typeof key === 'number') return `${parent}[${key}]`
  return parent ? `${parent}.${key}` : key
}

/**
 * The keys a list item is named by, in the order they are tried (SenML's n first). Never id: in a feed (activities, daily summaries) every item has
 * its own id, and a pick of "the latest one" must stay the first item, not freeze on one record.
 */
const ITEM_NAME_KEYS = ['n', 'name'] as const
/** A name a path can hold inside [key=text] (the backend's `pick` grammar): not empty, no spaces at its ends, no [ ] =. */
const PATH_TEXT = /^[^\s[\]=](?:[^[\]=]*[^\s[\]=])?$/

/** The text of a plain JSON value as the backend compares it ([id=7], [on=true]); undefined for anything else. */
function nameText(value: unknown): string | undefined {
  if (typeof value === 'string') return value
  if (typeof value === 'number' && Number.isFinite(value)) return String(value)
  if (typeof value === 'boolean') return String(value)
  return undefined
}

/**
 * The path of one item of a list (ADR-0149): [key=text] when the items are named records (an n or a name holding plain text that no
 * other item holds), so a pick still finds its value when the service lists the items in another order; else its position, [i].
 */
export function itemPath(parent: string, list: readonly unknown[], index: number): string {
  const item = list[index]
  if (item && typeof item === 'object' && !Array.isArray(item)) {
    for (const key of ITEM_NAME_KEYS) {
      const text = nameText((item as Record<string, unknown>)[key])
      if (text === undefined || !PATH_TEXT.test(text)) continue
      const twice = list.some((other, i) => i !== index && !!other && typeof other === 'object' && nameText((other as Record<string, unknown>)[key]) === text)
      if (!twice) return `${parent}[${key}=${text}]`
    }
  }
  return childPath(parent, index)
}

/** The longest last key that says little on its own, such as SenML's v or vb: below a named item, the item's name is the better label. */
const SHORT_KEY = 2

/**
 * A label for a picked value from the last key of its path: MovieCount becomes "Movie count", ads_blocked_today "Ads blocked today". A value of a
 * named item takes the item's name when its own key says little (states[n=fanspeed].v is "Fanspeed").
 */
export function labelOf(path: string): string {
  const named = /\[[^\]=]+=([^\]]+)\](?:\.([^.[\]]+))?$/.exec(path)
  const last = named && (named[2] === undefined || named[2].length <= SHORT_KEY) ? named[1]! : (path.replace(/\[[^\]]*\]/g, '').split('.').pop() ?? path)
  const words = last.replace(/[_-]+/g, ' ').replace(/([a-z0-9])([A-Z])/g, '$1 $2').trim().toLowerCase()
  return words ? words[0]!.toUpperCase() + words.slice(1) : path
}

export const blankRead = (name = ''): SourceReadForm => ({ name, from: '', path: '', about: '', method: 'GET', body: '', fields: [] })

export const blankSourceForm = (): SourceForm => ({ name: '', about: '', url: '', auth_kind: 'none', auth_header: '', token_path: '', token_scheme: '', secret: '', sign_in: null, secrets: {}, every: 0, panels_only: false, category: '', cert_pem: '', reads: [] })

const copyFields = (fields: SourceField[] | undefined): SourceField[] => (fields ?? []).map((f) => ({ ...f }))

/** The typed secrets the steps name, and no others: a secret renamed in the form leaves no stale box behind in what is sent. */
const namedSecrets = (signIn: SourceSignIn, typed: Record<string, string>): Record<string, string> =>
  Object.fromEntries(signIn.secrets.map((n) => [n, typed[n] ?? '']))

/** A deep copy of sign-in steps: the form edits its own, never the saved source's. */
const copySignIn = (s: SourceSignIn | undefined): SourceSignIn | null => (s ? (JSON.parse(JSON.stringify(s)) as SourceSignIn) : null)

/** A saved source, or a drafted one, as the form edits it. */
export const formOf = (s: HttpSource | SourceDraft): SourceForm => ({
  name: s.name, about: s.about ?? '', url: s.url, auth_kind: s.auth_kind, auth_header: s.auth_header ?? '', secret: '',
  token_path: 'token_path' in s ? s.token_path ?? '' : '', token_scheme: 'token_scheme' in s ? s.token_scheme ?? '' : '',
  sign_in: 'sign_in' in s ? copySignIn(s.sign_in) : null, secrets: {},
  every: 'every' in s ? s.every ?? 0 : 0, panels_only: 'panels_only' in s ? !!s.panels_only : false,
  category: 'category' in s ? s.category ?? '' : '',
  cert_pem: s.cert_pem ?? '', ...(s.certificate ? { cert_info: s.certificate } : {}),
  reads: s.reads.map((r) => ({ name: r.name, from: r.from ?? '', path: r.path, about: r.about ?? '', method: r.method === 'POST' ? 'POST' : 'GET', body: r.body ?? '', fields: copyFields(r.fields) })),
})

const KNOWN_CATEGORIES: readonly string[] = SOURCE_CATEGORIES.map((c) => c.id)

/** The heading a source is listed under: its own category, or Other when it has none or one this screen does not know. */
export const categoryOf = (s: { category?: string }): SourceCategory =>
  s.category && KNOWN_CATEGORIES.includes(s.category) ? (s.category as SourceCategory) : 'other'

/** Items under their category headings, in the fixed order; a heading with nothing under it is left out. */
function groupBy<T>(items: readonly T[], category: (item: T) => SourceCategory): SourceGroup<T>[] {
  return SOURCE_CATEGORIES.map((c) => ({ id: c.id, label: c.label, items: items.filter((it) => category(it) === c.id) })).filter((g) => g.items.length > 0)
}

/** Saved sources under their category headings. */
export const groupSources = (sources: readonly HttpSource[]): SourceGroup<HttpSource>[] => groupBy(sources, categoryOf)

/** Known services under the heading of the source each one makes. */
export const groupPresets = (presets: readonly SourcePreset[]): SourceGroup<SourcePreset>[] => groupBy(presets, (p) => categoryOf(p.entry))

/** A known service as a new source's form, with its id kept for the help line. */
export const formOfPreset = (p: SourcePreset): SourceForm => ({ ...formOf(p.entry), preset: p.id })

/** A form is still blank: nothing typed, so a known service can fill it without losing anything. */
export const blankForm = (f: SourceForm): boolean => JSON.stringify(f) === JSON.stringify(blankSourceForm())

/** A form's reads as the server takes them: values with no path are left out. */
function readsOf(f: SourceForm) {
  return f.reads.map((r) => {
    const fields = r.fields
      .map((x) => ({ label: x.label.trim(), path: x.path.trim(), ...(x.unit?.trim() ? { unit: x.unit.trim() } : {}) }))
      .filter((x) => x.path !== '')
    return {
      name: r.name.trim(), ...(r.from.trim() ? { from: r.from.trim() } : {}), path: r.path.trim(), ...(r.about.trim() ? { about: r.about.trim() } : {}),
      // A body goes only with a POST: a read switched back to GET does not keep one.
      ...(r.method === 'POST' ? { method: 'POST' as const, body: r.body.trim() } : {}),
      ...(fields.length ? { fields } : {}),
    }
  })
}

/** The body a form sends: the key only when one was typed (an empty box keeps the stored one). */
export function bodyOf(f: SourceForm): SourceBody {
  return {
    name: f.name.trim(), about: f.about.trim(), url: f.url.trim(), auth_kind: f.auth_kind,
    ...(f.auth_kind === 'header' || f.auth_kind === 'query' ? { auth_header: f.auth_header.trim() } : {}),
    ...(f.auth_kind === 'exchange' ? { token_path: f.token_path.trim(), token_scheme: f.token_scheme.trim() } : {}),
    // The defaults are left out: the server reads a missing floor as its own 30 s and a missing switch as "chat may read it".
    ...(f.every > 0 ? { every: f.every } : {}), ...(f.panels_only ? { panels_only: true } : {}), ...(f.category ? { category: f.category } : {}),
    ...(f.auth_kind !== 'none' && f.auth_kind !== 'steps' && f.secret !== '' ? { secret: f.secret } : {}),
    // Sign-in steps, and their secrets only once any is typed: none typed keeps the stored ones.
    ...(f.auth_kind === 'steps' && f.sign_in ? { sign_in: f.sign_in } : {}),
    ...(f.auth_kind === 'steps' && f.sign_in && f.sign_in.secrets.some((n) => (f.secrets[n] ?? '') !== '') ? { secrets: namedSecrets(f.sign_in, f.secrets) } : {}),
    // A certificate belongs to an https address; it is always sent, even empty, so removing it is saved.
    cert_pem: /^https:/i.test(f.url.trim()) ? f.cert_pem.trim() : '',
    reads: readsOf(f),
  }
}

/** A read as one line: its name, then what it answers. */
export function readLine(r: { name: string; about?: string; fields?: SourceField[] }): string {
  const what = r.fields?.length ? r.fields.map((f) => f.label || f.path).join(', ') : r.about ?? ''
  return what ? `${r.name}: ${what}` : r.name
}

/**
 * The form's reads with the picked candidates of an API description added (ADR-0099): a read left blank (no path) gives way, a path the form
 * already has is not added twice, a name already taken gets a number, and the total stays within max.
 */
export function addCandidates(reads: SourceReadForm[], picked: SourceCandidate[], max: number): SourceReadForm[] {
  const out = reads.filter((r) => r.path.trim() !== '')
  const names = new Set(out.map((r) => r.name.trim()))
  const paths = new Set(out.map((r) => r.path.trim()))
  for (const c of picked) {
    if (out.length >= max) break
    if (paths.has(c.path)) continue
    let name = c.name
    for (let n = 2; names.has(name); n++) name = `${c.name.slice(0, 24 - String(n).length - 1)}-${n}`
    names.add(name)
    paths.add(c.path)
    out.push({ name, from: '', path: c.path, about: c.about ?? '', method: 'GET', body: '', fields: [] })
  }
  return out.length ? out : reads
}

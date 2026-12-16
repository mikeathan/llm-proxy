import { SIGN_IN_MAX_STEPS } from '../constants/signIn'
import type { SignInPair, SignInStep, SourceSignIn } from '../types/panels'

// Sign-in steps (ADR-0149) as the form edits them. The server checks every rule for real; these say early what a step still needs, and which hosts a
// secret is sent to, so the form can tell the owner before anything is sent.

const PLACE = /\{(secret|value|step):([^{}]*)\}/g

/** The step's address with its plain values filled in. */
const filledURL = (signIn: SourceSignIn, url: string): string => {
  const values = new Map((signIn.values ?? []).map((v) => [v.name, v.value]))
  return url.replace(PLACE, (m, kind: string, name: string) => (kind === 'value' && values.has(name) ? values.get(name)! : m))
}

const hostOf = (url: string): string => {
  try {
    return new URL(url).host.toLowerCase()
  } catch {
    return ''
  }
}

/** The secrets a field or header names. */
const secretsIn = (pairs: readonly SignInPair[] | undefined): string[] =>
  (pairs ?? []).flatMap((p) => [...p.value.matchAll(PLACE)].filter((m) => m[1] === 'secret').map((m) => m[2]!))

/** The hosts each secret is sent to, sorted: what the form says next to each secret box. */
export function secretHosts(signIn: SourceSignIn | null | undefined): Record<string, string[]> {
  const out: Record<string, string[]> = {}
  for (const step of signIn?.steps ?? []) {
    const host = hostOf(filledURL(signIn!, step.url))
    if (!host) continue
    for (const name of [...secretsIn(step.fields), ...secretsIn(step.headers)]) {
      const hosts = (out[name] ??= [])
      if (!hosts.includes(host)) hosts.push(host)
    }
  }
  for (const hosts of Object.values(out)) hosts.sort()
  return out
}

/** Whether new steps send a secret to a host the old ones did not: then the secrets must be typed again (the server's rule too). */
export function secretsMoved(old: SourceSignIn | null | undefined, next: SourceSignIn | null | undefined): boolean {
  if (!old) return !!next
  const before = secretHosts(old)
  const after = secretHosts(next)
  const sameNames = (old.secrets ?? []).join('\n') === (next?.secrets ?? []).join('\n')
  return !sameNames || Object.entries(after).some(([name, hosts]) => hosts.some((h) => !(before[name] ?? []).includes(h)))
}

/** The plain results, which a read may put in its path or body as {auth:name}. */
export const plainResults = (signIn: SourceSignIn | null | undefined): string[] =>
  (signIn?.steps ?? []).flatMap((s) => s.results.filter((r) => r.plain && r.name).map((r) => r.name))

/** A new step: a POST with a free name and one empty result to fill in. */
export function blankStep(steps: readonly SignInStep[]): SignInStep {
  let n = steps.length + 1
  while (steps.some((s) => s.name === `step-${n}`)) n++
  return { name: `step-${n}`, method: 'POST', url: '', body: '', fields: [], headers: [], results: [{ name: '', path: '' }], errors: [] }
}

/** The steps with the one at `index` moved by `by` (-1 up, 1 down); unchanged at either end. */
export function moveStep(steps: readonly SignInStep[], index: number, by: -1 | 1): SignInStep[] {
  const to = index + by
  const out = [...steps]
  if (to < 0 || to >= out.length) return out
  ;[out[index], out[to]] = [out[to]!, out[index]!]
  return out
}

/** The kind of box a secret is typed in: an email address shows as one, any other secret is masked. */
export const secretInputKind = (name: string): 'email' | 'password' => (/e-?mail|login|user/.test(name) ? 'email' : 'password')

/** What the steps still need, one sentence each. */
export function stepProblems(signIn: SourceSignIn): string[] {
  const out: string[] = []
  if (!signIn.secrets.length) out.push('Name at least one secret, such as email and password.')
  if (!signIn.steps.length || signIn.steps.length > SIGN_IN_MAX_STEPS) out.push(`A sign-in has 1 to ${SIGN_IN_MAX_STEPS} steps.`)
  for (const step of signIn.steps) {
    if (!/^https?:\/\/\S+$/.test(filledURL(signIn, step.url.trim()))) out.push(`The step ${step.name} needs its address, such as https://accounts.example.com/login.`)
    if ([...step.url.matchAll(PLACE)].some((m) => m[1] !== 'value')) out.push(`The step ${step.name} has a secret or a result in its address: put it in a field or a header.`)
    if (!step.results.length || step.results.some((r) => !r.name.trim() || !r.path.trim())) out.push(`The step ${step.name} keeps a result: give each one a name and where it is in the answer.`)
  }
  if (!signIn.send.some((p) => p.name.trim() && p.value.trim())) out.push('Name the header every read sends, such as Authorization: Bearer {step:access_token}.')
  return out
}

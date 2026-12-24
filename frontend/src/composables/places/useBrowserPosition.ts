import type { PositionAnswer, PositionProblem } from '../../types/places'

const TIMEOUT_MS = 15_000
const MAX_AGE_MS = 60_000
// GeolocationPositionError's codes.
const BY_CODE: Readonly<Record<number, PositionProblem>> = { 1: 'denied', 2: 'unavailable', 3: 'timeout' }

/** Asks the browser where it is, once and only when it is called. A page on plain HTTP is never told, so that is said before asking. */
export function useBrowserPosition(env: Pick<Window, 'isSecureContext' | 'navigator'> = window) {
  /** What already stands in the way, before anyone is asked. */
  const blocked = (): PositionProblem | null => {
    if (!env.isSecureContext) return 'insecure'
    return env.navigator.geolocation ? null : 'unsupported'
  }

  const ask = (): Promise<PositionAnswer> => {
    const problem = blocked()
    if (problem) return Promise.resolve({ ok: false, problem })
    return new Promise((resolve) => {
      env.navigator.geolocation.getCurrentPosition(
        ({ coords }) => resolve({ ok: true, point: { lat: coords.latitude, lon: coords.longitude } }),
        (err) => resolve({ ok: false, problem: BY_CODE[err.code] ?? 'unavailable' }),
        { enableHighAccuracy: true, timeout: TIMEOUT_MS, maximumAge: MAX_AGE_MS },
      )
    })
  }

  return { blocked, ask }
}

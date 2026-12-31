import { keepsOwnTime } from '../../domain/labCode'
import type { LabLibraryPart } from '../../types/lab'

const LOAD: Record<LabLibraryPart, () => Promise<{ default: string }>> = {
  clock: () => import('virtual:frame-library/clock'),
  scene: () => import('virtual:frame-library/scene'),
  effects: () => import('virtual:frame-library/effects'),
  land: () => import('virtual:frame-library/land'),
  space: () => import('virtual:frame-library/space'),
  city: () => import('virtual:frame-library/city'),
  craft: () => import('virtual:frame-library/craft'),
  physics: () => import('virtual:frame-library/physics'),
  flat: () => import('virtual:frame-library/flat'),
  code: () => import('virtual:frame-library/code'),
  inputs: () => import('virtual:frame-library/inputs'),
}
/** What in an experiment's code asks for a part. The effects draw with the scene's part, so they bring it, and the land, space, the city, the ships and vehicles and the physics are put among the effects; a city stands on the land. Their order is the order they run in. The clock,
 * which takes over the time of all that follows, is for every one but a code pad: that has its own Start and Stop, and its programs keep the real time. */
const ASKED: readonly [LabLibraryPart, Pick<RegExp, 'test'>][] = [
  ['clock', { test: (code) => !keepsOwnTime(code) }],
  ['scene', /\b(?:THREE|stage3d|OrbitControls|fx)\b/],
  ['effects', /\bfx\b|\bglow\b/],
  ['land', /\bfx\s*\.\s*(?:land|life|city)\b|\{[^}]*\b(?:land|life|city)\b[^}]*\}\s*=\s*fx\b/],
  ['space', /\bfx\s*\.\s*space\b|\{[^}]*\bspace\b[^}]*\}\s*=\s*fx\b/],
  ['city', /\bfx\s*\.\s*city\b|\{[^}]*\bcity\b[^}]*\}\s*=\s*fx\b/],
  ['craft', /\bfx\s*\.\s*(?:ship|vehicle)\b|\{[^}]*\b(?:ship|vehicle)\b[^}]*\}\s*=\s*fx\b/],
  ['physics', /\bfx\s*\.\s*world\b|\{[^}]*\bworld\b[^}]*\}\s*=\s*fx\b/],
  ['flat', /\b(?:stage2d|plot2d)\s*\(/],
  ['code', { test: keepsOwnTime }],
  // Any mention: a page that took the inputs under another name, or asks first whether they are there, was left without them.
  ['inputs', /\binputs\b/],
]

export const partsFor = (code: string): LabLibraryPart[] => ASKED.filter(([, asks]) => asks.test(code)).map(([part]) => part)

/** The library an experiment's frame is handed (ADR-0188): from this page's own files only, each part read when the first experiment that needs it is opened. */
export async function loadFrameLibrary(code: string): Promise<string> {
  const texts = await Promise.all(partsFor(code).map((part) => LOAD[part]()))
  return texts.map((t) => t.default).join('\n;\n')
}

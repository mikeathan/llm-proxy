import type { LabLibraryPart } from '../../types/lab'

const LOAD: Record<LabLibraryPart, () => Promise<{ default: string }>> = {
  clock: () => import('virtual:frame-library/clock'),
  scene: () => import('virtual:frame-library/scene'),
  effects: () => import('virtual:frame-library/effects'),
  city: () => import('virtual:frame-library/city'),
  physics: () => import('virtual:frame-library/physics'),
  code: () => import('virtual:frame-library/code'),
}
const CODEPAD = /\bcodepad\s*\(/
/** What in an experiment's code asks for a part. The effects draw with the scene's part, so they bring it, and the city and the physics are put among the effects. Their order is the order they run in. The clock,
 * which takes over the time of all that follows, is for every one but a code pad: that has its own Start and Stop, and its programs keep the real time. */
const ASKED: readonly [LabLibraryPart, Pick<RegExp, 'test'>][] = [
  ['clock', { test: (code) => !CODEPAD.test(code) }],
  ['scene', /\b(?:THREE|stage3d|OrbitControls|fx)\b/],
  ['effects', /\bfx\b|\bglow\b/],
  ['city', /\bfx\s*\.\s*city\b|\{[^}]*\bcity\b[^}]*\}\s*=\s*fx\b/],
  ['physics', /\bfx\s*\.\s*world\b|\{[^}]*\bworld\b[^}]*\}\s*=\s*fx\b/],
  ['code', CODEPAD],
]

export const partsFor = (code: string): LabLibraryPart[] => ASKED.filter(([, asks]) => asks.test(code)).map(([part]) => part)

/** The library an experiment's frame is handed (ADR-0188): from this page's own files only, each part read when the first experiment that needs it is opened. */
export async function loadFrameLibrary(code: string): Promise<string> {
  const texts = await Promise.all(partsFor(code).map((part) => LOAD[part]()))
  return texts.map((t) => t.default).join('\n;\n')
}

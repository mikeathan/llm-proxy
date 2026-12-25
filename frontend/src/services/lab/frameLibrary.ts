import type { LabLibraryPart } from '../../types/lab'

const LOAD: Record<LabLibraryPart, () => Promise<{ default: string }>> = {
  scene: () => import('virtual:frame-library/scene'),
  effects: () => import('virtual:frame-library/effects'),
  code: () => import('virtual:frame-library/code'),
}
/** What in an experiment's code asks for a part. The effects draw with the scene's part, so they bring it. Their order is the order they run in. */
const ASKED: readonly [LabLibraryPart, RegExp][] = [
  ['scene', /\b(?:THREE|stage3d|OrbitControls|fx)\b/],
  ['effects', /\bfx\b|\bglow\b/],
  ['code', /\bcodepad\s*\(/],
]
/** A frame that is handed a library is an experiment's; one that names no part gets this. */
const NONE = '// no library'

export const partsFor = (code: string): LabLibraryPart[] => ASKED.filter(([, asks]) => asks.test(code)).map(([part]) => part)

/** The library an experiment's frame is handed (ADR-0188): from this page's own files only, each part read when the first experiment that names it is played. */
export async function loadFrameLibrary(code: string): Promise<string> {
  const texts = await Promise.all(partsFor(code).map((part) => LOAD[part]()))
  return texts.map((t) => t.default).join('\n;\n') || NONE
}

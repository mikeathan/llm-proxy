import { CANVAS_CACHE_MAX, CANVAS_MAX_SOURCE, CANVAS_TOO_LARGE, sceneSkippedNote } from '../../constants/canvas'
import { svgImage } from './svgImage'
import { parseScene } from './scene'
import type { CanvasImage, CanvasKind } from '../../types/canvas'

// The one place a canvas becomes an image: SVG is parsed, Mermaid and three.js are loaded when first needed (their own chunks). The
// answer is remembered by kind, view and source (a small least-recently-used table), so a chat that redraws while it streams or a
// card that remounts does not draw the same picture twice.

const cache = new Map<string, CanvasImage>()

function remember(key: string, image: CanvasImage): CanvasImage {
  cache.set(key, image)
  if (cache.size > CANVAS_CACHE_MAX) cache.delete(cache.keys().next().value as string)
  return image
}

async function draw(kind: CanvasKind, source: string, turn: number): Promise<CanvasImage> {
  if (kind === 'svg') return svgImage(source)
  if (kind === 'mermaid') return (await import('./mermaidRender')).renderMermaid(source)
  const parsed = parseScene(source)
  if (!parsed.ok) return { ok: false, problem: parsed.problem }
  const image = (await import('./sceneRender')).renderScene(parsed.scene, turn)
  if (!image.ok || parsed.scene.skipped === 0) return image
  return { ...image, note: [sceneSkippedNote(parsed.scene.skipped), image.note].filter(Boolean).join(' ') }
}

/** The picture for one canvas. `turn` (degrees) only matters to a scene. */
export async function canvasImage(kind: CanvasKind, source: string, turn = 0): Promise<CanvasImage> {
  if (source.length > CANVAS_MAX_SOURCE) return { ok: false, problem: CANVAS_TOO_LARGE }
  const key = `${kind}|${kind === 'scene' ? turn : 0}|${source}`
  const hit = cache.get(key)
  if (hit) {
    cache.delete(key)
    return remember(key, hit)
  }
  const image = await draw(kind, source, turn)
  // A failure to load a library or a context is not kept, so a later try can succeed.
  return image.ok ? remember(key, image) : image
}

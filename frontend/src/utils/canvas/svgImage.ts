import { CANVAS_MAX_SOURCE, CANVAS_NOT_SVG, CANVAS_TOO_LARGE } from '../../constants/canvas'
import type { CanvasImage } from '../../types/canvas'

// Every canvas ends as an image address. SVG text is parsed (a parse error is refused), given a real pixel size, and put in a data
// address that an <img> draws. An SVG drawn by <img> runs no script and loads nothing from outside, so model-written markup is
// never inserted into the page and needs no sanitizer.

const SVG_NS = 'http://www.w3.org/2000/svg'
const DEFAULT_SIZE = 300

/** The viewBox's width and height, when it has them. */
function viewBoxSize(root: Element): { w: number; h: number } | null {
  const parts = (root.getAttribute('viewBox') ?? '').trim().split(/[\s,]+/).map(Number)
  const [, , w, h] = parts
  return parts.length === 4 && w! > 0 && h! > 0 ? { w: w!, h: h! } : null
}

const hasPixelSize = (v: string | null): boolean => !!v && /^\d+(\.\d+)?(px)?$/.test(v.trim())

/**
 * Markup whose tags arrive as entities (&lt;svg&gt;) with no raw "<" anywhere is turned back into markup, only for &lt; and &gt; (never a
 * full unescape): some models write it that way, and the file tool repairs the same case on write. Anything else is left as it is.
 */
export function repairEntitySvg(source: string): string {
  if (source.includes('<') || !/&lt;\s*(\?xml|svg)/i.test(source)) return source
  return source.replace(/&lt;/g, '<').replace(/&gt;/g, '>')
}

/** `trusted` is for a renderer's own output (Mermaid's SVG is larger than the text it came from), which the size limit on model input does not apply to. */
export function svgImage(source: string, trusted = false): CanvasImage {
  if (!trusted && source.length > CANVAS_MAX_SOURCE) return { ok: false, problem: CANVAS_TOO_LARGE }
  const doc = new DOMParser().parseFromString(repairEntitySvg(source).trim(), 'image/svg+xml')
  const root = doc.documentElement
  if (doc.getElementsByTagName('parsererror').length > 0 || root.localName !== 'svg') return { ok: false, problem: CANVAS_NOT_SVG }
  if (!root.getAttribute('xmlns')) root.setAttribute('xmlns', SVG_NS)
  // An <img> has no parent to take a size from: a percentage or a missing size becomes the viewBox's own.
  const box = viewBoxSize(root)
  if (!hasPixelSize(root.getAttribute('width'))) root.setAttribute('width', String(box?.w ?? DEFAULT_SIZE))
  if (!hasPixelSize(root.getAttribute('height'))) root.setAttribute('height', String(box?.h ?? DEFAULT_SIZE))
  const text = new XMLSerializer().serializeToString(root)
  return { ok: true, url: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(text)}` }
}

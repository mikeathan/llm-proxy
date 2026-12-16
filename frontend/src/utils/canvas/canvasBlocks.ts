import { CANVAS_FENCES } from '../../constants/canvas'
import type { CanvasKind, CanvasSegment } from '../../types/canvas'

// Splits a model reply into markdown and canvases. A canvas is a COMPLETE fenced block whose info word is svg, mermaid or scene
// (three or more backticks, closed by at least as many). A block still being streamed has no closing fence yet, so it stays
// markdown (shown as code) until it closes; a fence of any other language is left to markdown untouched. One pass, and each
// closing search starts after its opening line, so a long streamed reply costs a scan, not a rescan per fence.

const OPEN = /^ {0,3}(`{3,})[ \t]*([A-Za-z]+)[ \t]*$/
const closingFence = (ticks: number) => new RegExp(`^ {0,3}\`{${ticks},}[ \\t]*$`)

function findClose(lines: readonly string[], from: number, ticks: number): number {
  const close = closingFence(ticks)
  for (let n = from; n < lines.length; n++) if (close.test(lines[n]!)) return n
  return -1
}

/** Models often fence SVG as xml or html; such a block is a picture only when its body starts like one (raw, or entity-escaped). */
const SVG_START = /^\s*(<\?xml[^>]*>\s*)?(<!--[\s\S]*?-->\s*)?<svg[\s>/]/i
const ESCAPED_SVG_START = /^\s*&lt;\s*(\?xml|svg)/i
const MARKUP_WORDS = new Set(['xml', 'html'])

/** The kind a fence names, matched without case and never through the object prototype; `body` is what is inside the fence. */
function kindOfFence(word: string, body: string): CanvasKind | undefined {
  const w = word.toLowerCase()
  if (MARKUP_WORDS.has(w)) return SVG_START.test(body) || ESCAPED_SVG_START.test(body) ? 'svg' : undefined
  return CANVAS_FENCES.get(w)
}

const WRAPPED_REPLY = /^```(?:markdown|text)?\n([\s\S]*)\n```$/i

/** A whole reply wrapped in one markdown or text fence is that fence's content (some models do it); found before any block is looked for. */
export function unwrapReply(text: string): string {
  const match = WRAPPED_REPLY.exec(text.trim())
  return match?.[1] ? match[1] : text
}

export function splitCanvasBlocks(text: string): CanvasSegment[] {
  const lines = text.split('\n')
  const out: CanvasSegment[] = []
  let prose: string[] = []
  const flush = () => {
    if (prose.length) out.push({ type: 'markdown', text: prose.join('\n') })
    prose = []
  }
  let i = 0
  while (i < lines.length) {
    const open = OPEN.exec(lines[i]!)
    if (!open) {
      prose.push(lines[i]!)
      i++
      continue
    }
    const close = findClose(lines, i + 1, open[1]!.length)
    const body = close > i ? lines.slice(i + 1, close).join('\n') : ''
    const kind = close > i ? kindOfFence(open[2]!, body) : undefined
    if (kind && close > i) {
      flush()
      out.push({ type: 'canvas', kind, source: body.trim() })
      i = close + 1
      continue
    }
    // Any other fence (or an unclosed one) is copied through whole, so a svg-looking line inside it is not taken for a canvas.
    const stop = close < 0 ? lines.length - 1 : close
    prose.push(...lines.slice(i, stop + 1))
    i = stop + 1
  }
  flush()
  return out
}

/** True when the reply holds at least one canvas fence, so a plain reply skips the split. */
export const hasCanvas = (text: string): boolean => /`{3,}[ \t]*(svg|mermaid|scene|xml|html)[ \t]*$/im.test(text)

/** What a workspace file draws as, from its name: .svg, .mmd / .mermaid, .scene.json. Anything else is not a canvas. */
export function canvasKindOfFile(name: string): CanvasKind | null {
  const n = name.toLowerCase()
  if (n.endsWith('.svg')) return 'svg'
  if (n.endsWith('.mmd') || n.endsWith('.mermaid')) return 'mermaid'
  if (n.endsWith('.scene.json')) return 'scene'
  return null
}

const IMAGE_EXTENSIONS = ['.png', '.jpg', '.jpeg', '.gif', '.webp', '.avif', '.bmp', '.ico']

/** True for a raster image file the server serves raw (the server's table also lists .svg, which is a canvas here and still text to edit). */
/** The pictures a dashboard image card accepts (the server keeps the same list: `ImageSuffixes` in core/dashboard); svg is its own kind. */
const PINNABLE_IMAGE_EXTENSIONS = ['.png', '.jpg', '.jpeg', '.gif', '.webp']
export const isPinnableImageFile = (name: string): boolean => PINNABLE_IMAGE_EXTENSIONS.some((e) => name.toLowerCase().endsWith(e))
export const isRasterImageFile = (name: string): boolean => IMAGE_EXTENSIONS.some((e) => name.toLowerCase().endsWith(e))

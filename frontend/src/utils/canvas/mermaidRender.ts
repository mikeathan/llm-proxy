import { CANVAS_MAX_SOURCE, CANVAS_MERMAID_FAILED, CANVAS_TOO_LARGE } from '../../constants/canvas'
import { svgImage } from './svgImage'
import type { CanvasImage } from '../../types/canvas'

// Mermaid is large, so it is fetched when the first diagram appears and set up once. Diagrams are drawn one at a time (it measures text
// in the page) and each drawing is turned into an image by svgImage, so nothing it makes is inserted into the page.

const FONT = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif'
type Mermaid = (typeof import('mermaid'))['default']

let loading: Promise<Mermaid> | null = null
function mermaidReady(): Promise<Mermaid> {
  loading ??= import('mermaid').then(({ default: mermaid }) => {
    // strict: no click handlers or script in labels; plain-SVG labels (no foreignObject), which an <img> draws; a font an image can use.
    mermaid.initialize({
      startOnLoad: false, securityLevel: 'strict', theme: 'default', fontFamily: FONT, suppressErrorRendering: true,
      htmlLabels: false, flowchart: { htmlLabels: false },
    })
    return mermaid
  })
  return loading
}

let queue: Promise<unknown> = Promise.resolve()
let counter = 0

export function renderMermaid(source: string): Promise<CanvasImage> {
  if (source.length > CANVAS_MAX_SOURCE) return Promise.resolve({ ok: false, problem: CANVAS_TOO_LARGE })
  const run = async (): Promise<CanvasImage> => {
    try {
      const mermaid = await mermaidReady()
      await mermaid.parse(source)
      const { svg } = await mermaid.render(`canvas-mermaid-${++counter}`, source)
      return svgImage(svg, true)
    } catch {
      return { ok: false, problem: CANVAS_MERMAID_FAILED }
    }
  }
  const next = queue.then(run, run)
  queue = next
  return next
}

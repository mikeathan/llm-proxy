import type { LabOfferedPicture, LabPictureHost } from '../../types/lab/frame'

// The picture of an experiment (ADR-0206): the page round the frame asks for it, and only then it goes out, as an image. A stage says how its canvas is drawn, since one of
// three.js is empty again once the browser has shown it: it is drawn and read in one go. A page with a canvas of its own hands over the largest as it stands.

const SMALLEST = 32
/** The most characters that are sent (LAB_PICTURE_MAX in the page's constants): past it the picture goes as a JPEG. */
const MOST = 12_000_000
const JPEG = 0.9

const host = globalThis as LabPictureHost
const sizeOf = (c: HTMLCanvasElement) => (c.isConnected && c.clientWidth >= SMALLEST && c.clientHeight >= SMALLEST ? c.clientWidth * c.clientHeight : 0)

/** A stage tells of its canvas; `draw` draws it now, and says no while there is nothing to draw yet. */
export function offerPicture(canvas: HTMLCanvasElement, draw: () => boolean) {
  ;(host.labPictures ??= []).push({ canvas, draw })
}

/** The largest canvas that can be read, drawn anew where its stage says how. */
function largest(): HTMLCanvasElement | null {
  const offered = host.labPictures ?? []
  const all: LabOfferedPicture[] = [...offered, ...[...document.querySelectorAll('canvas')].filter((c) => !offered.some((o) => o.canvas === c)).map((canvas) => ({ canvas, draw: () => canvas.width > 0 && canvas.height > 0 }))]
  const [best] = all.filter((o) => sizeOf(o.canvas)).sort((a, b) => sizeOf(b.canvas) - sizeOf(a.canvas))
  return best?.draw() ? best.canvas : null
}

/** The picture as an address, no wider than `width` (0: as it is), on the ground of the page; '' where there is none. */
export function pictureNow(width: number): string {
  try {
    const canvas = largest()
    if (!canvas) return ''
    const scale = width > 0 ? Math.min(1, width / canvas.width) : 1
    const out = document.createElement('canvas')
    out.width = Math.max(1, Math.round(canvas.width * scale))
    out.height = Math.max(1, Math.round(canvas.height * scale))
    const ctx = out.getContext('2d')!
    ctx.fillStyle = getComputedStyle(document.documentElement).getPropertyValue('--bg').trim() || '#ffffff'
    ctx.fillRect(0, 0, out.width, out.height)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(canvas, 0, 0, out.width, out.height)
    const url = out.toDataURL('image/png')
    return url.length <= MOST ? url : out.toDataURL('image/jpeg', JPEG)
  } catch {
    return ''
  }
}

export function answerPictures() {
  window.addEventListener('message', (e: MessageEvent) => {
    const said = e.data as { type?: string; ask?: unknown; width?: unknown } | null
    if (e.source !== window.parent || said?.type !== 'lab-picture' || typeof said.ask !== 'number') return
    window.parent.postMessage({ type: 'lab-picture', ask: said.ask, url: pictureNow(typeof said.width === 'number' ? said.width : 0) }, '*')
  })
}

import { CANVAS_FILE_SUFFIX, CANVAS_PNG_SCALE } from '../../constants/canvas'
import type { CanvasExportFormat, CanvasKind, ExportedFile } from '../../types/canvas'
import { parseScene } from './scene'

// A canvas as a file: its source (text that can be loaded again), a PNG of a drawing, or a model of a scene. The model exporters ship with three.js and are
// fetched only when one is used (the build already holds a large chunk). A scene is exported from a fresh world at the start of its motion, without
// its labels (a label is a picture of words, not a solid) and without the ground and lights, which are staging.


const BASE: Readonly<Record<CanvasKind, string>> = { scene: 'scene', svg: 'drawing', mermaid: 'diagram' }
const named = (kind: CanvasKind, ext: string): string => `${BASE[kind]}.${ext}`

/** The picture as a PNG: drawn from its own address (an SVG that holds no foreign content draws without tainting the canvas), twice its size, on white as a drawing's paper is. */
async function rasterize(url: string): Promise<Blob> {
  const img = new Image()
  img.src = url
  await img.decode()
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round((img.naturalWidth || 300) * CANVAS_PNG_SCALE))
  canvas.height = Math.max(1, Math.round((img.naturalHeight || 300) * CANVAS_PNG_SCALE))
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('no canvas')
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('no png'))), 'image/png'))
}

async function exportScene(source: string, format: 'glb' | 'obj' | 'stl'): Promise<Blob> {
  const parsed = parseScene(source)
  if (!parsed.ok) throw new Error(parsed.problem)
  // sceneWorld brings all of three.js: loaded here, when a scene is exported, never with the page (this module sits in
  // the chat's static graph through CanvasView).
  const { buildWorld } = await import('./sceneWorld')
  const built = buildWorld(parsed.scene)
  try {
    built.pose(0)
    const labels: { removeFromParent(): void }[] = []
    built.root.traverse((n) => { if ('isSprite' in n) labels.push(n) })
    labels.forEach((l) => l.removeFromParent())
    built.root.updateMatrixWorld(true)
    if (format === 'glb') {
      const { GLTFExporter } = await import('three/examples/jsm/exporters/GLTFExporter.js')
      const data = (await new GLTFExporter().parseAsync(built.root, { binary: true })) as ArrayBuffer
      return new Blob([data], { type: 'model/gltf-binary' })
    }
    if (format === 'obj') {
      const { OBJExporter } = await import('three/examples/jsm/exporters/OBJExporter.js')
      return new Blob([new OBJExporter().parse(built.root)], { type: 'text/plain' })
    }
    const { STLExporter } = await import('three/examples/jsm/exporters/STLExporter.js')
    return new Blob([new STLExporter().parse(built.root, { binary: true })], { type: 'model/stl' })
  } finally {
    built.dispose()
  }
}

/** The file for `format`: the source as it was written, a PNG of the picture at `imageUrl`, or a model of the scene. Rejects when it cannot be made. */
export async function exportCanvas(kind: CanvasKind, source: string, format: CanvasExportFormat, imageUrl: string): Promise<ExportedFile> {
  switch (format) {
    case 'source': return { blob: new Blob([source], { type: 'text/plain' }), filename: `${BASE[kind]}${CANVAS_FILE_SUFFIX[kind]}` }
    case 'png': return { blob: await rasterize(imageUrl), filename: named(kind, 'png') }
    default: return { blob: await exportScene(source, format), filename: named(kind, format) }
  }
}

/** Offers a file to the browser to save. */
export function saveFile({ blob, filename }: ExportedFile): void {
  const href = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = href
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(href))
}

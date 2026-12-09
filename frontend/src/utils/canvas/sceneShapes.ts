import { BoxGeometry, BufferGeometry, CanvasTexture, CatmullRomCurve3, ConeGeometry, CylinderGeometry, ExtrudeGeometry, LatheGeometry, PlaneGeometry, Shape, SphereGeometry, Sprite, SpriteMaterial, SRGBColorSpace, TorusGeometry, TubeGeometry, Vector2, Vector3 } from 'three'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import type { SceneObject } from '../../types/canvas'

// How each shape of a checked scene becomes geometry, and how a label becomes a sprite. The solids are drawn from numbers the parser has already
// bounded; a builder that three.js still refuses (a degenerate outline) answers null, and the solid is simply not drawn.

/** How round a solid is drawn. A crowded scene keeps the coarse counts: a shadow pass over hundreds of fine solids is too much for a phone. */
export interface Detail { round: number; sphere: [number, number]; side: number; torus: [number, number]; curve: number }
export const FINE: Detail = { round: 4, sphere: [64, 32], side: 64, torus: [32, 96], curve: 8 }
export const COARSE: Detail = { round: 0, sphere: [32, 16], side: 32, torus: [16, 48], curve: 4 }

const LABEL_FONT = 64
const LABEL_PAD = 24
const LABEL_MAX_WIDTH = 2048

function box(o: SceneObject, d: Detail): BufferGeometry {
  const [x, y, z] = o.size
  // A box has softened edges that catch the light; the radius is a small part of its thinnest side, so a slab stays a slab.
  return d.round ? new RoundedBoxGeometry(x, y, z, d.round, 0.08 * Math.min(x, y, z)) : new BoxGeometry(x, y, z)
}

/** An outline [x, z] on the ground, lifted `depth` up. The shape is drawn in x and -z, then stood up, so its points read as ground positions. */
function extrude(o: SceneObject): BufferGeometry {
  const shape = new Shape((o.points ?? []).map(([x, z]) => new Vector2(x as number, -(z as number))))
  const geometry = new ExtrudeGeometry(shape, { depth: o.depth ?? 1, bevelEnabled: false })
  geometry.rotateX(-Math.PI / 2)
  return geometry
}

function tube(o: SceneObject, d: Detail): BufferGeometry {
  const curve = new CatmullRomCurve3((o.points ?? []).map(([x, y, z]) => new Vector3(x, y, z)))
  return new TubeGeometry(curve, Math.min((o.points?.length ?? 2) * d.curve, 256), o.radius ?? 0.1, 8, false)
}

/** The geometry of a solid, or null when there is none to draw (a group, a label, or a shape three.js refused). */
export function geometryOf(o: SceneObject, d: Detail): BufferGeometry | null {
  const [x, y] = o.size
  try {
    switch (o.shape) {
      case 'box': return box(o, d)
      case 'sphere': return new SphereGeometry(x / 2, d.sphere[0], d.sphere[1])
      case 'cylinder': return new CylinderGeometry(x / 2, x / 2, y, d.side)
      case 'cone': return new ConeGeometry(x / 2, y, d.side)
      case 'torus': return new TorusGeometry(x / 2, Math.min(y / 2, x / 8), d.torus[0], d.torus[1])
      case 'plane': return new PlaneGeometry(x, y)
      case 'wedge': return new CylinderGeometry(x / 2, x / 2, y, d.side, 1, false, o.arc?.[0] ?? 0, o.arc?.[1] ?? Math.PI * 2)
      case 'extrude': return extrude(o)
      case 'lathe': return new LatheGeometry((o.points ?? []).map(([r, h]) => new Vector2(r as number, h as number)), d.side)
      case 'tube': return tube(o, d)
      default: return null
    }
  } catch {
    return null
  }
}

/** A label: its words drawn on a canvas, shown as a sprite that always faces the camera, `height` tall. No font is fetched: the browser's own sans-serif. */
export function labelOf(o: SceneObject): { sprite: Sprite; parts: { dispose(): void }[] } {
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  const font = `${LABEL_FONT}px sans-serif`
  const width = Math.min(Math.ceil((ctx ? (ctx.font = font, ctx.measureText(o.text ?? '').width) : (o.text ?? '').length * LABEL_FONT * 0.55) + LABEL_PAD * 2), LABEL_MAX_WIDTH)
  const height = LABEL_FONT + LABEL_PAD * 2
  canvas.width = width
  canvas.height = height
  if (ctx) {
    ctx.font = font
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.lineJoin = 'round'
    ctx.lineWidth = 10
    ctx.strokeStyle = 'rgba(0,0,0,0.55)'
    ctx.fillStyle = o.color
    ctx.strokeText(o.text ?? '', width / 2, height / 2, width - LABEL_PAD)
    ctx.fillText(o.text ?? '', width / 2, height / 2, width - LABEL_PAD)
  }
  const texture = new CanvasTexture(canvas)
  texture.colorSpace = SRGBColorSpace
  const material = new SpriteMaterial({ map: texture, transparent: true, depthWrite: false, toneMapped: false })
  const sprite = new Sprite(material)
  const letters = o.size[0]
  sprite.scale.set(letters * (width / LABEL_FONT) * 0.75, letters * (height / LABEL_FONT) * 0.75, 1)
  return { sprite, parts: [texture, material] }
}

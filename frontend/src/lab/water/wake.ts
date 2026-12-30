import { BufferAttribute, BufferGeometry, DoubleSide, Mesh, MeshBasicMaterial } from 'three'
import { noisePicture } from '../looks/noise'
import { particles } from '../looks/particles'
import type { LabStage } from '../../types/lab'

// White water behind what floats and moves (ADR-0207): a ribbon along where it has been, which widens and fades, and spray at its bow when it is fast. The
// water's own foam lies on a grid too coarse for a boat on a wide sea.

const POINTS = 48
/** How long the white water lasts, in seconds, and how fast it spreads to the sides, in widths of the boat a second. */
const LASTS = 6
const SPREADS = 0.22
/** Over the water by this share of the boat's width: under it the swell between two points would cut it off. */
const OVER = 0.04
/** Lengths of itself a second from which it throws spray. */
const FAST = 0.35

interface Point { x: number; z: number; sx: number; sz: number; age: number; strong: number; along: number }

export function wakeOf(stage: LabStage, surface: (x: number, z: number) => number, size: { long: number; wide: number }) {
  const geometry = new BufferGeometry()
  // Three across: thickest along its middle, and nothing at its edges.
  const position = new BufferAttribute(new Float32Array(POINTS * 9), 3)
  const colour = new BufferAttribute(new Float32Array(POINTS * 12), 4)
  const uv = new BufferAttribute(new Float32Array(POINTS * 6), 2)
  geometry.setAttribute('position', position)
  geometry.setAttribute('color', colour)
  geometry.setAttribute('uv', uv)
  geometry.setIndex(Array.from({ length: POINTS - 1 }, (_p, i) => [0, 1].flatMap((k) => [3 * i + k, 3 * i + k + 1, 3 * i + k + 3, 3 * i + k + 1, 3 * i + k + 4, 3 * i + k + 3])).flat())
  geometry.setDrawRange(0, 0)
  // Nearer than the water (effects.ts), which it lies on.
  const material = new MeshBasicMaterial({ color: '#eef6f8', vertexColors: true, transparent: true, depthWrite: false, side: DoubleSide, alphaMap: noisePicture(), polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -32 })
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.renderOrder = 2
  // Neither framed nor measured.
  mesh.userData.backdrop = true
  stage.scene.add(mesh)

  let points: Point[] = []
  let run = 0
  let spray: ReturnType<typeof particles> | null = null
  const draw = () => {
    points.forEach((p, i) => {
      const wide = size.wide * (0.4 + SPREADS * p.age)
      const fade = p.strong * Math.max(0, 1 - p.age / LASTS)
      for (const side of [0, 1, 2]) {
        const off = (side - 1) * wide
        const [x, z] = [p.x + p.sx * off, p.z + p.sz * off]
        position.setXYZ(3 * i + side, x, surface(x, z) + size.wide * OVER, z)
        colour.setXYZW(3 * i + side, 1, 1, 1, side === 1 ? fade : 0)
        uv.setXY(3 * i + side, p.along / (size.wide * 3), side / 2)
      }
    })
    for (const a of [position, colour, uv]) a.needsUpdate = true
    geometry.setDrawRange(0, Math.max(0, points.length - 1) * 12)
  }
  return {
    mesh,
    /** `ahead` is the way its bow points; `speed` in the scene's units a second. */
    step(dt: number, x: number, z: number, aheadX: number, aheadZ: number, speed: number) {
      for (const p of points) p.age += dt
      points = points.filter((p) => p.age < LASTS)
      const [bx, bz] = [x - aheadX * size.long * 0.45, z - aheadZ * size.long * 0.45]
      const last = points[points.length - 1]
      const far = last ? Math.hypot(bx - last.x, bz - last.z) : Infinity
      const strong = Math.min(1, (speed / size.long) * 2)
      if (strong > 0.02 && far > size.long / 6) {
        run += last ? far : 0
        points.push({ x: bx, z: bz, sx: -aheadZ, sz: aheadX, age: 0, strong, along: run })
        if (points.length > POINTS) points.shift()
      }
      if (speed > size.long * FAST) {
        spray ??= particles(stage, { kind: 'spray', max: 200 })
        const [fx, fz] = [x + aheadX * size.long * 0.45, z + aheadZ * size.long * 0.45]
        spray.emit({ position: [fx, surface(fx, fz), fz], velocity: [aheadX * speed * 0.3, size.wide * 1.5, aheadZ * speed * 0.3], count: 1, spread: size.wide * 0.3, scatter: size.wide * 0.6, life: 0.9, size: size.wide * 0.08 })
      }
      draw()
    },
    clear() { points = []; spray?.clear(); draw() },
  }
}

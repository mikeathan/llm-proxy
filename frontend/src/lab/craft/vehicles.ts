import { CylinderGeometry, ExtrudeGeometry, Group, Mesh, Shape, TorusGeometry } from 'three'
import { bar, block, joined, paint, put } from './craftParts'
import type { LabStage, LabVehicleOptions } from '../../types/lab'

// Road vehicles (ADR-0207), with bodies cut from their side view and rounded, glass, lamps, mirrors and wheels with hubs. In metres; the front points along
// +x and the wheels stand on y = 0. Each wheel is a mesh of its own, for a page to turn.

/** Length, width, height and the radius of a wheel. */
export const VEHICLES = { car: [4.4, 1.8, 1.45, 0.34], truck: [9, 2.5, 3.4, 0.52], bus: [11.5, 2.55, 3.1, 0.5] } as const

const paints = (body: string) => ({
  skin: paint(body, { metalness: 0.35, roughness: 0.3 }), glass: paint('#14222e', { roughness: 0.08, metalness: 0.6 }), dark: paint('#1d1f22', { roughness: 0.8 }),
  tyre: paint('#111214', { roughness: 0.95 }), steel: paint('#b9c0c6', { metalness: 0.8, roughness: 0.25 }), lamp: paint('#fff3c8', { roughness: 0.2 }), tail: paint('#c3211a', { roughness: 0.3 }),
  load: paint('#d9dde0'),
})
type Paints = ReturnType<typeof paints>

/** A solid cut from its side view (x along, y up), so wide, its edges rounded. */
function profile(points: readonly (readonly [number, number])[], wide: number, round: number) {
  const shape = new Shape()
  points.forEach(([x, y], i) => (i ? shape.lineTo(x, y) : shape.moveTo(x, y)))
  const deep = Math.max(0.01, wide - 2 * round)
  return new ExtrudeGeometry(shape, { depth: deep, bevelEnabled: true, bevelThickness: round, bevelSize: round, bevelOffset: -round, bevelSegments: 4, curveSegments: 8 }).translate(0, 0, -deep / 2)
}

/** Lamps, bumpers and mirrors, at the front and the back of a body. */
function trimmings(group: Group, own: Paints, front: number, back: number, wide: number, low: number, mirrors: readonly [number, number]) {
  for (const s of [-1, 1]) {
    block(group, own.lamp, [0.08, 0.14, wide * 0.17], front, low + 0.2, s * wide * 0.31)
    block(group, own.tail, [0.08, 0.16, wide * 0.14], back, low + 0.24, s * wide * 0.33)
    const [x, y] = mirrors
    block(group, own.dark, [0.06, 0.04, 0.22], x, y, s * (wide / 2 + 0.08))
    block(group, own.skin, [0.1, 0.18, 0.16], x, y - 0.06, s * (wide / 2 + 0.22))
  }
  block(group, own.dark, [0.16, 0.2, wide * 0.96], front - 0.04, low - 0.02)
  block(group, own.dark, [0.16, 0.2, wide * 0.94], back + 0.04, low - 0.03)
}

const BODIES: Record<keyof typeof VEHICLES, (group: Group, own: Paints) => void> = {
  car(group, own) {
    const [long, wide, tall, round] = VEHICLES.car
    const [l, low] = [long / 2, round * 0.75]
    put(group, profile([[-l, low], [l, low], [l, 0.66], [l - 0.12, 0.76], [l - 1.25, 0.9], [-l + 0.75, 0.94], [-l + 0.05, 0.86]], wide, 0.14), own.skin)
    put(group, profile([[-l + 0.55, 0.88], [l - 1.2, 0.86], [l - 2.0, tall - 0.05], [-l + 1.35, tall - 0.02]], wide * 0.88, 0.1), own.glass)
    put(group, profile([[-l + 1.3, tall - 0.08], [l - 2.02, tall - 0.11], [l - 2.15, tall + 0.02], [-l + 1.42, tall + 0.04]], wide * 0.9, 0.05), own.skin)
    // The pillars lie along the glass: one in its middle, and one up each slope, the windscreen's and the rear window's.
    for (const s of [-1, 1]) {
      const z = s * wide * 0.441
      block(group, own.skin, [0.07, 0.5, 0.05], -0.25, 0.9, z)
      bar(group, own.skin, 0.035, [l - 1.2, 0.87, z], [l - 2.03, tall - 0.06, z])
      bar(group, own.skin, 0.035, [-l + 0.57, 0.89, z], [-l + 1.36, tall - 0.04, z])
    }
    for (const s of [-1, 1]) for (const x of [-0.45, 0.5]) block(group, own.steel, [0.18, 0.04, 0.03], x, 0.74, s * (wide / 2 + 0.005))
    block(group, own.dark, [0.06, 0.16, wide * 0.4], l - 0.01, 0.46)
    trimmings(group, own, l, -l, wide, low + 0.06, [l - 1.35, 0.98])
  },
  bus(group, own) {
    const [long, wide, tall, round] = VEHICLES.bus
    const [l, low] = [long / 2, round * 0.7]
    put(group, profile([[-l, low], [l, low], [l, tall - 0.55], [l - 0.18, tall], [-l + 0.12, tall]], wide, 0.18), own.skin)
    for (let i = 0; i < 9; i++) for (const s of [-1, 1]) block(group, own.glass, [0.95, 0.9, 0.04], -l + 0.95 + i * 1.12, 1.6, s * (wide / 2 + 0.005))
    block(group, own.glass, [0.06, 1.35, wide * 0.86], l + 0.005, 1.15)
    block(group, own.glass, [0.06, 0.8, wide * 0.8], -l - 0.006, 1.65)
    for (const x of [l - 1.0, -0.6]) block(group, own.dark, [0.85, 2.0, 0.045], x, low + 0.1, wide / 2 + 0.012)
    block(group, own.dark, [0.07, 0.3, wide * 0.6], l + 0.012, tall - 0.5)
    block(group, own.load, [3.2, 0.2, wide * 0.6], -1, tall - 0.02)
    trimmings(group, own, l + 0.01, -l - 0.01, wide, low + 0.1, [l - 0.25, 2.3])
  },
  truck(group, own) {
    const [long, wide, tall, round] = VEHICLES.truck
    const [l, low] = [long / 2, round * 0.95]
    block(group, own.dark, [long * 0.97, 0.26, wide * 0.5], -0.05, low)
    put(group, profile([[-l, low + 0.3], [l - 2.6, low + 0.3], [l - 2.6, tall], [-l, tall]], wide, 0.06), own.load)
    for (let i = 1; i < 9; i++) for (const s of [-1, 1]) block(group, own.steel, [0.05, tall - low - 0.5, 0.03], -l + i * 0.7, low + 0.4, s * (wide / 2 + 0.008))
    put(group, profile([[l - 2.4, low + 0.1], [l, low + 0.1], [l, 1.85], [l - 0.35, 2.85], [l - 2.4, 2.85]], wide * 0.96, 0.16), own.skin)
    put(group, profile([[l - 1.35, 1.9], [l - 0.02, 1.9], [l - 0.33, 2.68], [l - 1.35, 2.68]], wide * 0.975, 0.03), own.glass)
    block(group, own.dark, [0.06, 0.55, wide * 0.62], l + 0.008, low + 0.42)
    for (const s of [-1, 1]) { put(group, new CylinderGeometry(0.3, 0.3, 1.1, 14).rotateZ(Math.PI / 2), own.steel, 0.4, low - 0.05, s * wide * 0.33); block(group, own.dark, [2.9, 0.1, 0.45], -l + 1.55, round * 2 + 0.04, s * wide * 0.4) }
    trimmings(group, own, l + 0.01, -l - 0.02, wide, low + 0.14, [l - 0.45, 2.35])
  },
}

export function vehicle(stage: LabStage, options: LabVehicleOptions = {}): Group {
  const kind = options.kind && options.kind in VEHICLES ? options.kind : 'car'
  const [long, wide, , round] = VEHICLES[kind]
  const own = paints(kind === 'bus' ? '#d9a013' : '#b8342b')
  if (options.color !== undefined) own.skin.color.set(options.color)
  const parts = new Group()
  BODIES[kind](parts, own)
  const group = joined(parts, [own.skin, own.load])
  const thick = wide * 0.13
  const tyre = new CylinderGeometry(round, round, thick, 24).rotateX(Math.PI / 2)
  const axles = kind === 'truck' ? [0.36, -0.24, -0.37] : [0.32, -0.32]
  group.userData.wheels = axles.flatMap((x) => [-1, 1].map((s) => {
    const wheel = put(group, tyre, own.tyre, long * x, round, s * (wide * 0.45))
    const hub = new Mesh(new CylinderGeometry(round * 0.55, round * 0.55, thick * 1.08, 16).rotateX(Math.PI / 2), own.steel)
    const cross = new Mesh(new TorusGeometry(round * 0.3, round * 0.07, 6, 5), own.dark)
    cross.position.z = s * thick * 0.56
    // The tyre is all of a wheel a world needs.
    hub.userData.unsolid = cross.userData.unsolid = true
    wheel.add(hub, cross)
    return wheel
  }))
  stage.scene.add(group)
  return group
}

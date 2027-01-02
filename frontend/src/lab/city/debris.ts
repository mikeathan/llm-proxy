import { BoxGeometry, Color, Euler, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Vector3 } from 'three'
import type { CitySolid, SlabPlace } from '../../types/lab/city'
import type { LabLoose, LabLooseHandle } from '../../types/lab/physics'

// Pieces of houses that come down (ADR-0193): only in a scene with a world, which moves them. What is left of the house and its rubble are the city's own.

const MOST = 400
const PER_HOUSE = 7
/** What a piece is where the house says nothing of itself, and the plaster dust that lies on all of them. */
const COLOURS = ['#8d8278', '#6f675e', '#a2968a', '#7a5646', '#5a544d']
const DUST = new Color('#8d857a')
/** How much of its own colour the dust takes from a piece. */
const DUSTED = 0.3

/** The colour of one piece of a house that came down: of each six, three are of its walls, two of its roof and one is what was inside. */
export function pieceColour(into: Color, paint: { wall: number; roof: number } | undefined, n: number): Color {
  if (!paint) return into.set(COLOURS[n % COLOURS.length]!)
  if (n % 6 === 5) return into.copy(DUST).multiplyScalar(0.7)
  return into.setHex(n % 6 < 3 ? paint.wall : paint.roof).lerp(DUST, DUSTED).multiplyScalar(0.8 + 0.2 * ((n * 0.618) % 1))
}
const NONE = new Matrix4().makeScale(0, 0, 0)

/** The mesh stands in the city's group, which works in metres. `chance` begins the same row of chances anew. */
export function debrisOf(chance: () => () => number) {
  const mesh = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial({ roughness: 1 }), MOST)
  const paint = new Color()
  for (let i = 0; i < MOST; i++) { mesh.setMatrixAt(i, NONE); mesh.setColorAt(i, paint.set(COLOURS[i % COLOURS.length]!)) }
  mesh.visible = false
  let random = chance()
  let lentOut: LabLooseHandle[] = []
  return {
    mesh,
    /** Throws pieces off the walls of a house, in metres, away from a place. `foot` is how high the house stands. */
    throwFrom(house: { x: number; z: number; width: number; depth: number; height: number; turn: number }, from: { x: number; z: number }, hard: number, lend: (spec: LabLoose) => LabLooseHandle | null, foot = 0, colours?: { wall: number; roof: number }) {
      for (let n = 0; n < PER_HOUSE && lentOut.length < MOST; n++) {
        const i = lentOut.length
        const size = new Vector3(1.2 + 3 * random(), 0.6 + 1.6 * random(), 0.8 + 2 * random())
        // Out of the middle of a side, clear of the wall: inside it the wall would throw it out by itself.
        const side = Math.floor(random() * 4)
        const across = random() - 0.5
        const off = size.length() / 2 + 0.2
        const [u, v] = side < 2 ? [(side ? 1 : -1) * (house.width / 2 + off), across * house.depth] : [across * house.width, (side > 2 ? 1 : -1) * (house.depth / 2 + off)]
        const [c, s] = [Math.cos(house.turn), Math.sin(house.turn)]
        const out = new Vector3(u * c + v * s, 0, -u * s + v * c)
        const at = new Vector3(house.x, foot + Math.max(size.y, house.height * (0.25 + 0.7 * random())), house.z).add(out)
        const away = new Vector3(at.x - from.x, 0, at.z - from.z).normalize().multiplyScalar(4 + 14 * hard * random()).add(out.normalize().multiplyScalar(4)).setY(6 * hard * random())
        const m = new Matrix4()
        const start = new Quaternion().setFromAxisAngle(new Vector3(0, 1, 0), house.turn)
        const [p, q] = [at.clone(), start.clone()]
        const lent = lend({
          material: i % 5 === 3 ? 'brick' : 'concrete', size, speed: away, spin: new Vector3(random() - 0.5, random() - 0.5, random() - 0.5).multiplyScalar(5),
          read(to, turn) { to.copy(p); turn.copy(q) },
          write(to, turn) { p.copy(to); q.copy(turn); mesh.setMatrixAt(i, m.compose(p, q, size)); mesh.instanceMatrix.needsUpdate = true },
        })
        if (!lent) return
        lentOut.push(lent)
        mesh.setColorAt(i, pieceColour(paint, colours, n))
        mesh.instanceColor!.needsUpdate = true
        mesh.setMatrixAt(i, m.compose(p, q, size))
        mesh.visible = mesh.instanceMatrix.needsUpdate = true
      }
    },
    reset() {
      // The same houses throw the same pieces the next time.
      random = chance()
      lentOut.forEach((lent, i) => { lent.back(); mesh.setMatrixAt(i, NONE) })
      lentOut = []
      mesh.visible = false
    },
  }
}

/** The shape of a slab against its length, and how high its middle lies. */
export const SLAB = { thick: 0.25, deep: 0.65, lies: 0.12 }
/** In metres: the longest slab, and the least of one, which grows by so much with each metre of the house's height; and its share of the house's narrower side. */
const [LONGEST, LEAST, TALLER, SHARE] = [14, 2.5, 0.06, 0.45]
/** They lie spread evenly round the middle, by this turn from one to the next, out to so much of the house's width. */
const [TURN, OUT] = [2.4, 0.8]

/** Where the broken walls and floors of a house come to lie: `n` slabs, by a number of its own so that no two heaps are alike. Worked out once, as it begins to
 * fall: whether each lies within the walls is too much to ask in every picture. */
export function slabsOf(s: Pick<CitySolid, 'x' | 'z' | 'width' | 'depth' | 'height'>, own: number, n: number, inside: (x: number, z: number) => boolean): SlabPlace[] {
  const long = Math.min(LONGEST, Math.max(LEAST + s.height * TALLER, Math.min(s.width, s.depth) * SHARE))
  return Array.from({ length: n }, (_v, r) => {
    const [a, off] = [r * TURN + own, Math.sqrt((r + 0.5) / n) * OUT]
    const [x, z] = [s.x + Math.cos(a) * off * s.width, s.z + Math.sin(a) * off * s.depth]
    return { x, z, within: inside(x, z), turn: new Quaternion().setFromEuler(new Euler(Math.sin(a) * 0.5, a * 2, Math.cos(a * 3) * 0.5)), size: long * (0.7 + 0.3 * Math.sin(r * 5 + own)) }
  })
}

import { BoxGeometry, Color, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Vector3 } from 'three'
import type { LabLoose, LabLooseHandle } from '../../types/lab/physics'

// Pieces of houses that come down (ADR-0193): only in a scene with a world, which moves them. What is left of the house and its rubble are the city's own.

const MOST = 400
const PER_HOUSE = 7
const COLOURS = ['#8d8278', '#6f675e', '#a2968a', '#7a5646', '#5a544d']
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
    /** Throws pieces off the walls of a house, in metres, away from a place. */
    throwFrom(house: { x: number; z: number; width: number; depth: number; height: number; turn: number }, from: { x: number; z: number }, hard: number, lend: (spec: LabLoose) => LabLooseHandle | null) {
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
        const at = new Vector3(house.x, Math.max(size.y, house.height * (0.25 + 0.7 * random())), house.z).add(out)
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

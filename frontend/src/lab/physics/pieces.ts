import { BufferAttribute, BufferGeometry, Vector3 } from 'three'
import { ConvexHull } from 'three/examples/jsm/math/ConvexHull.js'
import type { LabPiece as Piece, LabStuff as Stuff } from '../../types/lab/physics'

// How a thing breaks (ADR-0193): the smallest solid without hollows round it is cut by planes, again and again, always the largest piece next. The pieces fill
// what was there, so none is made up, and a hole in it is lost.

type Face = Vector3[]

const COUNT: Record<Stuff['into'], number> = { chunks: 8, splinters: 7, shards: 14 }
const EPS = 1e-7
/** Where a large thing is struck in one place its pieces may be this small a share of it. */
const LEAST_STRUCK = 0.0008
/** More points than this say no more about a form that is about to be broken. */
const MOST_POINTS = 240

function facesOf(points: Float32Array): Face[] {
  const list: Vector3[] = []
  const every = Math.max(1, Math.ceil(points.length / 3 / MOST_POINTS))
  for (let i = 0; i < points.length / 3; i += every) list.push(new Vector3().fromArray(points, 3 * i))
  return new ConvexHull().setFromPoints(list).faces.map((f) => {
    const face: Face = []
    let edge = f.edge
    do {
      face.push(edge.head().point.clone())
      edge = edge.next
    } while (edge !== f.edge)
    return face
  })
}

function volumeAndMiddle(faces: Face[]): { volume: number; middle: Vector3 } {
  const [origin, middle, a, b, c] = [faces[0]![0]!, new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  let volume = 0
  for (const face of faces) for (let i = 1; i + 1 < face.length; i++) {
    a.subVectors(face[0]!, origin); b.subVectors(face[i]!, origin); c.subVectors(face[i + 1]!, origin)
    const v = a.dot(b.clone().cross(c)) / 6
    volume += v
    middle.addScaledVector(a.add(b).add(c), v / 4)
  }
  return { volume, middle: middle.divideScalar(volume || 1).add(origin) }
}

/** The part of a solid on the side of a plane its normal points away from, closed where it was cut; null when nothing is there. */
function cut(faces: Face[], normal: Vector3, far: number): Face[] | null {
  const kept: Face[] = []
  const rim: Vector3[] = []
  for (const face of faces) {
    const out: Face = []
    face.forEach((p, i) => {
      const q = face[(i + 1) % face.length]!
      const [dp, dq] = [p.dot(normal) - far, q.dot(normal) - far]
      if (dp <= 0) out.push(p)
      if ((dp < -EPS && dq > EPS) || (dp > EPS && dq < -EPS)) {
        const at = p.clone().lerp(q, dp / (dp - dq))
        out.push(at)
        rim.push(at)
      }
    })
    if (out.length > 2) kept.push(out)
  }
  if (!kept.length) return null
  if (rim.length < 3) return kept
  const middle = rim.reduce((sum, p) => sum.add(p), new Vector3()).divideScalar(rim.length)
  const [u, w] = [new Vector3(), new Vector3()]
  u.subVectors(rim[0]!, middle).normalize()
  w.crossVectors(normal, u)
  const turn = (p: Vector3) => Math.atan2(p.clone().sub(middle).dot(w), p.clone().sub(middle).dot(u))
  const lid = rim.map((p) => ({ p, a: turn(p) })).sort((a, b) => a.a - b.a).filter(({ p }, i, all) => i === 0 || p.distanceTo(all[i - 1]!.p) > EPS).map(({ p }) => p)
  if (lid.length > 2) kept.push(lid)
  return kept
}

function shapeOf(faces: Face[], middle: Vector3): { geometry: BufferGeometry; points: Float32Array } {
  const at: number[] = []
  for (const face of faces) for (let i = 1; i + 1 < face.length; i++) for (const p of [face[0]!, face[i]!, face[i + 1]!]) at.push(p.x - middle.x, p.y - middle.y, p.z - middle.z)
  const points = new Float32Array(at)
  const geometry = new BufferGeometry()
  geometry.setAttribute('position', new BufferAttribute(points.slice(), 3))
  geometry.computeVertexNormals()
  return { geometry, points }
}

/** The pieces of what is drawn with these points: at most `most` of them, none smaller than a share of the whole. With `struck` they are small round that place
 * and large far from it, and as many as `most` says. */
export function piecesOf(points: Float32Array, into: Stuff['into'], most: number, chance: () => number, struck?: { at: Vector3; reach: number }): Piece[] {
  if (points.length < 12) return []
  let whole: Face[]
  try {
    whole = facesOf(points)
  } catch {
    return []
  }
  const { volume: all } = whole.length ? volumeAndMiddle(whole) : { volume: 0 }
  if (!(all > 0)) return []
  const list = [{ faces: whole, ...volumeAndMiddle(whole) }]
  const long = new Vector3()
  if (into === 'splinters') {
    const box = [Infinity, Infinity, Infinity, -Infinity, -Infinity, -Infinity]
    for (let i = 0; i < points.length; i++) { box[i % 3] = Math.min(box[i % 3]!, points[i]!); box[3 + (i % 3)] = Math.max(box[3 + (i % 3)]!, points[i]!) }
    const sides = [0, 1, 2].map((k) => box[k + 3]! - box[k]!)
    long.setComponent(sides.indexOf(Math.max(...sides)), 1)
  }
  for (let tries = 0; list.length < (struck ? most : Math.min(most, COUNT[into])) && tries < 40 + (struck ? 2 * most : 0); tries++) {
    const share = ({ volume, middle }: { volume: number; middle: Vector3 }) => (struck ? volume / (1 + (middle.distanceTo(struck.at) / struck.reach) ** 2) : volume)
    list.sort((a, b) => share(b) - share(a))
    const big = list[0]!
    const normal = new Vector3(chance() - 0.5, chance() - 0.5, chance() - 0.5)
    // Wood comes apart along its length, and only now and then across it.
    if (into === 'splinters') normal.addScaledVector(long, chance() < 0.3 ? 4 : -normal.dot(long) * 0.92)
    if (normal.lengthSq() < 1e-6) continue
    normal.normalize()
    const far = big.middle.dot(normal) + (chance() - 0.5) * 0.3 * Math.cbrt(big.volume)
    const halves = [cut(big.faces, normal, far), cut(big.faces, normal.clone().negate(), -far)]
    if (!halves[0] || !halves[1]) continue
    const made = halves.map((faces) => ({ faces: faces!, ...volumeAndMiddle(faces!) }))
    if (made.some((m) => m.volume < all * (struck ? LEAST_STRUCK : 0.004))) continue
    list.splice(0, 1, ...made)
  }
  return list.map(({ faces, middle, volume }) => ({ ...shapeOf(faces, middle), at: middle, volume }))
}

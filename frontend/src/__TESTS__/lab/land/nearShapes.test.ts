import { type BufferGeometry, Color, Matrix4, PerspectiveCamera, Object3D, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { shapesOf } from '../../../lab/land/shapes'
import { standsOf } from '../../../lab/land/stands'

/** A ring of trees round the camera, some before it and as many behind. */
function ring(before: number, behind: number, room: number) {
  const stands = standsOf<'broadleaf'>(40)
  const stand = stands.add('broadleaf', shapesOf('broadleaf'), before + behind, room)!
  const m = new Matrix4()
  for (let i = 0; i < behind; i++) stands.put(stand, m.makeTranslation((i % 10) - 5, 0, 4 + (i % 7)), new Color('#448844'))
  for (let i = 0; i < before; i++) stands.put(stand, m.makeTranslation((i % 10) - 5, 0, -6 - (i % 7)), new Color('#448844'))
  const camera = new PerspectiveCamera()
  camera.updateMatrixWorld()
  stands.sort(camera, new Vector3(0, 0, -10), new Object3D(), 1)
  return stand
}

describe('which trees get their near shape', () => {
  it('are those in front, not those behind the camera', () => {
    const stand = ring(40, 40, 40)
    expect(stand.near.count).toBeGreaterThan(30)
  })
})

/** How far from its stem a shape reaches at one height: where its triangles cross that height. */
function wideAt(shape: BufferGeometry, y: number) {
  const at = shape.attributes.position!
  const index = shape.index
  const corners = index ? index.count : at.count
  let wide = 0
  for (let i = 0; i < corners; i += 3) {
    const [a, b, c] = [0, 1, 2].map((k) => new Vector3().fromBufferAttribute(at, index ? index.getX(i + k) : i + k))
    for (const [p, q] of [[a!, b!], [b!, c!], [c!, a!]]) if ((p.y - y) * (q.y - y) < 0) {
      const cross = p.clone().lerp(q, (y - p.y) / (q.y - p.y))
      wide = Math.max(wide, Math.hypot(cross.x, cross.z))
    }
  }
  return wide
}

describe('a conifer', () => {
  it('has no neck that leaves its top hanging in the air, near or far off', () => {
    const { near, far } = shapesOf('conifer')
    for (const shape of [near, far]) for (let y = 0.25; y < 0.92; y += 0.01) expect(wideAt(shape, y), `at ${y.toFixed(2)}`).toBeGreaterThan(0.018)
  })
})

import { BoxGeometry, Color, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Vector3 } from 'three'
import type { Scene } from 'three'
import type { LabSceneShares } from '../../types/lab'
import { isSmall } from '../small'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'

// What a flood carries off (ADR-0210): planks, beams and pieces of roof from the houses and trees it brings down, which float on it and go where it goes.

const MOST = { full: 450, few: 200 }
const COLOURS = ['#6b4f36', '#8a6a48', '#4a3a2c', '#7a3f33', '#9b958a']
/** A piece is taken along at this share of the water's speed, and sits this deep in it, as a share of its own height. */
const [TAKEN, SITS] = [0.85, 0.3]

export function wreckageOn(scene: Scene) {
  const shares = scene.userData as LabSceneShares
  const most = isSmall() ? MOST.few : MOST.full
  const [footing, solids] = [footingOf(scene), solidsOf(scene)]
  const pieces: { x: number; y: number; z: number; size: Vector3; turn: number; spin: number; tilt: number }[] = []
  const [matrix, quaternion, place, up, lean] = [new Matrix4(), new Quaternion(), new Vector3(), new Vector3(0, 1, 0), new Quaternion()]
  // Made with the water, empty: made at the first piece, the picture stood still while its shader was built.
  const mesh = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial({ roughness: 1 }), most)
  const paint = new Color()
  for (let i = 0; i < most; i++) mesh.setColorAt(i, paint.set(COLOURS[i % COLOURS.length]!))
  mesh.frustumCulled = false
  mesh.userData = { backdrop: true }
  mesh.count = 0
  scene.add(mesh)

  function set(i: number) {
    const p = pieces[i]!
    quaternion.setFromAxisAngle(up, p.turn).multiply(lean.setFromAxisAngle(place.set(1, 0, 0), p.tilt))
    mesh.setMatrixAt(i, matrix.compose(place.set(p.x, p.y, p.z), quaternion, p.size))
  }
  return {
    /** So many pieces break loose round a place, in the scene's units. */
    spill(x: number, z: number, count: number) {
      const metre = shares.metre ?? shares.land?.metre ?? 1
      for (let n = 0; n < count && pieces.length < most; n++) {
        const [px, pz] = [x + (Math.random() - 0.5) * 8 * metre, z + (Math.random() - 0.5) * 8 * metre]
        const size = new Vector3(0.8 + 2.2 * Math.random(), 0.12 + 0.2 * Math.random(), 0.15 + 0.45 * Math.random()).multiplyScalar(metre)
        pieces.push({ x: px, y: shares.water?.(px, pz)?.top ?? footing(px, pz), z: pz, size, turn: Math.random() * 6.3, spin: Math.random() - 0.5, tilt: (Math.random() - 0.5) * 0.5 })
        set(pieces.length - 1)
      }
      mesh.count = pieces.length
      mesh.instanceMatrix.needsUpdate = true
    },
    step(dt: number) {
      if (!(dt > 0) || !pieces.length) return
      pieces.forEach((p, i) => {
        const felt = shares.water?.(p.x, p.z)
        // Where the water has run off, a piece stays where it was left.
        if (!felt || felt.depth <= 0) return
        const [x, z] = [p.x + felt.runX * TAKEN * dt, p.z + felt.runZ * TAKEN * dt]
        // Before a wall it lies until the water takes it past, along the wall where it can.
        if (!solids.within(x, p.y, p.z) || solids.within(p.x, p.y, p.z)) p.x = x
        if (!solids.within(p.x, p.y, z) || solids.within(p.x, p.y, p.z)) p.z = z
        const there = shares.water?.(p.x, p.z) ?? felt
        p.y = there.top + p.size.y * (0.5 - SITS)
        p.turn += p.spin * Math.min(3, Math.hypot(felt.runX, felt.runZ) / (shares.metre ?? shares.land?.metre ?? 1)) * dt
        set(i)
      })
      mesh.instanceMatrix.needsUpdate = true
    },
    reset() {
      pieces.length = 0
      mesh.count = 0
    },
  }
}

import { type Color, CylinderGeometry, Mesh, MeshStandardMaterial } from 'three'
import type { LabLiquidLook } from '../../types/lab/liquid'
import { heatColour, ownColour } from '../looks/heat'

// A strand that is poured from a height: it falls, gets thinner as it gets faster, and feeds the flow where it lands. The flow itself is a height over the
// ground and knows nothing of what is in the air.

const [ROUND, LONG] = [12, 28]
/** It sways by this much of its own width near its foot. */
const SWAYS = 0.5
const HOT = 0.92

export function strandOf(look: LabLiquidLook, color: Color, hot: boolean) {
  const geometry = new CylinderGeometry(1, 1, 1, ROUND, LONG, true)
  const material = new MeshStandardMaterial({ color, roughness: look.roughness, transparent: look.opacity < 1, opacity: look.opacity })
  if (hot) {
    heatColour(HOT, material.emissive)
    material.color.multiplyScalar(ownColour(HOT))
  }
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.visible = false
  mesh.userData.backdrop = true
  const at = geometry.attributes.position!
  /** How long ago its head and its tail left the height it is poured from; null: none did. */
  let [head, tail]: (number | null)[] = [null, null]
  const fallen = (t: number | null, gravity: number) => (t === null ? 0 : 0.5 * gravity * t * t)
  return {
    mesh,
    /** Moves it on; says whether it reaches the ground, `high` under where it begins. */
    step(dt: number, open: boolean, high: number, gravity: number): boolean {
      if (open) {
        // Opened anew while the last of it still falls: they are one again.
        if (head === null || tail !== null) { head = tail !== null && head !== null ? head : 0; tail = null }
      } else if (head !== null && tail === null) tail = 0
      if (head !== null) head += dt
      if (tail !== null) tail += dt
      if (tail !== null && fallen(tail, gravity) >= high) head = tail = null
      return head !== null && fallen(head, gravity) >= high
    },
    draw(x: number, from: number, z: number, high: number, radius: number, gravity: number, time: number) {
      mesh.visible = head !== null && high > 0 && radius > 0 && Number.isFinite(x + z + high)
      if (!mesh.visible) return
      const [top, foot] = [Math.min(high, fallen(tail, gravity)), Math.min(high, fallen(head, gravity))]
      const lands = foot >= high
      for (let k = 0; k <= LONG; k++) {
        // The first ring is a point, which closes it at the top.
        const down = top + ((foot - top) * Math.max(0, k - 1)) / (LONG - 1)
        const thin = (1 + (6 * down) / high) ** -0.25
        const tip = Math.min(lands ? 1 : Math.sqrt(Math.min(1, (foot - down) / (radius * 2))), tail === null ? 1 : Math.sqrt(Math.min(1, (down - top) / (radius * 2))))
        const sway = radius * SWAYS * (down / high) ** 2
        const [cx, cz] = [Math.sin(time * 2.6 + down / radius * 0.12) * sway, Math.cos(time * 2.1 + down / radius * 0.1) * sway]
        for (let a = 0; a <= ROUND; a++) {
          const turn = (a / ROUND) * Math.PI * 2
          const r = radius * thin * tip * (k === 0 ? 0 : lands && k === LONG ? 1.5 : 1)
          at.setXYZ(k * (ROUND + 1) + a, x + cx + Math.sin(turn) * r, from - down, z + cz + Math.cos(turn) * r)
        }
      }
      at.needsUpdate = true
      geometry.computeVertexNormals()
    },
    /** As it is once it has been poured for a while. */
    full(open: boolean) { [head, tail] = [open ? 1e4 : null, null] },
    reset() { head = tail = null },
  }
}

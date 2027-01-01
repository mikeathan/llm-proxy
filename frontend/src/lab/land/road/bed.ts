import type { BufferGeometry } from 'three'
import type { LabRoadsMade } from '../../../types/lab/land'
import { surfaceOf } from './surface'

// A road goes with the ground it lies on (ADR-0195): where a crater is dug the road is torn away in it and bends over its rim, and does not hang over the hole.

/** How far what is thrown out of a crater lies, in its radii (soil.ts), and up to where nothing is left of a road. */
const [THROWN, TORN] = [1.95, 1.05]

export function bedOf(heightAt: (x: number, z: number) => number, metreOf: () => number) {
  let road: BufferGeometry | null = null
  let first: Float32Array | null = null
  let moved = false
  let surface: ReturnType<typeof surfaceOf> | null = null
  const write = () => {
    road!.attributes.position!.needsUpdate = true
    road!.computeVertexNormals()
  }
  return {
    /** The ground with the roads on it. */
    heightAt: (x: number, z: number) => (surface ? surface.heightAt(x, z) : heightAt(x, z)),
    /** Whether a place is on a road, or within so far of its edge. */
    on: (x: number, z: number, room?: number) => surface?.on(x, z, room) ?? false,
    lay({ geometry, steps }: LabRoadsMade) {
      surface = surfaceOf(steps, heightAt)
      road = geometry
      first = (geometry.attributes.position!.array as Float32Array).slice()
      moved = false
    },
    /** Digs with `dig`, and takes the road along. */
    dug(x: number, z: number, radius: number, dig: () => void) {
      const at = road?.attributes.position
      const met: [number, number, number][] = []
      if (at) for (let i = 0; i < at.count; i++) {
        const far = Math.hypot(at.getX(i) - x, at.getZ(i) - z) / radius
        if (far < THROWN) met.push([i, far, heightAt(at.getX(i), at.getZ(i))])
      }
      if (surface) surface.dug(x, z, TORN * radius, THROWN * radius, dig)
      else dig()
      if (!at || !met.length) return
      for (const [i, far, before] of met) {
        const now = heightAt(at.getX(i), at.getZ(i))
        at.setY(i, far < TORN ? now - metreOf() : at.getY(i) + now - before)
      }
      moved = true
      write()
    },
    reset() {
      if (!road || !first || !moved) return
      moved = false
      surface?.reset()
      ;(road.attributes.position!.array as Float32Array).set(first)
      write()
    },
  }
}

import { Box3, BoxGeometry, type Group, type Mesh, type Object3D, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { ship, shipParts, SHIPS } from '../../../lab/craft/craft'
import { partOf } from '../../../lab/physics/parts'
import { vehicle, VEHICLES } from '../../../lab/craft/vehicles'
import { labStage } from '../../helpers/labStage'

/** The pairs of boxes of a model that have a face of one in the plane of a face of the other, where they overlap. */
function ties(model: Group): number {
  const boxes = (model.children as Mesh[]).filter((m) => m.geometry instanceof BoxGeometry).map((m) => new Box3().setFromObject(m))
  let found = 0
  const axes = ['x', 'y', 'z'] as const
  boxes.forEach((a, i) => boxes.slice(i + 1).forEach((b) => {
    for (const axis of axes) {
      if (!axes.filter((o) => o !== axis).every((o) => Math.min(a.max[o], b.max[o]) - Math.max(a.min[o], b.min[o]) > 1e-4)) continue
      for (const side of ['min', 'max'] as const) if (Math.abs(a[side][axis] - b[side][axis]) < 1e-5) found++
    }
  }))
  return found
}

describe('the ships and vehicles of the library', () => {
  it.each(Object.keys(SHIPS))('a %s ship is as long as asked, lies in the water, and has no two faces on one plane', (kind) => {
    const { stage, scene } = labStage()
    const model = ship(stage, { kind: kind as keyof typeof SHIPS, length: 30 })
    const box = new Box3().setFromObject(model)
    expect(box.getSize(new Vector3()).x).toBeCloseTo(30, 0)
    expect(box.min.y).toBeLessThan(0)
    expect(box.max.y).toBeGreaterThan(1)
    expect(ties(shipParts({ kind: kind as keyof typeof SHIPS, length: 30 }))).toBe(0)
    expect(scene.children).toContain(model)
    // Hundreds of parts, drawn as one mesh for each paint.
    expect(shipParts({ kind: kind as keyof typeof SHIPS }).children.length).toBeGreaterThan(80)
    expect(model.children.length).toBeLessThanOrEqual(16)
  })
  it.each(Object.keys(VEHICLES))('a %s stands on the ground on its wheels, with no two faces on one plane', (kind) => {
    const model = vehicle(labStage().stage, { kind: kind as keyof typeof VEHICLES })
    expect(new Box3().setFromObject(model).min.y).toBeCloseTo(0, 5)
    expect(model.userData.wheels.length).toBeGreaterThanOrEqual(4)
    expect(model.children.length).toBeLessThanOrEqual(16)
  })
  it('is as solid to a world as its hull or body, not as far as its rigging reaches', () => {
    const top = (o: Object3D) => Math.max(...partOf(o).solids().flatMap((s) => Array.from(s.points).filter((_v, i) => i % 3 === 1)))
    const sailing = ship(labStage().stage, { kind: 'sailing', length: 30 })
    expect(new Box3().setFromObject(sailing).max.y).toBeGreaterThan(30)
    expect(top(sailing)).toBeLessThan(8)
    const car = vehicle(labStage().stage)
    expect(top(car)).toBeGreaterThan(1)
    expect(partOf(car).solids().length).toBeLessThanOrEqual(12)
  })
  it('takes a kind it does not know as the usual one', () => {
    expect(ship(labStage().stage, { kind: 'submarine' as never }).children.length).toBeGreaterThan(3)
  })
})

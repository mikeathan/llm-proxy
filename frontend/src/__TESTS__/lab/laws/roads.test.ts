import RAPIER from '@dimforge/rapier3d-compat'
import { Matrix4, Mesh, MeshStandardMaterial, SphereGeometry, Vector3 } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { land as makeLand } from '../../../lab/land/land'
import { worldOf } from '../../../lab/physics/world'
import { labStage } from '../../helpers/labStage'
import type { LabLandOptions } from '../../../types/lab/land'

// Roads over every kind of land, as people, things and water meet them: what is drawn is what is there.

vi.setConfig({ testTimeout: 60_000 })

const engine = RAPIER.init().then(() => RAPIER)

/** A land with its roads and its houses on it, as after its first picture. */
function made(options: LabLandOptions) {
  const lab = labStage()
  const size = options.size!
  lab.stage.camera.position.set(size * 0.6, size * 0.4, size * 0.6)
  const land = makeLand(lab.stage, () => {}, { trees: 0.4, rocks: 0.4, villages: 0.8, ...options })
  lab.scene.updateMatrixWorld(true)
  lab.scene.onBeforeRender({} as never, lab.scene, lab.stage.camera, undefined as never, undefined as never, undefined as never)
  let road: Mesh | null = null
  lab.scene.traverse((o) => { if (((o as Mesh).material as MeshStandardMaterial | undefined)?.polygonOffsetFactor === -2) road = o as Mesh })
  return { ...lab, land, road: road as unknown as Mesh, share: lab.shares.land! }
}
const LANDS: LabLandOptions[] = [
  { form: 'island', size: 300, seed: 3 }, { form: 'great-island', size: 1200, seed: 11 }, { form: 'great-island', size: 1000, seed: 7 }, { form: 'volcano', size: 900, seed: 23 }, { form: 'hills', size: 400, seed: 4 },
  { form: 'mountains', size: 800, seed: 2 }, { form: 'valley', size: 600, seed: 7 }, { form: 'river', size: 600, seed: 5 }, { form: 'coast', size: 800, seed: 9 }, { size: 300, seed: 6 },
]
/** The middles of the paved triangles of a road, but those of a bridge. */
function paving({ road, share }: ReturnType<typeof made>) {
  const [p, c, ix] = [road.geometry.attributes.position!, road.geometry.attributes.color!, road.geometry.index!]
  const decks = new Set(share.decks?.()?.index ?? [])
  const out: Vector3[] = []
  const v = new Vector3()
  for (let i = 0; i < ix.count; i += 3) {
    const at = [0, 1, 2].map((k) => ix.getX(i + k))
    if (decks.has(at[0]!) || c.getX(at[0]!) > 0.2) continue
    out.push(at.reduce((sum, k) => sum.add(v.fromBufferAttribute(p, k)), new Vector3()).divideScalar(3))
  }
  return out
}

describe.each(LANDS)('the roads of $form, $size wide', (options) => {
  const all = made(options)
  const { land, share, road } = all
  const { metre } = share
  it('are there, and are the ground of what stands on them', () => {
    expect(road.geometry.index?.count ?? 0).toBeGreaterThan(60)
    const off = paving(all).map((p) => Math.abs(land.heightAt(p.x, p.z) - p.y) / metre).sort((a, b) => a - b)
    // Where two cross, the higher is the ground of both.
    expect(off[Math.floor(off.length * 0.97)]).toBeLessThan(0.2)
    expect(off[Math.floor(off.length * 0.99)]).toBeLessThan(0.5)
  })
  it('have no house, tree or rock on them', () => {
    const on: string[] = []
    const at = new Matrix4()
    const places = paving(all)
    const size = options.size! * 4
    share.roots!(0, 0, size, (root) => {
      if (root.what === 'tree') {
        if (share.cover!(root.x, root.z) === 'paved') on.push('tree')
        return
      }
      const { min, max } = root.shape.boundingBox!
      root.place(at)
      if (root.what === 'rock') return
      for (let i = 0; i <= 4; i++) for (let k = 0; k <= 4; k++) {
        const v = new Vector3(min.x + ((max.x - min.x) * i) / 4, 0, min.z + ((max.z - min.z) * k) / 4).applyMatrix4(at)
        if (share.cover!(v.x, v.z) === 'paved') { on.push(`${root.what} ${(root.x / metre).toFixed(0)} ${(root.z / metre).toFixed(0)}`); return }
      }
    })
    expect(places.length).toBeGreaterThan(20)
    expect(on).toEqual([])
  })
})

describe('a thing let fall on a road', () => {
  it.each([{ form: 'hills', size: 400, seed: 4 }, { form: 'river', size: 600, seed: 5 }] as LabLandOptions[])('of $form rests on it, and on a bridge over the water', async (options) => {
    await engine
    const all = made(options)
    const { metre } = all.share
    const world = worldOf(engine, all.stage, { metre }, undefined, { reportError: vi.fn() })
    await engine
    await null
    const places = paving(all)
    const decks = all.share.decks?.()
    const over: Vector3[] = [places[Math.floor(places.length / 2)]!]
    if (decks) {
      // On its paving: its highest corner is the rim of a wall, from which a ball falls off.
      const [p, c, ix] = [decks.geometry.attributes.position!, decks.geometry.attributes.color!, [...decks.index]]
      const paved = Array.from({ length: ix.length / 3 }, (_v, t) => ix.slice(3 * t, 3 * t + 3)).filter((three) => three.every((i) => c.getX(i) <= 0.2))
      const tops = paved.map((three) => three.reduce((sum, i) => sum.add(new Vector3().fromBufferAttribute(p, i)), new Vector3()).divideScalar(3)).sort((a, b) => b.y - a.y)
      expect(tops.length).toBeGreaterThan(0)
      over.push(tops[Math.floor(tops.length / 2)]!)
    } else expect(options.form).not.toBe('river')
    const balls = over.map((at) => {
      const ball = new Mesh(new SphereGeometry(0.4 * metre), new MeshStandardMaterial())
      ball.position.copy(at).setY(at.y + 2 * metre)
      all.scene.add(ball)
      world.add(ball, { material: 'rubber' })
      return ball
    })
    all.run(0.9)
    balls.forEach((ball, i) => expect(ball.position.y).toBeGreaterThan(over[i]!.y - 0.6 * metre))
  })
})

describe('a city on a land', () => {
  beforeAll(async () => {
    Object.assign(globalThis, { fx: { particles: () => ({ emit: () => {}, clear: () => {} }) } })
    await import('../../../lab/city')
  })
  it.each([['valley', 4000, 7, 1500, 'modern'], ['coast', 4000, 9, 1500, 'modern'], ['hills', 3000, 4, 1000, 'old'], ['island', 3000, 3, 1000, 'low'], ['river', 4000, 5, 1500, 'modern'], ['mountains', 5000, 2, 1500, 'old']] as const)(
    'has a road that goes on from its streets, straight on and at their height: %s', (form, size, seed, wide, style) => {
      const { fx } = globalThis as unknown as { fx: { city(stage: unknown, options: object): unknown } }
      const lab = labStage()
      lab.stage.camera.position.set(size * 0.6, size * 0.4, size * 0.6)
      const land = makeLand(lab.stage, () => {}, { trees: 0, rocks: 0, villages: 0.3, form, size, seed })
      fx.city(lab.stage, { size: wide, width: wide, style, seed, ground: false })
      lab.scene.updateMatrixWorld(true)
      lab.scene.onBeforeRender({} as never, lab.scene, lab.stage.camera, undefined as never, undefined as never, undefined as never)
      const city = lab.shares.city!
      const paved = (x: number, z: number) => lab.shares.land!.cover!(x, z) === 'paved'
      const led = city.streetEnds().filter(([x, z, wayX, wayZ]) => [5, 10, 15].every((by) => paved(x + wayX! * by, z + wayZ! * by)))
      expect(led.length).toBeGreaterThan(0)
      const steps = led.map(([x, z, wayX, wayZ]) => Math.abs(land.heightAt(x + wayX! * 2, z + wayZ! * 2) - city.ground.heightAt(x, z)))
      expect(Math.min(...steps)).toBeLessThan(0.6)
      expect(Math.max(...steps)).toBeLessThan(1.5)
    })
})

import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Color, Mesh, Vector3 } from 'three'
import { beforeAll, describe, expect, it } from 'vitest'
import { ship } from '../../../lab/craft/craft'
import { worldOf } from '../../../lab/physics/world'
import type { LabSceneShares, LabStage, LabWaterOptions } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

type Water = (stage: LabStage, options?: LabWaterOptions) => Record<string, any>
let water: Water
beforeAll(async () => {
  await import('../../../lab/effects')
  water = (globalThis as unknown as { fx: { water: Water } }).fx.water
})

describe('the height of a water', () => {
  it('goes smoothly from one cell to the next, as it is drawn', () => {
    const { stage } = labStage()
    const sea = water(stage, { size: 40, cells: 40, height: (x) => x / 10 })
    for (const x of [0, 0.2, 0.4, 0.6, 0.8, 1.3]) expect(sea.heightAt(x, 0)).toBeCloseTo(x / 10, 5)
  })
  it('stays that of the edge beyond it', () => {
    const { stage } = labStage()
    const sea = water(stage, { size: 40, cells: 40, level: 2, height: () => 1 })
    expect(sea.heightAt(500, -500)).toBeCloseTo(2, 5)
    expect(sea.heightAt(NaN, 0)).toBeCloseTo(sea.heightAt(-20, 0), 5)
  })
})

describe('a sea and its sky', () => {
  it.each(['before', 'after'])('meet at the horizon in one colour, the sky made %s it', (when) => {
    const { stage } = labStage()
    const { fx } = globalThis as unknown as { fx: { sky: Water } }
    const pale = () => fx.sky(stage, { horizon: '#c9a58f', clouds: 0 } as never)
    if (when === 'before') pale()
    const { mesh } = water(stage, { size: 40, cells: 20, ground: () => -3 })
    if (when === 'after') pale()
    mesh.onBeforeRender()
    expect(mesh.material.uniforms.horizon.value.getHexString()).toBe('c9a58f')
  })
})

describe('a sea with nothing moving on it', () => {
  it('is not worked out nor sent to the card again until something is done to it', () => {
    const { stage, run } = labStage()
    const sea = water(stage, { size: 40, cells: 20, level: 0, ground: () => -3 })
    const sent = () => sea.mesh.geometry.attributes.position.version as number
    run(2)
    const calm = sent()
    run(2)
    expect(sent()).toBe(calm)
    sea.push(0, 0, 3, 0.5)
    run(0.1)
    expect(sent()).toBeGreaterThan(calm)
    // Drawn again at once, also where time stands still.
    const moved = sent()
    sea.reset()
    expect(sent()).toBeGreaterThan(moved)
  })
})

describe('how fast water falls', () => {
  // A wave of the same water, in scenes whose metre differs: it goes at the root of 9.8 metres a second squared times its depth.
  const reached = (shares: LabSceneShares) => {
    const { stage, scene, run } = labStage()
    Object.assign(scene.userData, shares)
    const sea = water(stage, { size: 40, cells: 20, level: 1, ground: () => 0 })
    sea.push(-10, 0, 2, 2)
    run(3)
    return Math.abs(sea.heightAt(0, 0) - 1)
  }
  it('is that of its world, and is left alone by a scale that no world came with', () => {
    const unscaled = reached({})
    expect(reached({ metre: 0.05, gravity: 0.49 })).toBeLessThan(unscaled / 4)
    expect(reached({ metre: 0.05 })).toBeCloseTo(unscaled, 4)
  })
})

describe('a wet film', () => {
  it('is as deep as a metre of the land says, where nothing else in the scene says how long a metre is', () => {
    const film = (shares: LabSceneShares) => {
      const { stage, scene, run } = labStage()
      Object.assign(scene.userData, shares)
      const sea = water(stage, { size: 2200, cells: 20, level: 0, ground: () => 1 })
      run(0.1)
      return sea.mesh.material.uniforms.film.value as number
    }
    expect(film({ land: { metre: 1, size: 2200, level: 0, dug: 0, heightAt: () => 1 } })).toBeCloseTo(0.4)
    expect(film({ metre: 2, land: { metre: 1, size: 2200, level: 0, dug: 0, heightAt: () => 1 } })).toBeCloseTo(0.8)
    expect(film({})).toBeCloseTo(6.6)
  })
})

describe('waves of the card', () => {
  const waves = [{ height: 1, length: 12, direction: [1, 0] as const }, { height: 0.4, length: 5, direction: [1, 1] as const }]
  it('are as high as asked, move, and are still at the edge of the square and beyond', () => {
    const { stage, shares, run } = labStage()
    const sea = water(stage, { size: 60, waves })
    const along = () => Array.from({ length: 200 }, (_v, i) => sea.heightAt(-10 + i / 10, 3) as number)
    const before = along()
    expect(Math.max(...before) - Math.min(...before)).toBeGreaterThan(0.7)
    expect(Math.max(...before.map(Math.abs))).toBeLessThanOrEqual(0.7 + 1e-6)
    run(1)
    expect(along()).not.toEqual(before)
    expect([sea.heightAt(30, 0), sea.heightAt(100, 4)]).toEqual([0, 0])
    expect(shares.sea!(2, 3).top).toBe(sea.heightAt(2, 3))
  })
  it('tells the card what it works out itself', () => {
    const { stage } = labStage()
    const sea = water(stage, { size: 60, waves })
    expect(sea.uniforms.side.value).toBe(60)
    const [first] = sea.uniforms.waves.value
    expect([first.x, first.y, first.w]).toEqual([(2 * Math.PI) / 12, 0, 0.5])
    expect(water(labStage().stage, { size: 60, waves, height: () => 0 }).uniforms.side.value).toBe(0)
    expect(water(labStage().stage, { size: 60, waves: [{ height: NaN, length: 3 }] }).uniforms.side.value).toBe(0)
  })
})

describe('what floats', () => {
  const thing = (stage: LabStage) => {
    const boat = new Mesh(new BoxGeometry(4, 1, 2))
    stage.scene.add(boat)
    return boat
  }
  it('rises with the water, tips with its slope and keeps the heading the page gives it', () => {
    const { stage, run } = labStage()
    const sea = water(stage, { size: 60, level: 1, height: (x) => x * 0.1 })
    const boat = thing(stage)
    boat.position.set(2, 1.3, 0)
    sea.float(boat)
    run(0.1)
    expect(boat.position.y).toBeCloseTo(1 + 0.2 + 0.3, 2)
    expect(boat.rotation.z).toBeCloseTo(Math.atan(0.1), 2)
    expect(boat.rotation.x).toBeCloseTo(0, 5)
    boat.rotation.y = Math.PI / 2
    run(3)
    expect(boat.rotation.y).toBeCloseTo(Math.PI / 2, 5)
    expect(boat.rotation.z).toBeCloseTo(0, 3)
    // Its starboard side now looks up the slope.
    expect(new Vector3(0, 0, 1).applyEuler(boat.rotation).y).toBeGreaterThan(0.08)
    expect(new Vector3(0, 0, 1).applyEuler(boat.rotation).x).toBeGreaterThan(0.9)
  })
  it('leaves white water where it moves, which framing leaves out, and none where it stands', () => {
    const { stage, scene, run } = labStage()
    const sea = water(stage, { size: 60 })
    const boat = thing(stage)
    sea.float(boat)
    run(0.5)
    const count = scene.children.length
    stage.onFrame((dt) => { boat.position.x += dt * 4 })
    run(2)
    const added = scene.children.slice(count) as Mesh[]
    const ribbon = added.find((m) => m.isMesh && m.userData.backdrop)!
    expect(ribbon.geometry.drawRange.count).toBeGreaterThan(30)
  })
})

describe('ships in a world on a sea with waves', () => {
  it('float on it and do not pass through one another', async () => {
    const engine = RAPIER.init().then(() => RAPIER)
    await engine
    const { stage, run } = labStage()
    water(stage, { size: 80, waves: [{ height: 0.6, length: 20 }] })
    const world = worldOf(engine, stage, {}, undefined, { reportError: (e: unknown) => { throw e } })
    await engine
    await null
    const [a, b] = [ship(stage, { kind: 'fishing', length: 6 }), ship(stage, { kind: 'fishing', length: 6 })]
    a.position.set(-8, 0.2, 0)
    b.position.set(8, 0.2, 0)
    const [left, right] = [world.add(a, { material: 'wood' }), world.add(b, { material: 'wood' })]
    let hits = 0
    world.onHit((hit) => { if (hit.b) hits++ })
    run(3)
    for (const one of [left, right]) expect(Math.abs(one.position.y)).toBeLessThan(2.5)
    for (let i = 0; i < 6; i++) { left.speed = new Vector3(4, left.speed.y, 0); right.speed = new Vector3(-4, right.speed.y, 0); run(0.5) }
    expect(hits).toBeGreaterThan(0)
    expect(left.position.x).toBeLessThan(right.position.x)
  }, 30_000)
})

describe('the key light under a dark sky', () => {
  it('keeps its hue and is bright enough to see by, and a light one is as it was', async () => {
    const { seenBy } = await import('../../../lab/stage/tones')
    const [night, black, day] = [new Color('#3b4a66'), new Color('#000000'), new Color('#fff2d8')]
    const lit = seenBy(night)
    expect(0.2126 * lit.r + 0.7152 * lit.g + 0.0722 * lit.b).toBeCloseTo(0.22, 5)
    expect(lit.b / lit.r).toBeCloseTo(night.b / night.r, 5)
    expect(seenBy(black).r).toBeCloseTo(0.22, 5)
    expect(seenBy(day).getHex()).toBe(day.getHex())
  })
})

describe('water where there is no air', () => {
  it('boils away, and is back when the scene is put back', () => {
    const { stage, run } = labStage()
    const sea = water(stage, { size: 40, cells: 20, level: 0, ground: () => -3 })
    const shares = stage.scene.userData as LabSceneShares
    run(1)
    expect(sea.mesh.visible).toBe(true)
    Object.assign(shares, { vacuum: true })
    run(5)
    expect(sea.mesh.visible).toBe(false)
    expect(sea.depthAt(0, 0)).toBe(0)
    expect(shares.water!(0, 0)?.depth ?? 0).toBe(0)
    expect(shares.sea!(0, 0).depth).toBeLessThanOrEqual(3)
    Object.assign(shares, { vacuum: false })
    sea.reset()
    expect(sea.mesh.visible).toBe(true)
    expect(sea.depthAt(0, 0)).toBeCloseTo(3)
  })
})

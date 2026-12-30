import { HemisphereLight, Mesh, PointLight, Scene, Vector3, DirectionalLight, Color, LineLoop } from 'three'
import { describe, expect, it } from 'vitest'
import { space } from '../../../lab/space/space'
import { placeOn } from '../../../lab/space/orbit'
import type { LabStage, LabStep } from '../../../types/lab'

function open() {
  const steps: LabStep[] = []
  const scene = new Scene()
  const [fill, sun] = [new HemisphereLight(), new DirectionalLight('#fff', 3)]
  scene.background = new Color('#10141c')
  scene.userData.setting = { light: 'studio', plain: true }
  scene.add(fill, sun, sun.target)
  sun.position.set(10, 0, 0)
  const again: (() => void)[] = []
  const stage = { scene, sun, onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const made = space(stage, {}, { beforeRestart: (run: () => void) => { again.push(run) } } as never)
  const run = (seconds: number) => { for (let i = 0; i < Math.round(seconds / 0.05); i++) for (const s of steps) s(0.05, i * 0.05) }
  return { made, run, scene, fill, sun, again }
}

describe('the way of a planet', () => {
  it('goes round against the clock, seen from the north, and back to where it began', () => {
    const at = (share: number) => placeOn({ distance: 10, oval: 0, slope: 0 }, share).toArray().map((v) => Math.round(v * 100) / 100 + 0)
    expect(at(0)).toEqual([10, 0, 0])
    expect(at(0.25)).toEqual([0, 0, -10])
    expect(at(1)).toEqual([10, 0, 0])
  })
  it('is nearer and faster at one end where it is oval', () => {
    const way = { distance: 10, oval: 0.5, slope: 0 }
    expect(placeOn(way, 0).length()).toBeCloseTo(5)
    expect(placeOn(way, 0.5).length()).toBeCloseTo(15)
    const step = (a: number) => placeOn(way, a).distanceTo(placeOn(way, a + 0.01))
    expect(step(0)).toBeGreaterThan(step(0.5) * 2)
  })
  it('leans by its slope', () => {
    expect(placeOn({ distance: 10, oval: 0, slope: 90 }, 0.25).y).toBeCloseTo(10)
  })
})

describe('fx.space', () => {
  it('takes the light of a room and the sun of the stage away once it has a sun of its own', () => {
    const { made, scene, fill, sun } = open()
    expect(fill.intensity).toBeLessThan(0.1)
    expect((scene.background as Color).getHex()).toBeLessThan(0x080810)
    expect(sun.intensity).toBe(3)
    const own = made.sun({ radius: 3, at: [1, 2, 3] })
    expect(sun.intensity).toBe(0)
    expect(own.position.toArray()).toEqual([1, 2, 3])
    expect(own.group.children.some((o) => o instanceof PointLight)).toBe(true)
  })
  it('sends a planet round its sun in its year and a moon round the planet, and turns each in its day', () => {
    const { made, run } = open()
    const sun = made.sun({ at: [5, 0, 0] })
    const earth = made.planet('earth', { radius: 1, distance: 10, around: sun, year: 8, day: 4, oval: 0, slope: 0 })
    const moon = made.planet('moon', { radius: 0.3, distance: 2, around: earth, year: 2, slope: 0, oval: 0 })
    expect(earth.position.toArray()).toEqual([15, 0, 0])
    expect(moon.position.distanceTo(earth.position)).toBeCloseTo(2)
    const turned = earth.ball.rotation.y
    run(2)
    expect(earth.position.distanceTo(new Vector3(5, 0, -10))).toBeLessThan(0.1)
    expect(moon.position.distanceTo(earth.position)).toBeCloseTo(2)
    expect(earth.ball.rotation.y - turned).toBeCloseTo(Math.PI, 1)
  })
  it('goes on from where it is when its speed is set, and back to its start at Start again', () => {
    const { made, run, again } = open()
    const mars = made.planet('mars', { distance: 10, year: 8, oval: 0, slope: 0 })
    run(1)
    const at = mars.position.clone()
    made.speed = 0
    run(3)
    expect(mars.position.distanceTo(at)).toBeLessThan(1e-6)
    made.speed = 10
    run(0.05)
    expect(mars.position.distanceTo(at)).toBeLessThan(5)
    for (const go of again) go()
    expect(mars.position.toArray()).toEqual([10, 0, 0])
    expect(made.speed).toBe(10)
  })
  it('knows the worlds, leans them as they do, and gives Saturn its rings', () => {
    const { made } = open()
    expect(Object.keys(made.facts)).toHaveLength(10)
    expect(made.facts.earth).toMatchObject({ radius: 6371, moons: 1 })
    const uranus = made.planet('uranus', { radius: 2 })
    expect(uranus.ball.parent!.rotation.z).toBeCloseTo((-97.8 * Math.PI) / 180, 1)
    const rings = (p: { ball: Mesh }) => p.ball.parent!.children.filter((o) => o.name === 'rings').length
    expect([rings(made.planet('saturn')), rings(made.planet('mars')), rings(made.planet('mars', { rings: true })), rings(made.planet('saturn', { rings: false }))]).toEqual([1, 0, 1, 0])
  })
  it('draws the way of a planet only where there is one, and never frames the stars or the ways', () => {
    const { made, scene } = open()
    made.planet('earth', { at: [1, 0, 0] })
    const ways = () => { const all: LineLoop[] = []; scene.traverse((o) => { if (o instanceof LineLoop) all.push(o) }); return all }
    expect(ways()).toHaveLength(0)
    made.planet('mars', { distance: 4 })
    made.planet('venus', { distance: 3, path: false })
    expect(ways()).toHaveLength(1)
    expect(scene.children.filter((o) => o.name === 'stars').every((o) => o.userData.backdrop)).toBe(true)
  })
  it('says which worlds there are when it is asked for one it does not know', () => {
    const { made } = open()
    expect(() => made.planet('vulcan' as never)).toThrow(/mercury.*lava/)
  })
})

import { Color, DirectionalLight, HemisphereLight, Scene, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { changingSky } from '../../../lab/sky/skyChange'
import type { LabStep } from '../../../types/lab'

function made() {
  const steps: LabStep[] = []
  const [scene, sun, fill] = [new Scene(), new DirectionalLight('#ffffff', 2), new HemisphereLight('#ffffff', '#888888', 0.4)]
  sun.position.set(0, 100, 0)
  scene.add(fill, sun, sun.target)
  scene.environmentIntensity = 0.6
  const air = { top: new Color('#0000ff'), horizon: new Color('#ffffff'), sun: new Vector3(0, 1, 0), sunColor: new Color('#ffffff') }
  const [clouds, stars] = [{ value: 0.4 }, { value: 0 }]
  const sky = changingSky({ scene, sun, onFrame: (s) => { steps.push(s) } }, { air, clouds, stars })
  return { sky, air, clouds, stars, scene, sun, fill, steps, run: (seconds: number) => { for (let i = 0; i < seconds * 10; i++) for (const s of steps) s(0.1, 0) } }
}

describe('a sky that changes', () => {
  it('goes there in the time it is given, in the same colours that others share, and takes the light along', () => {
    const { sky, air, scene, sun, fill, clouds, run } = made()
    const { horizon } = air
    sky.change({ horizon: '#000000', clouds: 1, light: 0.5 }, 4)
    run(2)
    expect(horizon.r).toBeCloseTo(0.5)
    expect(clouds.value).toBeCloseTo(0.7)
    run(3)
    expect(air.horizon).toBe(horizon)
    expect([horizon.r, clouds.value, sun.intensity, fill.intensity, scene.environmentIntensity]).toEqual([0, 1, 1, 0.2, 0.3])
    // What was not named is as it was.
    expect(air.top.getHexString()).toBe('0000ff')
  })

  it('moves the sun with its light, which never comes from under the ground', () => {
    const { sky, sun } = made()
    sky.change({ sun: [1, -0.5, 0] })
    expect(sun.position.length()).toBeCloseTo(100)
    expect(sun.position.x).toBeGreaterThan(90)
    expect(sun.position.y).toBeGreaterThan(0)
  })

  it('is drawn over with cloud for rain, only as far as it is blue, and is clear again after it', () => {
    const { sky, air, clouds, sun } = made()
    const blue = () => { const { r, g, b } = air.top; return (Math.max(r, g, b) - Math.min(r, g, b)) / Math.max(r, g, b) }
    const first = [air.top.getHexString(), air.horizon.getHexString(), clouds.value, sun.intensity]
    sky.overcast(1, 0)
    expect(blue()).toBeLessThan(0.25)
    expect(clouds.value).toBeGreaterThan(0.9)
    expect(sun.intensity).toBeLessThan(first[3] as number)
    // A page changes its sky under the cloud, and sees the change when it has gone.
    sky.change({ top: '#5a6068', clouds: 0.8 })
    const grey = air.top.clone()
    sky.overcast(0, 0)
    expect(air.top.getHexString()).toBe('5a6068')
    expect(Math.abs(grey.g - air.top.g)).toBeLessThan(0.2)
    sky.reset()
    expect([air.top.getHexString(), air.horizon.getHexString(), clouds.value, sun.intensity]).toEqual(first)
    sky.overcast(1, 1, 4)
    expect(clouds.value).toBeLessThan(0.7)
  })

  it('is as it opened after a reset, also in the middle of a change', () => {
    const { sky, air, sun, stars, run } = made()
    sky.change({ top: '#ff0000', sun: [1, 0.2, 0], stars: 1, light: 0 }, 4)
    run(2)
    sky.reset()
    run(4)
    expect([air.top.getHexString(), air.sun.y, stars.value, sun.intensity]).toEqual(['0000ff', 1, 0, 2])
    expect(sun.position.y).toBeCloseTo(100)
  })

  it('leaves a still scene still, and light that the page set itself alone', () => {
    const { sky, steps, sun } = made()
    expect(steps).toHaveLength(0)
    sun.intensity = 7
    sky.change({ top: '#ff0000' })
    expect([steps.length, sun.intensity]).toEqual([0, 7])
  })

  it('takes a sun that is a vector', () => {
    const { sky, air } = made()
    sky.change({ sun: new Vector3(2, 0, 0) })
    expect(air.sun.toArray()).toEqual([1, 0, 0])
  })

  it('bears what makes no sense', () => {
    const { sky, air, run } = made()
    sky.change({ sun: [0, 0, 0], clouds: NaN, light: -1 }, NaN)
    sky.change({ sun: [0, -1, 0] }, 2)
    run(3)
    expect(air.sun.toArray().every(Number.isFinite)).toBe(true)
  })
})

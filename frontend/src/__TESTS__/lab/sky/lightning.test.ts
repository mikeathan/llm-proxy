import { BoxGeometry, Mesh, MeshStandardMaterial, Scene, Vector3 } from 'three'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { lightning } from '../../../lab/sky/lightning'
import type { LabSceneShares, LabStage } from '../../../types/lab'

function storm() {
  const scene = new Scene()
  const shares = scene.userData as LabSceneShares
  shares.topAt = (x) => (x > 0 ? 6 : 0)
  const stage = { scene, camera: { position: new Vector3(0, 5, 40) }, controls: { target: new Vector3(0, 0, 0) } } as unknown as LabStage
  let real = 0
  const l = lightning(stage, () => real)
  /** The real time that goes by with a step; the scene's own may go faster. */
  const step = (dt: number, often: number, speed = 1) => { real += (dt / speed) * 1000; l.step(dt, often) }
  const strikes = (often: number, seconds: number) => {
    let [many, was] = [0, 0]
    let peak = 0
    let bright = 0
    for (let t = 0; t < seconds; t += 0.02) {
      step(0.02, often)
      if (l.age === 0 && was !== 0) many++
      was = l.age
      if (shares.flash!.value > peak) peak = shares.flash!.value
      if (shares.flash!.value > 0.3) bright++
    }
    return { many, peak, bright }
  }
  return { l, step, scene, shares, strikes }
}
afterEach(() => { vi.unstubAllGlobals() })

describe('lightning', () => {
  it('strikes the roof of what a page has built there, and not the ground within', () => {
    const { l, scene } = storm()
    const house = new Mesh(new BoxGeometry(6, 9, 6), new MeshStandardMaterial())
    house.position.set(-10, 4.5, 0)
    scene.add(house)
    expect(l.strike([-10, 0, 0]).y).toBeCloseTo(9)
  })
  it('never strikes by itself where there is none, and more often the more there is', () => {
    expect(storm().strikes(0, 30).peak).toBe(0)
    const [few, many] = [storm().strikes(0.1, 240).many, storm().strikes(1, 240).many]
    expect(few).toBeGreaterThan(2)
    expect(many).toBeGreaterThan(few * 2)
  })
  it('strikes where it is told, from high up down to the ground there', () => {
    const { l, scene } = storm()
    expect(l.strike([-3, 0, 2]).toArray()).toEqual([-3, 0, 2])
    expect(l.strike([3, 0, 2]).y).toBe(6)
    const bolt = scene.children.find((o) => o.name === 'bolt')!
    expect(bolt.visible).toBe(true)
  })
  it('would rather strike what is high', () => {
    const { l } = storm()
    const high = Array.from({ length: 40 }, () => l.strike()).filter((p) => p.y === 6).length
    expect(high).toBeGreaterThan(30)
  })
  it('flashes no more than three times a second, and only once where little motion is wanted', () => {
    const count = () => {
      const { l, shares } = storm()
      l.strike([0, 0, 0])
      let [peaks, was, rising] = [0, 0, true]
      for (let t = 0; t < 1; t += 0.01) {
        l.step(0.01, 0)
        const { value } = shares.flash!
        if (rising && value < was) { peaks++; rising = false }
        if (value > was + 1e-6) rising = true
        was = value
      }
      return peaks
    }
    for (let i = 0; i < 10; i++) expect(count()).toBeLessThanOrEqual(3)
    vi.stubGlobal('matchMedia', () => ({ matches: true }))
    expect(count()).toBe(1)
  })
  it.each([1, 4])('never flashes more than three times in a real second, however often a page strikes, at %d times the speed', (speed) => {
    const { l, step, shares } = storm()
    const flashes: number[] = []
    let was = 0
    for (let i = 0; i < 800; i++) {
      if (i % 5 === 0) l.strike([i % 7, 0, 0])
      if (i % 60 === 0) { l.reset(); was = 0 }
      step(0.02 * speed, 1, speed)
      const { value } = shares.flash!
      if (value > was + 0.05) flashes.push(i * 0.02)
      was = value
    }
    // Enough that the limit below is asked of something: how many there are is chance.
    expect(flashes.length).toBeGreaterThanOrEqual(4)
    for (const t of flashes) expect(flashes.filter((f) => f >= t && f < t + 1).length).toBeLessThanOrEqual(3)
  })
  it('is over after a moment, and at Start again', () => {
    const { l, scene, shares } = storm()
    l.strike([0, 0, 0])
    l.step(0.02, 0)
    l.reset()
    expect(shares.flash!.value).toBe(0)
    expect(scene.children.find((o) => o.name === 'bolt')!.visible).toBe(false)
  })
})

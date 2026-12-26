import { Mesh, MeshStandardMaterial, BoxGeometry, PerspectiveCamera, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { weather } from '../../lab/weather'
import type { LabSceneShares, LabStage, LabStep, LabWeatherOptions } from '../../types/lab'

function sky(options: LabWeatherOptions) {
  const steps: LabStep[] = []
  const seen: { hidden: boolean }[] = []
  const scene = new Scene()
  const glass = new Mesh(new BoxGeometry(), new MeshStandardMaterial({ transparent: true }))
  const wall = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
  scene.add(glass, wall)
  const renderer = {
    shadowMap: { autoUpdate: true }, toneMapping: 0, getRenderTarget: () => null, setRenderTarget: vi.fn(), clear: vi.fn(),
    render: vi.fn(() => { seen.push({ hidden: !glass.visible && wall.visible }) }), getDrawingBufferSize: (v: { set: (x: number, y: number) => unknown }) => v.set(800, 600),
  }
  const camera = new PerspectiveCamera()
  camera.position.set(0, 5, 10)
  const stage = { scene, camera, renderer, controls: { target: new Vector3() }, onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const w = weather(stage, options)
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) for (const s of steps) s(0.05, t) }
  return { w, run, seen, glass, wall, renderer, shares: scene.userData as LabSceneShares }
}

describe('fx.weather', () => {
  it('blows for the whole scene and says how hard it rains', () => {
    const { w, run, shares } = sky({ rain: 2, wind: [5, 0, 1] })
    run(0.1)
    expect(shares.wind!.toArray()).toEqual([5, 0, 1])
    expect(shares.rain).toBe(1)
    w.rain = 0.3
    w.wind = [1, 0, 0]
    run(0.1)
    expect(shares.rain).toBe(0.3)
    expect(shares.wind!.x).toBe(1)
  })
  it('lets snow lie little by little, washes it off by rain, and begins anew', () => {
    const { w, run } = sky({ snow: 1 })
    run(5)
    expect(w.lies).toBeGreaterThan(0.1)
    run(30)
    expect(w.lies).toBe(1)
    w.snow = 0
    w.rain = 1
    run(12)
    expect(w.lies).toBe(0)
    expect(w.wet).toBe(1)
    w.reset()
    expect([w.snow, w.rain, w.lies, w.wet]).toEqual([1, 0, 0, 0])
  })
  it('looks from above a few times a second, through what is see-through, and leaves the scene as it was', () => {
    const { run, seen, glass, renderer } = sky({ rain: 1 })
    run(1)
    expect(seen.length).toBeGreaterThan(2)
    expect(seen.length).toBeLessThan(7)
    expect(seen.every((s) => s.hidden)).toBe(true)
    expect(glass.visible).toBe(true)
    expect(renderer.shadowMap.autoUpdate).toBe(true)
  })
  it('costs no picture from above when nothing falls', () => {
    const { run, seen } = sky({ wind: [9, 0, 0] })
    run(1)
    expect(seen).toHaveLength(0)
  })
})

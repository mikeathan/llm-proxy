import { BoxGeometry, Color, Mesh, MeshStandardMaterial, PerspectiveCamera, Scene, ShaderLib, Vector3 } from 'three'
import { lookOf, tableOf } from '../../../lab/city/look'
import { describe, expect, it, vi } from 'vitest'
import { lowPoly } from '../../../lab/looks/lowPoly'
import { weather } from '../../../lab/sky/weather'
import type { LabSceneShares, LabStage, LabStep, LabWeatherOptions } from '../../../types/lab'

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
  return { w, run, seen, glass, wall, scene, renderer, shares: scene.userData as LabSceneShares }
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
    expect(w.lies).toBeGreaterThan(0.5)
    run(30)
    expect(w.lies).toBe(1)
    w.snow = 0
    w.rain = 1
    run(12)
    expect(w.lies).toBe(0)
    expect(w.wet).toBe(1)
    w.reset()
    expect([w.snow, w.rain, w.wet]).toEqual([1, 0, 0])
    // A winter's day does not begin on bare ground.
    expect(w.lies).toBeGreaterThan(0)
    expect(w.lies).toBeLessThan(0.5)
  })
  it('keeps apart the shaders of two surfaces that name none of their own, or one is drawn with that of the other', () => {
    const { scene, run, wall } = sky({ rain: 1 })
    const [bricks, glazed] = ['bricks', 'glazed'].map(() => new Mesh(new BoxGeometry(), new MeshStandardMaterial())) as [Mesh<BoxGeometry, MeshStandardMaterial>, Mesh<BoxGeometry, MeshStandardMaterial>]
    bricks.material.onBeforeCompile = (s) => { s.fragmentShader += '// bricks' }
    glazed.material.onBeforeCompile = (s) => { s.fragmentShader += '// glazed' }
    scene.add(bricks, glazed)
    run(0.1)
    const keys = [wall, bricks, glazed].map((m) => (m.material as MeshStandardMaterial).customProgramCacheKey())
    expect(new Set(keys).size).toBe(3)
    // Two plain ones still share a shader: one is made for all of them.
    const plain = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    scene.add(plain)
    run(0.5)
    expect(plain.material.customProgramCacheKey()).toBe(keys[0])
  })
  it('lays snow and water over what a surface paints itself, or the ground would cover them again', () => {
    const { scene, run } = sky({ snow: 1 })
    const own = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    own.material.onBeforeCompile = (s) => { s.fragmentShader = s.fragmentShader.replace('#include <color_fragment>', '#include <color_fragment>\n diffuseColor.rgb = ground;') }
    own.material.userData.weather = false
    scene.add(own)
    run(1)
    const shader = { uniforms: {}, vertexShader: 'void main() { #include <project_vertex> }', fragmentShader: 'void main() {\n#include <color_fragment>\n#include <roughnessmap_fragment>\n#include <metalnessmap_fragment>\n}' }
    own.material.onBeforeCompile(shader as never, {} as never)
    expect(shader.fragmentShader.indexOf('weatherSnow = smoothstep')).toBeGreaterThan(shader.fragmentShader.indexOf('diffuseColor.rgb = ground'))
  })
  it('lays them over a surface that works out for itself how rough it is, and over the houses of a city', () => {
    const { scene, run } = sky({ snow: 1 })
    const own = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    own.material.onBeforeCompile = (s) => { s.fragmentShader = s.fragmentShader.replace('#include <roughnessmap_fragment>', 'float roughnessFactor = 0.3;') }
    const { walls } = lookOf(tableOf(1), { top: new Color(), horizon: new Color() }, 1)
    const house = new Mesh(new BoxGeometry(), walls)
    scene.add(own, house)
    run(1)
    for (const { material } of [own, house]) {
      const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader }
      material.onBeforeCompile(shader as never, {} as never)
      expect(shader.fragmentShader.split('weatherSnow = smoothstep')).toHaveLength(2)
    }
  })
  it('melts the snow where something burns or heat struck, until a restart', () => {
    const { w, run, scene, shares } = sky({ snow: 1 })
    const mesh = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    scene.add(mesh)
    run(1)
    const shader = { uniforms: {} as Record<string, { value: { x: number; y: number }[] }>, vertexShader: '', fragmentShader: '' }
    mesh.material.onBeforeCompile(shader as never, {} as never)
    const melted = () => shader.uniforms.weatherHeat!.value.filter((s) => (s as unknown as { w: number }).w > 0)
    expect(melted()).toHaveLength(0)
    shares.field!.strike({ id: 1, x: 3, z: 4, radius: 30, heat: 12, force: () => 1 })
    expect(melted()).toEqual([expect.objectContaining({ x: 3, y: 4, w: 12 })])
    shares.field!.add({ fire: () => ({ x: -200, z: 0 }) })
    run(1)
    expect(melted().length).toBe(2)
    w.reset()
    expect(melted()).toHaveLength(0)
  })
  it('gives no snow back where it melted, however many fires there are', () => {
    const { scene, run, shares } = sky({ snow: 1 })
    const mesh = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    scene.add(mesh)
    run(1)
    const shader = { uniforms: {} as Record<string, { value: { x: number; y: number; w: number }[] }>, vertexShader: '', fragmentShader: '' }
    mesh.material.onBeforeCompile(shader as never, {} as never)
    const places = Array.from({ length: 30 }, (_v, i) => [(i % 6) * 40, Math.floor(i / 6) * 40] as const)
    for (const [x, z] of places) shares.field!.ignite(x, z)
    const spots = shader.uniforms.weatherHeat!.value
    for (const [x, z] of places) expect(spots.some((s) => s.w > 0 && Math.hypot(s.x - x, s.y - z) <= s.w * 0.7)).toBe(true)
  })
  it('covers the ground within half a minute even when little snow falls', () => {
    const { w, run } = sky({ snow: 0.15 })
    run(30)
    expect(w.lies).toBeGreaterThan(0.9)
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
  it('makes the surfaces of a dry scene ready for rain before the first picture, not when it begins to rain', () => {
    const { w, run, wall } = sky({})
    run(0.05)
    const { version } = wall.material
    expect(version).toBeGreaterThan(0)
    w.rain = 1
    run(1)
    expect(wall.material.version).toBe(version)
  })
  it('leaves a scene its low look, with the rain on it, but not a surface with a shader of the page', () => {
    const { run, wall, scene } = sky({ rain: 1 })
    const own = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    own.material.onBeforeCompile = () => {}
    scene.add(own)
    run(1)
    const [laid, mine] = [wall.material, own.material]
    lowPoly()(scene, () => {
      expect(wall.material).not.toBe(laid)
      expect(wall.material).toMatchObject({ flatShading: true, onBeforeCompile: laid.onBeforeCompile, customProgramCacheKey: laid.customProgramCacheKey })
      expect(own.material).toBe(mine)
    })
  })
  it('says how much light is seen in the air, and has lightning when it is asked for', () => {
    const { w, run, shares, scene } = sky({ dust: 0.4 })
    run(0.1)
    expect(shares.murk).toBe(0.4)
    expect(scene.children.some((o) => o.name === 'bolt')).toBe(false)
    expect(w.strike([1, 0, 2]).toArray()).toEqual([1, 0, 2])
    run(0.1)
    expect(shares.flash!.value).toBeGreaterThan(0)
    w.lightning = 3
    expect(w.lightning).toBe(1)
    w.reset()
    expect([w.lightning, shares.flash!.value]).toEqual([0, 0])
  })
  it('draws no flake as a great disc in front of the camera, and lets dust be large', () => {
    const { scene } = sky({ snow: 1, dust: 1 })
    const most = scene.children.flatMap((o) => ((o as Mesh).material as { uniforms?: { most?: { value: number } } } | undefined)?.uniforms?.most?.value ?? [])
    const [snow, dust] = most as [number, number]
    expect(snow).toBeLessThanOrEqual(0.02)
    expect(dust).toBeGreaterThan(snow)
  })
  it('takes a wind that is a vector', () => {
    const { shares } = sky({ wind: new Vector3(4, 0, 2) })
    expect(shares.wind!.toArray()).toEqual([4, 0, 2])
  })
  it('costs one picture from above, to be ready, when nothing falls', () => {
    const { run, seen } = sky({ wind: [9, 0, 0] })
    run(1)
    expect(seen).toHaveLength(1)
  })
})

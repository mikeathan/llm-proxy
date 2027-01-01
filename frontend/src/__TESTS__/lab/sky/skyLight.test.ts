import { Color, DirectionalLight, type Mesh, Scene, ShaderMaterial, SphereGeometry, Texture, Vector3 } from 'three'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { lightBySky } from '../../../lab/sky/skyLight'
import type { LabStage } from '../../../types/lab'

const made = vi.hoisted(() => ({ generators: 0, open: 0, targets: 0, ground: 0 }))
vi.mock('three', async (load) => ({
  ...(await load<typeof import('three')>()),
  PMREMGenerator: class {
    constructor() { made.generators++; made.open++ }
    fromScene(scene: Scene) { made.ground = ((scene.children[0] as Mesh).material as ShaderMaterial).uniforms.ground!.value.r; made.targets++; return { texture: { from: 'sky' }, dispose() { made.targets-- } } }
    dispose() { made.open-- }
  },
}))

const stageOf = (lit = true) => {
  const scene = new Scene()
  if (lit) scene.environment = new Texture()
  scene.environmentIntensity = 0.4
  return { scene, renderer: {} } as unknown as LabStage
}
const light = (stage: LabStage) => lightBySky(stage, new ShaderMaterial(), new SphereGeometry())

describe('the light of the sky', () => {
  beforeEach(() => { Object.assign(made, { generators: 0, open: 0, targets: 0, ground: 0 }) })
  it('is as strong with a second sky as with the first, and holds one picture', () => {
    const stage = stageOf()
    light(stage)
    const once = stage.scene.environmentIntensity
    expect(once).toBeGreaterThan(0.4)
    light(stage)
    expect(stage.scene.environmentIntensity).toBeCloseTo(once)
    expect(made.targets).toBe(1)
  })
  it('follows a change with one maker, which is gone after it', () => {
    const { follow } = light(stageOf())
    made.generators = 0
    for (let i = 0; i < 20; i++) follow(0.2, false)
    follow(0.2, true)
    expect(made).toMatchObject({ generators: 1, open: 0, targets: 1 })
  })
  it('leaves a scene alone that the page lights itself', () => {
    const stage = stageOf(false)
    light(stage)
    expect(stage.scene.environmentIntensity).toBe(0.4)
    expect(made.generators).toBe(0)
  })
  it('has the light that sunlit ground throws back, which under a black sky is all there is from below', () => {
    const under = (intensity: number, high: number) => {
      const stage = { ...stageOf(), sun: new DirectionalLight('#ffffff', intensity) } as LabStage
      lightBySky(stage, new ShaderMaterial({ uniforms: { horizon: { value: new Color('#050506') }, sun: { value: new Vector3(1, high, 0).normalize() } } }), new SphereGeometry())
      return made.ground * stage.scene.environmentIntensity
    }
    expect(under(3, 1)).toBeGreaterThan(0.1)
    expect(under(3, 1)).toBeGreaterThan(under(1, 1))
    expect(under(3, -1)).toBe(0)
  })
})

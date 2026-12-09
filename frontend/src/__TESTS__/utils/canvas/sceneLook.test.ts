import { DirectionalLight, type Group, Mesh, MeshPhysicalMaterial, MeshStandardMaterial, ShadowMaterial, type Scene as ThreeScene } from 'three'
import { describe, expect, it } from 'vitest'
import { parseScene } from '../../../utils/canvas/scene'
import { buildWorld, frameOf, ROOT } from '../../../utils/canvas/sceneWorld'

// The look of a scene needs no WebGL to check: buildWorld makes plain three.js objects (materials, lights, a ground) from a checked scene.
const build = (src: unknown) => {
  const r = parseScene(JSON.stringify(src))
  if (!r.ok) throw new Error(r.problem)
  return buildWorld(r.scene).world
}
const solids = (w: ThreeScene) => (w.getObjectByName(ROOT) as Group).children.filter((c): c is Mesh => c instanceof Mesh)
const ground = (w: ThreeScene) => w.children.find((c): c is Mesh => c instanceof Mesh && c.userData.stage === true)
const key = (w: ThreeScene) => w.children.find((c): c is DirectionalLight => c instanceof DirectionalLight) as DirectionalLight

describe('materials', () => {
  const one = (material?: string, extra: object = {}) => solids(build({ objects: [{ shape: 'sphere', material, ...extra }] }))[0] as Mesh
  it('gives a solid with no word a satin standard material that casts and receives shadows', () => {
    const m = one()
    expect(m.material).toBeInstanceOf(MeshStandardMaterial)
    expect((m.material as MeshStandardMaterial).roughness).toBe(0.5)
    expect([m.castShadow, m.receiveShadow]).toEqual([true, true])
  })
  it('makes metal fully metallic, glossy a clearcoat, matte rough', () => {
    expect((one('metal').material as MeshStandardMaterial).metalness).toBe(1)
    expect(one('glossy').material).toBeInstanceOf(MeshPhysicalMaterial)
    expect((one('matte').material as MeshStandardMaterial).roughness).toBeGreaterThan(0.8)
  })
  it('makes glass see-through and glow bright, and neither casts a shadow', () => {
    const glass = one('glass')
    expect([(glass.material as MeshStandardMaterial).transparent, (glass.material as MeshStandardMaterial).opacity, glass.castShadow]).toEqual([true, 0.3, false])
    const glow = one('glow', { color: 'red' })
    expect((glow.material as MeshStandardMaterial).emissiveIntensity).toBeGreaterThan(0)
    expect((glow.material as MeshStandardMaterial).emissive.getHex()).toBe((glow.material as MeshStandardMaterial).color.getHex())
    expect(glow.castShadow).toBe(false)
  })
  it('lets an opacity the model wrote override glass, and a faint solid casts no shadow', () => {
    expect((one('glass', { opacity: 0.6 }).material as MeshStandardMaterial).opacity).toBe(0.6)
    const faint = one(undefined, { opacity: 0.4 })
    expect([(faint.material as MeshStandardMaterial).transparent, faint.castShadow]).toEqual([true, false])
  })
  it('lets a plane receive shadows and cast none', () => {
    const p = solids(build({ objects: [{ shape: 'plane', size: [5, 5, 1] }] }))[0] as Mesh
    expect([p.castShadow, p.receiveShadow]).toEqual([false, true])
  })
})

describe('staging', () => {
  const scene = { objects: [{ shape: 'box', position: [0, 1, 0] }, { shape: 'sphere', position: [4, 0.5, 2] }] }
  it('puts a shadow-only ground a hair under the lowest solid', () => {
    const w = build(scene)
    const g = ground(w) as Mesh
    expect(g.material).toBeInstanceOf(ShadowMaterial)
    const lowest = Math.min(...solids(w).map((m) => m.position.y - 0.5))
    expect(g.position.y).toBeLessThan(lowest)
    expect(g.position.y).toBeGreaterThan(lowest - 0.1)
  })
  it('has no ground when the scene says false', () => {
    expect(ground(build({ ...scene, ground: false }))).toBeUndefined()
  })
  it('frames the solids only: the ground and lights do not change the frame', () => {
    const bare = frameOf(build({ ...scene, ground: false }))
    const staged = frameOf(build(scene))
    expect(staged.radius).toBeCloseTo(bare.radius, 6)
    expect(staged.centre.distanceTo(bare.centre)).toBeLessThan(1e-9)
  })
  it('fits the key light shadow camera to the framed scene, however big', () => {
    for (const span of [4, 400]) {
      const w = build({ objects: [{ shape: 'box', position: [-span, 0, 0] }, { shape: 'box', position: [span, 0, 0] }] })
      const { radius } = frameOf(w)
      const cam = key(w).shadow.camera
      expect(cam.right).toBeGreaterThanOrEqual(radius)
      expect(cam.top).toBeGreaterThanOrEqual(radius)
      expect(cam.far).toBeGreaterThan(key(w).position.distanceTo(key(w).target.position) + radius)
      expect(cam.near).toBeLessThan(key(w).position.distanceTo(key(w).target.position) - radius)
    }
  })
  it('lights each scene by its word and casts shadows from one key light', () => {
    const colour = (lighting: string) => key(build({ ...scene, lighting })).color.getHex()
    expect(new Set([colour('studio'), colour('sunset'), colour('night')]).size).toBe(3)
    expect(key(build(scene)).castShadow).toBe(true)
  })
  it('keeps a crowded scene on the coarse geometry', () => {
    const many = (n: number) => solids(build({ objects: Array.from({ length: n }, (_, i) => ({ shape: 'sphere', position: [i, 0, 0] })) }))[0] as Mesh
    expect(many(80).geometry.attributes.position!.count).toBeLessThan(many(3).geometry.attributes.position!.count)
  })
})

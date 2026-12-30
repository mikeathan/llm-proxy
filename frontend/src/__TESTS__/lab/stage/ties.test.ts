import { describe, expect, it } from 'vitest'
import { BoxGeometry, Group, Mesh, MeshStandardMaterial, Scene, ShaderMaterial } from 'three'
import { breakTies } from '../../../lab/stage/ties'

const box = (material: MeshStandardMaterial | ShaderMaterial) => new Mesh(new BoxGeometry(), material)

describe('two faces on one plane', () => {
  it('puts what was added later in front, the same at every picture', () => {
    const [hull, stripe] = [new MeshStandardMaterial(), new MeshStandardMaterial()]
    const scene = new Scene().add(new Group().add(box(hull), box(stripe)))
    breakTies(scene)
    breakTies(scene)
    expect(hull.polygonOffset).toBe(false)
    expect(stripe.polygonOffset).toBe(true)
    expect(stripe.polygonOffsetUnits).toBeLessThan(0)
    expect(stripe.polygonOffsetFactor).toBeLessThan(0)
  })

  it('keeps the offsets small however many materials there are, and never puts a later one behind an earlier', () => {
    const materials = Array.from({ length: 40 }, () => new MeshStandardMaterial())
    const scene = new Scene().add(...materials.map(box))
    breakTies(scene)
    const units = materials.map((m) => (m.polygonOffset ? m.polygonOffsetUnits : 0))
    expect(Math.min(...units)).toBe(-16)
    for (let i = 1; i < units.length; i++) expect(units[i]).toBeLessThanOrEqual(units[i - 1]!)
  })

  it('counts each object by itself, its inner groups with it', () => {
    const others = Array.from({ length: 20 }, () => new MeshStandardMaterial())
    const [hull, stripe] = [new MeshStandardMaterial(), new MeshStandardMaterial()]
    const scene = new Scene().add(new Group().add(...others.map(box)), new Group().add(box(hull), new Group().add(box(stripe))))
    breakTies(scene)
    expect(hull.polygonOffset).toBe(false)
    expect(stripe.polygonOffsetUnits).toBeLessThan(0)
  })

  it('leaves alone a shader of the page and an offset the page set itself', () => {
    const shader = new ShaderMaterial()
    const own = new MeshStandardMaterial({ polygonOffset: true, polygonOffsetUnits: 7 })
    const scene = new Scene().add(box(new MeshStandardMaterial()), box(shader), box(own))
    breakTies(scene)
    expect(shader.polygonOffset).toBe(false)
    expect(own.polygonOffsetUnits).toBe(7)
  })

  it('gives a material that was added later a place of its own, a copy too', () => {
    const [first, second] = [new MeshStandardMaterial(), new MeshStandardMaterial()]
    const scene = new Scene().add(box(first), box(second))
    breakTies(scene)
    const copy = second.clone()
    scene.add(box(copy))
    breakTies(scene)
    expect(copy.polygonOffsetUnits).toBeLessThan(second.polygonOffsetUnits)
  })
})

import { BoxGeometry, BufferAttribute, BufferGeometry, Color, CylinderGeometry, InstancedMesh, Mesh, MeshStandardMaterial, PlaneGeometry, Scene, ShaderMaterial, SphereGeometry, Texture, TorusGeometry, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { box } from '../../../lab/looks/surfaces'
import { lowered, lowPoly } from '../../../lab/looks/lowPoly'

const triangles = (g: BufferGeometry) => (g.index?.count ?? g.attributes.position!.count) / 3
const sizeOf = (g: BufferGeometry) => { g.computeBoundingBox(); return g.boundingBox!.getSize(new Vector3()) }

describe('a shape with fewer faces', () => {
  it.each([['a ball', new SphereGeometry(2, 48, 32)], ['a ring', new TorusGeometry(3, 1, 24, 64)], ['a wide ground', new PlaneGeometry(100, 100, 127, 127)]])('%s keeps its size and a fraction of its triangles', (_name, shape) => {
    const low = lowered(shape)!
    expect(triangles(low)).toBeLessThan(triangles(shape) / 3)
    const [was, is] = [sizeOf(shape), sizeOf(low)]
    for (const axis of ['x', 'y', 'z'] as const) expect(Math.abs(is[axis] - was[axis])).toBeLessThanOrEqual(was[axis] * 0.16)
    expect([...low.attributes.position!.array].every(Number.isFinite)).toBe(true)
    expect(low.attributes.uv!.count).toBe(low.attributes.position!.count)
  })

  it('makes few sides of a round pillar, and bevelled edges plain', () => {
    expect(triangles(lowered(new CylinderGeometry(1, 1, 4, 48))!)).toBeLessThan(60)
    expect(triangles(lowered(box(2, 2, 2))!)).toBeLessThan(120)
  })

  it('leaves alone what is low already, and what it does not know', () => {
    expect(lowered(new BoxGeometry())).toBeNull()
    expect(lowered(new BufferGeometry())).toBeNull()
    const own = new SphereGeometry(1, 32, 32)
    own.setAttribute('mine', new BufferAttribute(new Float32Array(own.attributes.position!.count), 1))
    expect(lowered(own)).toBeNull()
  })
})

describe('a scene drawn low', () => {
  const ball = () => new Mesh(new SphereGeometry(1, 32, 24), new MeshStandardMaterial({ color: '#ff0000', map: new Texture() }))

  it('has its own shapes and materials back after the picture, also when drawing fails', () => {
    const scene = new Scene()
    const mesh = ball()
    const { geometry, material } = mesh
    scene.add(mesh)
    const draw = lowPoly()
    draw(scene, () => {
      expect(triangles(mesh.geometry)).toBeLessThan(triangles(geometry))
      expect(mesh.material).toMatchObject({ flatShading: true, map: material.map })
    })
    expect(() => draw(scene, () => { throw new Error('lost') })).toThrow('lost')
    expect(mesh.geometry).toBe(geometry)
    expect(mesh.material).toBe(material)
    expect(material.flatShading).toBe(false)
  })

  it('follows what the page changes: colours, see-through, and points it moves', () => {
    const scene = new Scene()
    const mesh = ball()
    scene.add(mesh)
    const draw = lowPoly()
    draw(scene, () => {})
    Object.assign(mesh.material, { opacity: 0.3, transparent: true }).color.set('#0000ff')
    mesh.geometry.attributes.position!.needsUpdate = true
    const { geometry } = mesh
    draw(scene, () => {
      expect(mesh.material.color.getHexString()).toBe('0000ff')
      expect(mesh.material).toMatchObject({ opacity: 0.3, transparent: true })
      expect(mesh.geometry).toBe(geometry)
    })
  })

  it('gives a ready surface its plain colour, keeps copies, and leaves shaders and what has a low look of its own', () => {
    const scene = new Scene()
    const surface = new MeshStandardMaterial({ map: new Texture() })
    surface.userData.plain = new Color('#336699')
    const many = new InstancedMesh(new SphereGeometry(1, 32, 24), surface, 5)
    const water = new Mesh(new PlaneGeometry(1, 1, 40, 40), new ShaderMaterial())
    const low = vi.fn()
    const city = ball()
    city.userData.low = low
    scene.add(many, water, city)
    const [sea, town] = [water.geometry, city.geometry]
    lowPoly()(scene, () => {
      expect((many.material as MeshStandardMaterial).color.getHexString()).toBe('336699')
      expect((many.material as MeshStandardMaterial).map).toBeNull()
      expect(many.count).toBe(5)
      expect([water.geometry, city.geometry]).toEqual([sea, town])
      expect(low.mock.calls).toEqual([[true]])
    })
    expect(low.mock.calls).toEqual([[true], [false]])
  })
})

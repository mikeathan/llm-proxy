import { describe, expect, it } from 'vitest'
import { BoxGeometry, type BufferGeometry, type DataTexture, type MeshStandardMaterial, Mesh, PerspectiveCamera, PlaneGeometry, Scene, SphereGeometry, Vector3, type WebGLRenderer } from 'three'
import { STUFF } from '../../../lab/physics/materials'
import { box, fit, laidOn, surface, SURFACES } from '../../../lab/looks/surfaces'

const bytes = (t: unknown) => (t as DataTexture).image.data as Uint8Array

describe('a wide ground that a page lays itself', () => {
  const one = new Vector3(1, 1, 1)
  it('has its picture laid again and again by its real size, along each side', () => {
    expect(laidOn(new PlaneGeometry(200, 50).rotateX(-Math.PI / 2), one, 1)).toEqual([40, 10])
    expect(laidOn(new PlaneGeometry(200, 50), one, 1)).toEqual([40, 10])
    expect(laidOn(new PlaneGeometry(10, 10).rotateX(-Math.PI / 2), new Vector3(20, 1, 20), 2)).toEqual([20, 20])
    const hilly = new PlaneGeometry(100, 100, 20, 20).rotateX(-Math.PI / 2)
    const at = hilly.attributes.position!
    for (let i = 0; i < at.count; i++) at.setY(i, 15 * Math.sin(at.getX(i) / 20))
    expect(laidOn(hilly, one, 1)).toEqual([20, 20])
  })
  it('is left alone where it is small, laid by its page already, or no ground', () => {
    expect(laidOn(new PlaneGeometry(8, 8), one, 1)).toBeNull()
    expect(laidOn(fit(new PlaneGeometry(200, 200)), one, 1)).toBeNull()
    expect(laidOn(new BoxGeometry(200, 200, 200), one, 1)).toBeNull()
    expect(laidOn(new SphereGeometry(100), one, 1)).toBeNull()
  })

  /** One material on all these shapes, the picture of it after the one at `first` is drawn. */
  const drawn = (shapes: BufferGeometry[], first: number) => {
    const [scene, m] = [new Scene(), surface('concrete') as MeshStandardMaterial]
    const all = shapes.map((shape) => new Mesh(shape, m))
    scene.add(...all)
    for (const on of [all[first]!, ...all]) m.onBeforeRender({} as WebGLRenderer, scene, new PerspectiveCamera(), on.geometry, on, null as never)
    return m.map!.repeat.toArray()
  }
  it('comes out the same whichever of the things that share its surface is drawn first', () => {
    const [ground, yard, wall] = [new PlaneGeometry(200, 50), new PlaneGeometry(40, 40), new BoxGeometry(6, 3, 0.3)]
    expect(drawn([ground], 0)).toEqual([40, 10])
    for (const first of [0, 1]) expect(drawn([ground, yard], first)).toEqual([40, 10])
    // A wall would be covered in crumbs by what is laid for the ground.
    for (const first of [0, 1]) expect(drawn([ground, wall], first)).toEqual([1, 1])
  })
})

describe('the ready surfaces', () => {
  it.each(SURFACES)('%s has colour and relief that vary, and no seam where it repeats', (kind) => {
    const m = surface(kind)
    expect(m.roughnessMap).toBeTruthy()
    for (const map of [m.map, m.normalMap]) expect(new Set(bytes(map)).size).toBeGreaterThan(8)
    // The jump from the last column to the first is no greater than the jumps inside.
    const data = bytes(m.map)
    const side = (m.map as DataTexture).image.width
    const jump = (a: number, b: number) => { let sum = 0; for (let y = 0; y < side; y++) sum += Math.abs(data[(y * side + a) * 4]! - data[(y * side + b) * 4]!); return sum / side }
    const inside = Math.max(...Array.from({ length: side - 1 }, (_, x) => jump(x, x + 1)))
    expect(jump(side - 1, 0)).toBeLessThanOrEqual(inside + 4)
  })

  it('takes a colour, shares the pictures of two that are alike, and leaves each its own settings', () => {
    const [a, b, red] = [surface('concrete'), surface('concrete'), surface('concrete', { color: '#ff0000' })]
    expect(a).not.toBe(b)
    expect(a.map).toBe(b.map)
    expect(bytes(red.map)[0]!).toBeGreaterThan(3 * bytes(red.map)[1]!)
  })

  it('works the relief of a kind out once, whatever its colours', () => {
    const [plain, red] = [surface('stone'), surface('stone', { color: '#ff0000', color2: '#00ff00' })]
    expect(red.normalMap).toBe(plain.normalMap)
    expect(red.roughnessMap).toBe(plain.roughnessMap)
    expect(red.map).not.toBe(plain.map)
  })

  it('repeats for one material and not for the others', () => {
    const [often, once] = [surface('wood', { repeat: 3 }), surface('wood')]
    expect([often.map!.repeat.x, often.normalMap!.repeat.x, once.map!.repeat.x]).toEqual([3, 3, 1])
    expect(bytes(often.map)).toBe(bytes(once.map))
  })

  it.each([...Object.keys(STUFF), 'sand', 'constructor'])('draws %s, a surface or not, in the colour that was asked for', (name) => {
    const m = surface(name as 'brick', { color: '#ff0000', repeat: 2 })
    expect(m.map!.repeat.x).toBe(2)
    expect(m.normalMap).toBeTruthy()
    expect((m.userData.plain as { getHexString(): string }).getHexString()).toBe('ff0000')
  })

  it('gives one there is not a single colour, and cloth the look of fabric', () => {
    const data = bytes(surface('snow' as 'brick', { color: '#ff0000' }).map)
    expect(data.every((v, i) => i % 4 === 0 || i % 4 === 3 || v === 0)).toBe(true)
    expect(surface('cloth' as 'brick').map).toBe(surface('fabric').map)
  })

  it('lays a texture in the same size on a large and a small face', () => {
    const uv = fit(new BoxGeometry(6, 2, 2), 2).attributes.uv!
    const us = Array.from({ length: uv.count }, (_, i) => uv.getX(i))
    const vs = Array.from({ length: uv.count }, (_, i) => uv.getY(i))
    expect(Math.max(...us) - Math.min(...us)).toBeCloseTo(3)
    expect(Math.max(...vs) - Math.min(...vs)).toBeCloseTo(1)
  })

  it('rounds the edges of a box and keeps its size', () => {
    const g = box(4, 2, 1)
    g.computeBoundingBox()
    expect(g.boundingBox!.max.toArray().map((v) => Number(v.toFixed(3)))).toEqual([2, 1, 0.5])
    expect(g.attributes.position!.count).toBeGreaterThan(36)
  })
})

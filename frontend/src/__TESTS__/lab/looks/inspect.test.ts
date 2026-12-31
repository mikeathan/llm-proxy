import { beforeEach, describe, expect, it } from 'vitest'
import { BoxGeometry, DoubleSide, FrontSide, InstancedMesh, Mesh, MeshStandardMaterial, PerspectiveCamera, Scene, ShaderMaterial, SphereGeometry, Vector3 } from 'three'
import { hit, insides, seeThrough, sectionPlane, sizeOf, wireframe } from '../../../lab/looks/inspect'

describe('looking into a scene', () => {
  let scene: Scene
  let solid: Mesh<BoxGeometry, MeshStandardMaterial>
  beforeEach(() => {
    scene = new Scene()
    solid = new Mesh(new BoxGeometry(4, 2, 6), new MeshStandardMaterial())
    const sky = new Mesh(new SphereGeometry(500), new MeshStandardMaterial())
    sky.userData.backdrop = true
    scene.add(solid, sky)
  })
  const cameraAt = (x: number, y: number, z: number) => {
    const c = new PerspectiveCamera(45, 1, 0.1, 1000)
    c.position.set(x, y, z)
    c.lookAt(0, 0, 0)
    c.updateMatrixWorld()
    return c
  }

  it('measures the whole without the backdrop', () => {
    expect(sizeOf(scene)!.getSize(new Vector3()).toArray()).toEqual([4, 2, 6])
    expect(sizeOf(new Scene())).toBeNull()
  })

  it('measures the things on a wide water and not the water; a tank they fill is measured with it', () => {
    const water = new Mesh(new BoxGeometry(400, 0.1, 400), new MeshStandardMaterial())
    water.userData.water = true
    scene.add(water)
    expect(sizeOf(scene)!.getSize(new Vector3()).toArray()).toEqual([4, 2, 6])
    water.scale.set(0.02, 1, 0.02)
    expect(sizeOf(scene)!.getSize(new Vector3()).x).toBe(8)
    scene.remove(solid)
    expect(sizeOf(scene)!.getSize(new Vector3()).x).toBe(8)
  })

  it('draws the solids as their wires and puts them back, copies too', () => {
    const many = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 3)
    scene.add(many)
    const off = wireframe(scene)
    expect([solid.material.wireframe, (many.material as MeshStandardMaterial).wireframe]).toEqual([true, true])
    off()
    expect([solid.material.wireframe, (many.material as MeshStandardMaterial).wireframe]).toEqual([false, false])
  })

  it('draws what it sees through after the water, which would paint over it, and only while it does', () => {
    const water = new Mesh(new BoxGeometry(400, 0.1, 400), new ShaderMaterial())
    water.renderOrder = 1
    scene.add(water)
    solid.renderOrder = 2
    const off = seeThrough(scene)
    expect(solid.renderOrder).toBeGreaterThan(2)
    expect(water.renderOrder).toBe(1)
    off()
    expect(solid.renderOrder).toBe(2)
  })

  it('makes solids see-through and puts them back as they were', () => {
    const glass = new MeshStandardMaterial({ transparent: true, opacity: 0.6 })
    scene.add(new Mesh(new BoxGeometry(), glass))
    const off = seeThrough(scene)
    expect(solid.material.opacity).toBeLessThan(0.5)
    off()
    expect([solid.material.opacity, solid.material.transparent, solid.material.depthWrite]).toEqual([1, false, true])
    expect([glass.opacity, glass.transparent]).toEqual([0.6, true])
  })

  it('shows the inner side of what is cut open, and only then', () => {
    const off = insides(scene)
    expect(solid.material.side).toBe(DoubleSide)
    off()
    expect(solid.material.side).toBe(FrontSide)
  })

  it('cuts from one side of the scene to the other', () => {
    const size = sizeOf(scene)!
    const kept = (part: number, x: number) => sectionPlane(size, 'x', part).distanceToPoint(new Vector3(x, 0, 0)) >= 0
    expect([kept(1, 1.9), kept(0.5, 1), kept(0.5, -1), kept(0, -1.9)]).toEqual([true, false, true, false])
  })

  it('finds the place under a press, and never the backdrop', () => {
    const camera = cameraAt(0, 0, 20)
    expect(hit(scene, camera, 0, 0)!.z).toBeCloseTo(3)
    expect(hit(scene, camera, 0.95, 0.95)).toBeNull()
  })

  it('reaches what the page adds after the switch, and a copy of what was changed is not changed twice', () => {
    const off = seeThrough(scene), wires = wireframe(scene)
    const later = new Mesh(new BoxGeometry(), new MeshStandardMaterial())
    const copy = solid.clone()
    copy.material = solid.material.clone()
    scene.add(later, copy)
    off.more()
    wires.more()
    expect([later.material.opacity, later.material.wireframe]).toEqual([solid.material.opacity, true])
    expect(copy.material.opacity).toBe(solid.material.opacity)
    off()
    wires()
    for (const mesh of [solid, later, copy]) expect([mesh.material.opacity, mesh.material.transparent, mesh.material.wireframe, mesh.renderOrder]).toEqual([1, false, false, 0])
  })

  it('leaves no copy changed that was made while the switch was on and not yet come upon', () => {
    const off = seeThrough(scene)
    const copy = new Mesh(solid.geometry, solid.material.clone())
    scene.add(copy)
    off()
    expect([copy.material.opacity, copy.material.transparent]).toEqual([1, false])
  })
})

import { beforeEach, describe, expect, it } from 'vitest'
import { BoxGeometry, DoubleSide, FrontSide, InstancedMesh, type LineSegments, Matrix4, Mesh, MeshStandardMaterial, PerspectiveCamera, Scene, SphereGeometry, Vector3 } from 'three'
import { pointsOf } from '../../lab/framing'
import { edgesOf, flatten, hit, insides, seeThrough, sectionPlane, sizeOf } from '../../lab/inspect'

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

  it('draws the twelve edges of a box, of each copy too, and does not count them as part of the scene', () => {
    const many = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 3)
    for (let i = 0; i < 3; i++) many.setMatrixAt(i, new Matrix4().makeTranslation(i * 10, 0, 0))
    scene.add(many)
    const before = pointsOf(scene).length
    const off = edgesOf(scene)
    const lines = (of: Mesh) => (of.children[0] as LineSegments).geometry.attributes.position!.count / 2
    expect(lines(solid)).toBe(12)
    expect(lines(many)).toBe(36)
    expect(pointsOf(scene)).toHaveLength(before)
    off()
    expect(solid.children).toHaveLength(0)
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

  it('finds the place under a press, in the drawn and in the flat view, and never the backdrop', () => {
    const camera = cameraAt(0, 0, 20)
    expect(hit(scene, camera, 0, 0)!.z).toBeCloseTo(3)
    expect(hit(scene, camera, 0.95, 0.95)).toBeNull()
    flatten(camera, 20)
    expect(hit(scene, camera, 0, 0)!.z).toBeCloseTo(3)
    const [near, far] = [new Vector3(2, 0, 3).project(camera), new Vector3(2, 0, -3).project(camera)]
    expect(near.x).toBeCloseTo(far.x)
  })
})

import { describe, expect, it } from 'vitest'
import { BoxGeometry, Mesh, MeshBasicMaterial, PerspectiveCamera, PlaneGeometry, Scene, SphereGeometry, Vector3 } from 'three'
import { ballOf, frameCamera, nearOf, pointsOf } from '../../../lab/camera/framing'

const FROM = new Vector3(0.45, 0.4, 1)
const mesh = (shape: BoxGeometry | PlaneGeometry | SphereGeometry) => new Mesh(shape, new MeshBasicMaterial())
/** How much of the picture the points take, from 0 to 1, and whether all are in it. */
function seen(scene: Scene, aspect: number) {
  const camera = new PerspectiveCamera(45, aspect, 0.05, 5000)
  const points = pointsOf(scene)
  const target = frameCamera(camera, points, FROM)!
  camera.lookAt(target)
  camera.updateMatrixWorld()
  const at = points.map((p) => p.clone().project(camera))
  const reach = (of: 'x' | 'y') => Math.max(...at.map((p) => Math.abs(p[of])))
  return { wide: reach('x'), tall: reach('y') }
}

describe('how near the camera sees', () => {
  it('goes by the distance, and shows the ground at the feet of one who stands on it', () => {
    expect(nearOf(480, 220)).toBeCloseTo(4.8)
    expect(nearOf(280, 0.34)).toBeLessThan(0.34)
    // Seen from the side at the height of the ground, a scene does not flicker.
    expect(nearOf(1000, 0)).toBeGreaterThanOrEqual(0.5)
  })

  it('cuts no tree of a land open, however far off what is looked at', () => {
    expect(nearOf(400, 5, 1)).toBeCloseTo(0.4)
    // Still never nearer than a share of the distance, or far things flicker.
    expect(nearOf(4000, 5, 1)).toBeCloseTo(2)
    expect(nearOf(10, 5, 1)).toBeCloseTo(0.1)
  })
})

describe('framing a scene', () => {
  for (const [name, shape] of [['a flat one', new PlaneGeometry(60, 60).rotateX(-Math.PI / 2)], ['a ball', new SphereGeometry(3)], ['a tower', new BoxGeometry(1, 20, 1)]] as const) {
    for (const aspect of [2, 0.7]) it(`fills the picture with ${name}, ${aspect} wide`, () => {
      const scene = new Scene().add(mesh(shape))
      const { wide, tall } = seen(scene, aspect)
      expect(Math.max(wide, tall)).toBeGreaterThan(0.9)
      expect(Math.max(wide, tall)).toBeLessThanOrEqual(1)
    })
  }

  it('leaves the backdrop and what is hidden out', () => {
    const [sky, hidden] = [mesh(new SphereGeometry(900)), mesh(new BoxGeometry(500, 1, 1))]
    sky.userData.backdrop = true
    hidden.visible = false
    const scene = new Scene().add(mesh(new BoxGeometry(2, 2, 2)), sky, hidden)
    expect(ballOf(pointsOf(scene))!.radius).toBeLessThan(2)
    expect(ballOf(pointsOf(new Scene()))).toBeNull()
  })
})

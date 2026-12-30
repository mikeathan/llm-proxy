import { Object3D, PerspectiveCamera, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { between, flightOf } from '../../../lab/camera/flight'

const side = (v: Vector3) => (Math.atan2(v.x, v.z) * 180) / Math.PI
function eye(at: [number, number, number]) {
  const camera = new PerspectiveCamera()
  camera.position.set(...at)
  const controls = { target: new Vector3() }
  return { camera, controls, flight: flightOf({ camera, controls }) }
}

describe('the way of the camera', () => {
  it('goes round what it looks at the short way, and never through it or over its top', () => {
    const [from, to] = [new Vector3(55, 38, -75), new Vector3(70, 340, 260)]
    let last = side(from)
    for (let t = 0; t <= 1.0001; t += 0.01) {
      const p = between(from, to, t)
      expect(p.length()).toBeGreaterThan(from.length() - 1)
      const turned = Math.abs(((side(p) - last + 540) % 360) - 180)
      expect(turned).toBeLessThan(3)
      last = side(p)
    }
    expect(between(from, to, 1).distanceTo(to)).toBeLessThan(1e-6)
  })
  it('does not spin on its way to a view from straight above', () => {
    expect(side(between(new Vector3(10, 5, 0), new Vector3(0, 100, 0), 0.9))).toBeCloseTo(90)
  })
  it('arrives in its time and then leaves the camera alone', () => {
    const { camera, controls, flight } = eye([0, 5, 10])
    flight.fly([20, 5, 0], [1, 0, 0], 2)
    for (let i = 0; i < 10; i++) flight.step(0.1)
    expect(flight.flies).toBe(true)
    for (let i = 0; i < 11; i++) flight.step(0.1)
    expect(camera.position.distanceTo(new Vector3(20, 5, 0))).toBeLessThan(1e-6)
    expect(controls.target.x).toBe(1)
    expect(flight.flies).toBe(false)
  })
  it('stays where it is when the owner takes hold before the first step', () => {
    const { camera, flight } = eye([0, 5, 10])
    const rock = new Object3D()
    rock.position.set(5, 0, 0)
    flight.follow(rock, [0, 2, 8], 2)
    flight.hold()
    flight.step(0.1)
    expect(camera.position.toArray()).toEqual([0, 5, 10])
  })
  it('goes along with what moves, also after the owner has turned the view, and lets a flight go then', () => {
    const { camera, controls, flight } = eye([0, 5, 10])
    const rock = new Object3D()
    flight.follow(rock, [0, 2, 8])
    rock.position.set(5, 0, 0)
    flight.step(0.1)
    expect(camera.position.toArray()).toEqual([5, 2, 8])
    flight.hold()
    camera.position.set(9, 2, 0)
    rock.position.set(7, 0, 0)
    flight.step(0.1)
    expect([camera.position.x, controls.target.x]).toEqual([11, 7])
    // A zoom to what is pointed at looks elsewhere: that is the owner's too, and the view does not jump back.
    controls.target.set(3, 1, 1)
    const was = camera.position.clone()
    rock.position.set(8, 0, 0)
    flight.step(0.1)
    expect([camera.position.x - was.x, controls.target.toArray()]).toEqual([1, [4, 1, 1]])
    flight.fly([0, 50, 1], [0, 0, 0], 3)
    flight.hold()
    expect(flight.flies).toBe(false)
  })
})

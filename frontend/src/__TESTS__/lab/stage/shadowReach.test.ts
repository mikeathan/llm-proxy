import { DirectionalLight, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { shadowReachOf } from '../../../lab/stage/shadowReach'

const whole = { centre: new Vector3(), radius: 100 }
const lit = () => {
  const sun = new DirectionalLight()
  sun.position.set(0, 200, 0)
  sun.shadow.camera.right = 110
  sun.shadow.camera.left = -110
  sun.shadow.normalBias = 0.4
  return { sun, follow: shadowReachOf(sun, whole) }
}

describe('where the shadows are sharp', () => {
  it('is all of the scene from far off, left as it was set', () => {
    const { sun, follow } = lit()
    follow(new Vector3(), 300)
    expect(sun.shadow.camera.right).toBe(110)
    expect(sun.shadow.normalBias).toBe(0.4)
  })
  it('is round what is looked at from near, with the sun from the same way', () => {
    const { sun, follow } = lit()
    follow(new Vector3(30, 0, 0), 10)
    expect(sun.shadow.camera.right).toBeLessThan(20)
    expect(sun.target.position.x).toBeCloseTo(30)
    expect(sun.position.clone().sub(sun.target.position).normalize().y).toBeCloseTo(1)
    expect(sun.shadow.normalBias).toBeLessThan(0.1)
  })
  it('is all of it again when the camera draws back', () => {
    const { sun, follow } = lit()
    follow(new Vector3(30, 0, 0), 10)
    follow(new Vector3(30, 0, 0), 500)
    expect(sun.shadow.camera.right).toBeCloseTo(110)
    expect(sun.target.position.x).toBeCloseTo(0)
  })
  it('says when it was laid anew, as its picture then has to be drawn again', () => {
    const { follow } = lit()
    expect([follow(new Vector3(), 300), follow(new Vector3(30, 0, 0), 10), follow(new Vector3(30, 0, 0), 10)]).toEqual([false, true, false])
  })
})

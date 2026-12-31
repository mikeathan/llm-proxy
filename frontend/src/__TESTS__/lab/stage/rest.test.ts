import { PerspectiveCamera, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { restOf, shaderOf } from '../../../lab/stage/rest'

describe('a stage that rests', () => {
  const eye = () => ({ camera: new PerspectiveCamera(), target: new Vector3() })
  it('does so when no step has run and the camera has stood for a moment', () => {
    const { camera, target } = eye()
    const rest = restOf(camera, target)
    expect(rest(0, false)).toMatchObject({ rests: false })
    expect(rest(100, false)).toMatchObject({ rests: false, turned: false })
    expect(rest(500, false).rests).toBe(true)
    camera.position.x += 1
    expect(rest(520, false)).toMatchObject({ rests: false, turned: true })
    expect(rest(900, true).rests).toBe(false)
    expect(rest(1300, false).rests).toBe(true)
  })
})

describe('the shading of a resting picture', () => {
  const rig = () => ({ render: vi.fn(), resize: vi.fn(), dispose: vi.fn() })
  it('is drawn where it is quick, and made ready once before it is timed', () => {
    const made = rig()
    let now = 0
    made.render.mockImplementation(() => { now += made.render.mock.calls.length === 1 ? 900 : 10 })
    const shade = shaderOf(() => made, () => now, () => {})
    expect(shade(300, 200)).toBe(true)
    expect(shade(300, 200)).toBe(true)
    expect(made.resize).not.toHaveBeenCalled()
    shade(400, 200)
    expect(made.resize).toHaveBeenCalledTimes(1)
  })
  it('is given up for good where one draw is slow', () => {
    const made = rig()
    let now = 0
    made.render.mockImplementation(() => { now += 200 })
    const make = vi.fn(() => made)
    const shade = shaderOf(make, () => now, () => {})
    const picture = vi.fn()
    expect(shade(300, 200, picture)).toBe(false)
    // Made ready once, and once more to take the slow shade off the screen.
    expect(picture).toHaveBeenCalledTimes(2)
    expect(shade(300, 200, picture)).toBe(false)
    expect(make).toHaveBeenCalledTimes(1)
    expect(made.dispose).toHaveBeenCalledTimes(1)
  })
  it('is timed again at another size, which may be many times the points', () => {
    const made = rig()
    let now = 0, cost = 10
    made.render.mockImplementation(() => { now += cost })
    const shade = shaderOf(() => made, () => now, () => {})
    expect(shade(300, 200)).toBe(true)
    cost = 200
    expect(shade(1600, 900)).toBe(false)
    expect(made.dispose).toHaveBeenCalledTimes(1)
  })
})

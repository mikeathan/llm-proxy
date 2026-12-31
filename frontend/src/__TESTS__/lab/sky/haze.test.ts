import { describe, expect, it } from 'vitest'
import { Camera, Color, Fog, Object3D, Scene } from 'three'
import { distanceOf, hazeOver, settleHaze } from '../../../lab/sky/haze'

const draw = (scene: Scene) => (scene.onBeforeRender as unknown as (...drawn: unknown[]) => void)(null, scene, new Camera(), null)

/** A scene with the haze of a city over it, before its first picture. */
function hazy(background: Color | null) {
  const scene = new Scene()
  scene.background = background
  hazeOver(scene, new Object3D(), new Color('#bcd6e8'), 10, 20)
  settleHaze(scene)
  return scene
}

describe('what the distance of a scene fades into', () => {
  it('is the page\'s own background where there is no sky: pale haze stood against it as a wall', () => {
    const scene = hazy(new Color('#0b1018'))
    draw(scene)
    expect(scene.fog!.color.getHexString()).toBe('0b1018')
  })
  it('is the horizon of a sky, also of one that is made after it, and goes on with it as it changes', () => {
    const scene = hazy(new Color('#0b1018'))
    const horizon = new Color('#ff8040')
    scene.userData.air = { horizon }
    draw(scene)
    horizon.set('#102030')
    expect(scene.fog!.color.getHexString()).toBe('102030')
  })
  it('is left as it was where nothing says, and another fog of the page is left alone', () => {
    const scene = hazy(null)
    draw(scene)
    expect([scene.fog!.color.getHexString(), distanceOf(scene)]).toEqual(['bcd6e8', null])
    const other = hazy(new Color('#0b1018'))
    other.fog = new Fog('#ffffff')
    draw(other)
    expect(other.fog.color.getHexString()).toBe('ffffff')
  })
})

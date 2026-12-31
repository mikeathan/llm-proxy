import { DirectionalLight, HemisphereLight, Scene, Texture } from 'three'
import { describe, expect, it } from 'vitest'
import { stageLight } from '../../../lab/stage/stageLight'

const made = (asked?: Parameters<typeof stageLight>[2]) => {
  const scene = new Scene()
  const room = new Texture()
  const lights = stageLight(scene, () => room, asked)
  const shown = () => scene.children.filter((o) => (o instanceof DirectionalLight || o instanceof HemisphereLight) && o.visible)
  return { scene, lights, shown, room }
}

describe('the light of a stage', () => {
  it('is a sun, a fill and a room, or nothing for a page with lamps of its own', () => {
    expect(made().shown()).toHaveLength(2)
    expect(made('sunset').lights.look?.elevation).toBe(18)
    const none = made('none')
    expect([none.lights.sun, none.lights.look, none.shown().length, none.scene.environment]).toEqual([null, null, 0, null])
  })

  it('is given by daylight to a stage without one, as a sky does, and only once', () => {
    const { scene, lights, shown, room } = made('none')
    lights.daylight()
    const { sun } = lights
    lights.daylight()
    expect(lights.sun).toBe(sun)
    expect([shown().length, scene.environment, scene.environmentIntensity > 0]).toEqual([2, room, true])
  })

  it('is as faint as the sky that asks for it, so that lamps still tell at night', () => {
    const [day, night] = [made('none'), made('none')]
    day.lights.daylight(1)
    night.lights.daylight(0)
    expect(night.lights.sun!.intensity).toBeLessThan(day.lights.sun!.intensity / 10)
    expect(night.scene.environmentIntensity).toBeLessThan(day.scene.environmentIntensity / 10)
  })

  it('gives way to a sun the page puts in itself', () => {
    const { scene, lights, shown } = made('none')
    lights.daylight()
    const own = new DirectionalLight()
    scene.add(own)
    lights.giveWay()
    expect([shown(), lights.sun, scene.environment]).toEqual([[own], null, null])
  })

  it('stays beside the lamps and a faint fill of the page, and never gives way where the page asked for it', () => {
    const none = made('none')
    none.lights.daylight()
    none.lights.giveWay()
    expect(none.shown()).toHaveLength(2)
    const studio = made('studio')
    studio.scene.add(new DirectionalLight())
    studio.lights.giveWay()
    expect(studio.shown()).toHaveLength(3)
  })
})

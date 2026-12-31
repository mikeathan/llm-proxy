import { Group, PerspectiveCamera, PointLight, Scene, SpotLight, type WebGLRenderer } from 'three'
import { expect, it } from 'vitest'
import { steadyLights } from '../../../lab/stage/lights'

const count = (scene: Scene) => { let n = 0; scene.traverseVisible((o) => { if (o instanceof PointLight || o instanceof SpotLight) n++ }); return n }

it('keeps the number of lights the same when one is hidden, shown or taken away', () => {
  const scene = new Scene()
  const [meteor, flash, lamp] = [new Group().add(new PointLight()), new PointLight(), new SpotLight()]
  flash.visible = false
  scene.add(meteor, flash, lamp)
  const steady = steadyLights(scene)
  const after = (change: () => void) => { change(); steady(); return count(scene) }
  expect(after(() => {})).toBe(3)
  expect(after(() => { meteor.visible = false })).toBe(3)
  expect(after(() => { flash.visible = true })).toBe(3)
  expect(after(() => { lamp.removeFromParent() })).toBe(3)
  expect(after(() => { meteor.visible = true; scene.add(lamp) })).toBe(3)
  expect(after(() => { scene.add(new PointLight()) })).toBe(4)
})

it('counts them before any picture of the scene, also one taken in the middle of a step, and keeps what was to be done then', () => {
  const scene = new Scene()
  const flash = new PointLight()
  scene.add(flash)
  let told = 0
  scene.onBeforeRender = () => { told++ }
  steadyLights(scene)
  const picture = () => { scene.onBeforeRender({} as WebGLRenderer, scene, new PerspectiveCamera(), null as never, null as never, null as never); return count(scene) }
  expect(picture()).toBe(1)
  flash.visible = false
  expect(picture()).toBe(1)
  expect(told).toBe(2)
})

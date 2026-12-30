import { Group, HemisphereLight, Mesh, Scene } from 'three'
import { expect, it } from 'vitest'
import { showHidden } from '../../../lab/stage/warm'

it('shows what is hidden for one picture and hides it again, but nothing that holds a light all is lit by', () => {
  const scene = new Scene()
  const [seen, ball, inner, lamp] = [new Mesh(), new Group(), new Mesh(), new Group()]
  ball.add(inner)
  lamp.add(new Mesh(), new HemisphereLight())
  ball.visible = lamp.visible = false
  scene.add(seen, ball, lamp)
  const hide = showHidden(scene)!
  expect([ball.visible, inner.frustumCulled, seen.frustumCulled, lamp.visible]).toEqual([true, false, true, false])
  hide()
  expect([ball.visible, inner.visible, inner.frustumCulled]).toEqual([false, true, true])
  ball.visible = true
  expect(showHidden(scene)).toBeNull()
})

import { Color, GridHelper, Group, Mesh, MeshBasicMaterial, MeshStandardMaterial, RingGeometry, Scene, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { marksOf } from '../../../lab/looks/marks'
import type { LabSceneShares } from '../../../types/lab'

const ring = (radius: number, lit = false) => new Mesh(new RingGeometry(radius * 0.98, radius, 32).rotateX(-Math.PI / 2), lit ? new MeshStandardMaterial() : new MeshBasicMaterial())
function open({ air = true } = {}) {
  const scene = new Scene()
  if (air) (scene.userData as LabSceneShares).air = { top: new Color(), horizon: new Color(), sun: new Vector3(0, 1, 0), sunColor: new Color() }
  const said: object[] = []
  const marks = marksOf(scene, (m) => said.push(m))
  const tell = (show: unknown, source: unknown = window.parent) => window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-marks', show }, source: source as Window }))
  return { scene, marks, said, tell }
}
const seen = (o: { layers: { mask: number } }) => o.layers.mask !== 0

describe('marks over a scene', () => {
  it('are out of sight until they are switched on, and the page is told of them once', () => {
    const { scene, marks, said, tell } = open()
    const group = new Group()
    const [far, near, grid] = [ring(900), ring(300), new GridHelper(100, 10)]
    group.add(far, near)
    scene.add(group, grid)
    marks.keep()
    marks.keep()
    expect([far, near, grid].map(seen)).toEqual([false, false, false])
    expect(said).toEqual([{ type: 'lab-marks' }])
    tell(true)
    marks.keep()
    expect([far, near, grid].map(seen)).toEqual([true, true, true])
    tell(false)
    marks.keep()
    expect(seen(far)).toBe(false)
  })
  it('are found where they grow, where the page names them and in a group that stood there already', () => {
    const { scene, marks } = open()
    const [grows, group, arrow] = [ring(1), new Group(), new Group()]
    const shaft = ring(5, true)
    arrow.add(shaft)
    arrow.userData.mark = true
    scene.add(grows, group)
    marks.keep()
    expect(seen(grows)).toBe(true)
    grows.scale.setScalar(200)
    group.add(arrow)
    marks.look()
    marks.keep()
    expect([grows, arrow, shaft].map(seen)).toEqual([false, false, false])
  })
  it('are not what belongs to the scene: a painted landing place, a lit ring, one that stands upright', () => {
    const { scene, marks, said } = open()
    const upright = ring(100)
    upright.rotation.x = Math.PI / 2
    const own = [ring(6), ring(100, true), upright]
    scene.add(...own)
    marks.keep()
    expect(own.every(seen)).toBe(true)
    expect(said).toEqual([])
  })
  it('stay in a diagram, which has no land, city or sky, and are switched by nobody but the page', () => {
    const plain = open({ air: false })
    const shown = ring(100)
    plain.scene.add(shown)
    plain.marks.keep()
    expect(seen(shown)).toBe(true)
    const { scene, marks, tell } = open()
    const mark = ring(100)
    scene.add(mark)
    tell(true, null)
    marks.keep()
    expect(seen(mark)).toBe(false)
  })
})

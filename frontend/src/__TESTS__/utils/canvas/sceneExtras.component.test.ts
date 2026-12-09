import { Group, Mesh, Sprite } from 'three'
import { describe, expect, it } from 'vitest'
import { parseScene } from '../../../utils/canvas/scene'
import { buildWorld } from '../../../utils/canvas/sceneWorld'

// Labels are drawn on a canvas, so building them needs a DOM (happy-dom): the rest of the extras are in sceneExtras.test.ts.
const world = (objects: unknown[]) => {
  const r = parseScene(JSON.stringify({ objects }))
  if (!r.ok) throw new Error(r.problem)
  return buildWorld(r.scene)
}

describe('labels in a world', () => {
  it('are sprites that always face the camera, never HTML, and are freed with the world', () => {
    const w = world([{ shape: 'text', text: '<b>hi</b>', size: 0.5 }])
    const label = w.root.children[0] as Sprite
    expect(label).toBeInstanceOf(Sprite)
    expect(label.scale.y).toBeCloseTo(0.5 * ((64 + 48) / 64) * 0.75, 5)
    let freed = 0
    label.material.map?.addEventListener('dispose', () => freed++)
    w.dispose()
    expect(freed).toBe(1)
  })
  it('make a pie chart a group of partial cylinders and a sprite label each', () => {
    const g = world([{ shape: 'chart', kind: 'pie', values: [1, 2], labels: ['x', 'y'] }]).root.children[0] as Group
    expect(g.children.filter((c) => c instanceof Sprite)).toHaveLength(2)
    expect(g.children.filter((c) => c instanceof Mesh)).toHaveLength(2)
  })
})

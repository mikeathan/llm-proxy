import { describe, expect, it } from 'vitest'
import { parseScene } from '../../../utils/canvas/scene'

describe('parseScene', () => {
  it('checks a scene into fixed fields with defaults', () => {
    const r = parseScene('{"objects":[{"shape":"box"}]}')
    expect(r).toEqual({ ok: true, scene: { background: null, camera: [4, 3, 6], skipped: 0, objects: [{ shape: 'box', size: [1, 1, 1], position: [0, 0, 0], rotation: [0, 0, 0], color: 'steelblue', spin: [0, 0, 0], orbit: 0 }] } })
  })
  it('keeps given values, fills a single number and clamps a huge one', () => {
    const r = parseScene('{"background":"#112233","objects":[{"shape":"sphere","size":2,"position":[1,2,99999],"color":"red"}]}')
    expect(r.ok && r.scene.objects[0]).toMatchObject({ size: [2, 2, 2], position: [1, 2, 1000], color: 'red' })
    expect(r.ok && r.scene.background).toBe('#112233')
  })
  it('refuses a colour that is not a hex value or a word', () => {
    const r = parseScene('{"objects":[{"shape":"box","color":"url(x)"}]}')
    expect(r.ok && r.scene.objects[0]!.color).toBe('steelblue')
  })
  it('accepts type for shape, a few usual words, and keeps sizes positive', () => {
    const r = parseScene('{"objects":[{"type":"Cube","size":[-2,0,3]},{"shape":"ball"}]}')
    expect(r.ok && r.scene.objects.map((o) => o.shape)).toEqual(['box', 'sphere'])
    expect(r.ok && r.scene.objects[0]!.size).toEqual([2, 0.01, 3])
  })
  it('finds the solids in a bare list, under another usual name, or inside a scene wrapper', () => {
    const want = [{ shape: 'box', size: [1, 1, 1], position: [0, 0, 0], rotation: [0, 0, 0], color: 'steelblue', spin: [0, 0, 0], orbit: 0 }]
    for (const src of ['[{"shape":"box"}]', '{"shapes":[{"shape":"box"}]}', '{"elements":[{"shape":"box"}]}', '{"scene":{"objects":[{"shape":"box"}]}}', '{"scene":{"background":"black"},"objects":[{"shape":"box"}]}']) {
      const r = parseScene(src)
      expect(r.ok && r.scene.objects).toEqual(want)
    }
  })
  it('refuses what is not a scene', () => {
    for (const bad of ['nope', '[]', '{}', '{"objects":[]}', '{"objects":[{"shape":"teapot"}]}', '{"objects":[1]}']) {
      expect(parseScene(bad).ok).toBe(false)
    }
  })
  it('leaves out an object with no known shape and draws the rest', () => {
    const r = parseScene('{"objects":[{"shape":"box"},{"shape":"teapot"},5]}')
    expect(r.ok && r.scene.objects.map((o) => o.shape)).toEqual(['box'])
    expect(r.ok && r.scene.skipped).toBe(2)
  })
  it('bounds the number of objects', () => {
    const many = JSON.stringify({ objects: Array.from({ length: 201 }, () => ({ shape: 'box' })) })
    expect(parseScene(many).ok).toBe(false)
  })
})

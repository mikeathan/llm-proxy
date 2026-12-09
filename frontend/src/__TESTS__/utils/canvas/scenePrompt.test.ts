import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { SCENE_TOPIC_SHAPES, SCENE_LIGHTING_ALIASES, SCENE_LIGHTINGS, SCENE_MATERIAL_ALIASES, SCENE_MATERIALS, SCENE_SHAPE_ALIASES, SCENE_SHAPES } from '../../../constants/canvas'
import { parseScene } from '../../../utils/canvas/scene'

// The scene format the model is taught comes from one contract (backend/.../prompts/scene_contract.json), put into the General profile
// through {{scene_format}} and {{scene_shapes}}. This holds the canvas to the same words: when either side changes alone, this fails.
const PROMPTS = resolve(__dirname, '../../../../../backend/internal/core/assistant/prompts')
const contract = JSON.parse(readFileSync(resolve(PROMPTS, 'scene_contract.json'), 'utf8')) as { list: string; scene_fields: string[]; fields: string[]; shapes: string[]; aliases: Record<string, string>; materials: string[]; material_aliases: Record<string, string>; lightings: string[]; lighting_aliases: Record<string, string>; topics: { name: string; shapes: string[]; fields: string[]; use: string; example: Record<string, unknown> }[] }

describe('scene contract shared with the prompt', () => {
  it('the profile takes the format and the shapes from the contract, not from literals', () => {
    const profile = readFileSync(resolve(PROMPTS, 'profiles/general.md'), 'utf8')
    expect(profile).toContain('{{scene_format}}')
    expect(profile).toContain('{{scene_shapes}}')
    expect(profile).toContain('{{scene_materials}}')
    expect(profile).toContain('{{scene_lightings}}')
  })
  it('every motion word the profile teaches is a field of the contract', () => {
    const profile = readFileSync(resolve(PROMPTS, 'profiles/general.md'), 'utf8')
    for (const word of ['spin', 'orbit']) {
      expect(contract.fields).toContain(word)
      expect(profile).toContain(word)
    }
  })
  it('the canvas draws exactly the shapes and knows exactly the aliases of the contract', () => {
    expect([...SCENE_SHAPES]).toEqual(contract.shapes)
    expect(SCENE_SHAPE_ALIASES).toEqual(contract.aliases)
  })
  it('the canvas knows exactly the materials, lights and usual names of the contract', () => {
    expect([...SCENE_MATERIALS]).toEqual(contract.materials)
    expect(SCENE_MATERIAL_ALIASES).toEqual(contract.material_aliases)
    expect([...SCENE_LIGHTINGS]).toEqual(contract.lightings)
    expect(SCENE_LIGHTING_ALIASES).toEqual(contract.lighting_aliases)
  })
  it('every material and light word draws as itself, and every usual name as its word', () => {
    const mats = [...contract.materials, ...Object.keys(contract.material_aliases)]
    const m = parseScene(JSON.stringify({ [contract.list]: mats.map((material) => ({ shape: 'box', material })) }))
    expect(m.ok && m.scene.objects.map((o) => o.material)).toEqual([...contract.materials, ...Object.values(contract.material_aliases)])
    for (const [lighting, want] of [...contract.lightings.map((l) => [l, l]), ...Object.entries(contract.lighting_aliases)] as [string, string][]) {
      const r = parseScene(JSON.stringify({ lighting, [contract.list]: [{ shape: 'box' }] }))
      expect(r.ok && r.scene.lighting).toBe(want)
    }
  })
  it('draws a scene written as the contract says, one of each shape and each alias', () => {
    const sample: Record<string, unknown> = { shape: 'box', size: 3, position: [1, 2, 3], rotation: [90, 0, 0], color: 'red', spin: [0, 30, 0], orbit: 45, material: 'metal', opacity: 0.5 }
    expect(contract.fields.every((f) => f in sample)).toBe(true)
    const obj = Object.fromEntries(contract.fields.map((f) => [f, sample[f]]))
    const sceneSample: Record<string, unknown> = { background: '#112233', lighting: 'night', ground: false }
    expect(contract.scene_fields.every((f) => f in sceneSample)).toBe(true)
    const r = parseScene(JSON.stringify({ ...sceneSample, [contract.list]: [obj] }))
    expect(r.ok && r.scene).toMatchObject({ background: '#112233', lighting: 'night', ground: false })
    expect(r.ok && r.scene.objects[0]).toMatchObject({ shape: 'box', size: [3, 3, 3], position: [1, 2, 3], rotation: [90, 0, 0], color: 'red', spin: [0, 30, 0], orbit: 45, material: 'metal', opacity: 0.5 })
    const words = [...contract.shapes, ...Object.keys(contract.aliases)]
    const all = parseScene(JSON.stringify({ [contract.list]: words.map((shape) => ({ shape })) }))
    expect(all.ok && all.scene.objects.map((o) => o.shape)).toEqual([...contract.shapes, ...Object.values(contract.aliases)])
  })
  it('the canvas knows exactly the extra shapes of the contract topics', () => {
    expect([...SCENE_TOPIC_SHAPES]).toEqual(contract.topics.flatMap((t) => t.shapes))
  })
  it('every topic teaches the words it uses, and its example draws as taught', () => {
    for (const t of contract.topics) {
      for (const word of [...t.shapes, ...t.fields]) expect(t.use, `${t.name} names ${word}`).toContain(word)
      const r = parseScene(JSON.stringify({ [contract.list]: [t.example] }))
      expect(r.ok, t.name).toBe(true)
      if (!r.ok) continue
      expect(r.scene.skipped, t.name).toBe(0)
      const want = t.shapes[0]
      // A chart is expanded into a group of its parts; a path is a field of an ordinary solid.
      const drawn = r.scene.objects[0]!
      expect(drawn.shape, t.name).toBe(want === 'chart' ? 'group' : (want ?? String(t.example.shape)))
    }
  })
})

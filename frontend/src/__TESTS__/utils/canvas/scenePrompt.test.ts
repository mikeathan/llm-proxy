import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { SCENE_SHAPE_ALIASES, SCENE_SHAPES } from '../../../constants/canvas'
import { parseScene } from '../../../utils/canvas/scene'

// The scene format the model is taught comes from one contract (backend/.../prompts/scene_contract.json), put into the General profile
// through {{scene_format}} and {{scene_shapes}}. This holds the canvas to the same words: when either side changes alone, this fails.
const PROMPTS = resolve(__dirname, '../../../../../backend/internal/core/assistant/prompts')
const contract = JSON.parse(readFileSync(resolve(PROMPTS, 'scene_contract.json'), 'utf8')) as { list: string; fields: string[]; shapes: string[]; aliases: Record<string, string> }

describe('scene contract shared with the prompt', () => {
  it('the profile takes the format and the shapes from the contract, not from literals', () => {
    const profile = readFileSync(resolve(PROMPTS, 'profiles/general.md'), 'utf8')
    expect(profile).toContain('{{scene_format}}')
    expect(profile).toContain('{{scene_shapes}}')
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
  it('draws a scene written as the contract says, one of each shape and each alias', () => {
    const sample: Record<string, unknown> = { shape: 'box', size: 3, position: [1, 2, 3], rotation: [90, 0, 0], color: 'red', spin: [0, 30, 0], orbit: 45 }
    expect(contract.fields.every((f) => f in sample)).toBe(true)
    const obj = Object.fromEntries(contract.fields.map((f) => [f, sample[f]]))
    const r = parseScene(JSON.stringify({ [contract.list]: [obj] }))
    expect(r.ok && r.scene.objects[0]).toMatchObject({ shape: 'box', size: [3, 3, 3], position: [1, 2, 3], rotation: [90, 0, 0], color: 'red', spin: [0, 30, 0], orbit: 45 })
    const words = [...contract.shapes, ...Object.keys(contract.aliases)]
    const all = parseScene(JSON.stringify({ [contract.list]: words.map((shape) => ({ shape })) }))
    expect(all.ok && all.scene.objects.map((o) => o.shape)).toEqual([...contract.shapes, ...Object.values(contract.aliases)])
  })
})

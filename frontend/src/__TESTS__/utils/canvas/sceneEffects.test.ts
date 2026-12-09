import { describe, expect, it } from 'vitest'
import { parseScene } from '../../../utils/canvas/scene'
import { effectsOf } from '../../../utils/canvas/sceneEffects'

const of = (json: string, still = true) => {
  const r = parseScene(json)
  if (!r.ok) throw new Error('bad scene')
  return effectsOf(r.scene, still)
}

describe('effectsOf', () => {
  it('blooms a glow solid only on a background, since bloom destroys transparency', () => {
    expect(of('{"background":"#000","objects":[{"shape":"sphere","material":"glow"}]}').bloom).toBe(true)
    expect(of('{"objects":[{"shape":"sphere","material":"glow"}]}').bloom).toBe(false)
  })
  it('finds a glow inside a group', () => {
    expect(of('{"background":"#000","objects":[{"shape":"group","objects":[{"shape":"sphere","material":"glow"}]}]}').bloom).toBe(true)
  })
  it('occludes only a still, never a turning view', () => {
    expect(of('{"objects":[{"shape":"box"}]}', false).occlusion).toBe(false)
  })
  it('does not bloom a scene without glow, and occludes a still', () => {
    const e = of('{"background":"#000","objects":[{"shape":"box"}]}')
    expect(e).toEqual({ bloom: false, occlusion: true })
  })
})

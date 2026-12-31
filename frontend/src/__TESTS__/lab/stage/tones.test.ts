import { CustomToneMapping, NoToneMapping, ShaderChunk, type ToneMapping } from 'three'
import { describe, expect, it } from 'vitest'
import { keepHues, toned } from '../../../lab/stage/tones'

describe('the bright colours of the Lab', () => {
  const [r, g, b] = toned([1.75, 0.25, 0.01])
  it('stay orange where they are brighter than white', () => {
    expect(r).toBeGreaterThan(0.9)
    expect(g).toBeLessThan(0.35)
    expect(b).toBeLessThan(0.02)
  })
  it('go to yellow and white only as they get much brighter', () => {
    expect(toned([8, 2, 0.1])[1]).toBeGreaterThan(0.6)
    expect(toned([8, 2, 0.1])[2]).toBeLessThan(0.2)
    expect(Math.min(...toned([40, 30, 20]))).toBeGreaterThan(0.9)
  })
  it('leave what is not bright as three.js draws it', () => {
    expect(toned([0.5, 0.4, 0.3])).toEqual([0.46, 0.36, 0.26].map((v) => expect.closeTo(v)))
  })
  it('are what the shaders of the stage are given', () => {
    const renderer = { toneMapping: NoToneMapping as ToneMapping }
    keepHues(renderer)
    keepHues(renderer)
    expect(renderer.toneMapping).toBe(CustomToneMapping)
    expect(ShaderChunk.tonemapping_pars_fragment.match(/vec3 CustomToneMapping/g)).toHaveLength(1)
    expect(ShaderChunk.tonemapping_pars_fragment).not.toContain('CustomToneMapping( vec3 color ) { return color; }')
  })
})

import { LuminosityHighPassShader } from 'three/examples/jsm/shaders/LuminosityHighPassShader.js'
import { describe, expect, it } from 'vitest'
import { paleHighPass } from '../../../utils/canvas/sceneEffects'

describe('what of a pale surface glows', () => {
  it('asks more of a grey or white surface than of a coloured one, in three.js’s own high pass', () => {
    const made = paleHighPass(LuminosityHighPassShader.fragmentShader, 1.7)
    expect(made).not.toBe(LuminosityHighPassShader.fragmentShader)
    expect(made).toContain('1.700')
    expect(made.indexOf('float grey')).toBeLessThan(made.indexOf('smoothstep'))
  })
  it('fails loudly when three.js writes its high pass another way, rather than glowing as before unseen', () => {
    expect(() => paleHighPass('void main() {}', 1.7)).toThrow()
  })
})

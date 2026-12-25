import { describe, expect, it } from 'vitest'
import { partsFor } from '../../../services/lab/frameLibrary'

describe('the parts of the library an experiment is handed', () => {
  it.each([
    ['const c = canvas.getContext("2d")', []],
    ['stage3d(box); new THREE.Mesh()', ['scene']],
    ['stage3d(box, { glow: true })', ['scene', 'effects']],
    ['fx.water(stage)', ['scene', 'effects']],
    ['const { water } = fx', ['scene', 'effects']],
    ['const glow = true; stage3d(box, { glow })', ['scene', 'effects']],
    ['codepad(box, { code: "1" })', ['code']],
  ])('%s', (code, parts) => { expect(partsFor(code)).toEqual(parts) })
})

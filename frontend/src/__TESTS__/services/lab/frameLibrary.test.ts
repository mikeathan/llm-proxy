import { describe, expect, it } from 'vitest'
import { partsFor } from '../../../services/lab/frameLibrary'

describe('the parts of the library an experiment is handed', () => {
  it.each([
    ['const c = canvas.getContext("2d")', ['clock']],
    ['stage3d(box); new THREE.Mesh()', ['clock', 'scene']],
    ['stage3d(box, { glow: true })', ['clock', 'scene', 'effects']],
    ['fx.water(stage)', ['clock', 'scene', 'effects']],
    ['const { water } = fx', ['clock', 'scene', 'effects']],
    ['const glow = true; stage3d(box, { glow })', ['clock', 'scene', 'effects']],
    ['const w = fx.world(stage)', ['clock', 'scene', 'effects', 'physics']],
    ['const { sky, world } = fx', ['clock', 'scene', 'effects', 'physics']],
    ['fx.city(stage); fx.world (stage)', ['clock', 'scene', 'effects', 'land', 'city', 'physics']],
    ['fx.sky(stage); const world = new THREE.Group()', ['clock', 'scene', 'effects']],
    ['fx.land(stage, { trees: 1 })', ['clock', 'scene', 'effects', 'land']],
    ['fx.space(stage)', ['clock', 'scene', 'effects', 'space']],
    ['stage2d(box); plot2d (under)', ['clock', 'flat']],
    ['const { sky, life } = fx', ['clock', 'scene', 'effects', 'land']],
    ['codepad(box, { code: "1" })', ['code']],
    ['stage3d(box); codepad (box, {})', ['scene', 'code']],
    ["inputs.slider('a')", ['clock', 'inputs']],
    ["const ui = typeof inputs !== 'undefined' ? inputs : window.inputs; ui.slider('a')", ['clock', 'inputs']],
    ['const myInputs = []', ['clock']],
    ['fx.ship(stage, {})', ['clock', 'scene', 'effects', 'craft']],
    ['fx.vehicle (stage, {})', ['clock', 'scene', 'effects', 'craft']],
    ['const { water, vehicle } = fx', ['clock', 'scene', 'effects', 'craft']],
    ['fx.sky(stage); const ship = new THREE.Group()', ['clock', 'scene', 'effects']],
  ])('%s', (code, parts) => { expect(partsFor(code)).toEqual(parts) })
})

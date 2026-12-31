import { describe, expect, it } from 'vitest'
import { hasStage, keepsOwnTime } from '../../domain/labCode'

describe('hasStage', () => {
  it('finds a stage of either kind, and none in a page that draws by itself', () => {
    expect(hasStage("const s = stage3d(document.body)")).toBe(true)
    expect(hasStage("const s = stage2d (box, {})")).toBe(true)
    expect(hasStage("<canvas id='stage2d'></canvas>")).toBe(false)
  })
})

describe('keepsOwnTime', () => {
  it('is so for a page with a code pad, whatever else is on it, and for no other', () => {
    expect(keepsOwnTime("stage3d(box, {}); codepad (pad, { code: '' })")).toBe(true)
    expect(keepsOwnTime("stage3d(box, {}) // no codepad here")).toBe(false)
  })
})

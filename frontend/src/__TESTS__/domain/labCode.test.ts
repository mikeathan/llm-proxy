import { describe, expect, it } from 'vitest'
import { hasStage } from '../../domain/labCode'

describe('hasStage', () => {
  it('finds a stage of either kind, and none in a page that draws by itself', () => {
    expect(hasStage("const s = stage3d(document.body)")).toBe(true)
    expect(hasStage("const s = stage2d (box, {})")).toBe(true)
    expect(hasStage("<canvas id='stage2d'></canvas>")).toBe(false)
  })
})

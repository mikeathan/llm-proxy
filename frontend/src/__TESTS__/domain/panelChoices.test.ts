import { describe, expect, it } from 'vitest'
import { choiceLines, isChoices, pickedPieces, withoutUnusedChoices } from '../../domain/panelChoices'
import { parsePanelDef } from '../../domain/panels'
import type { PanelDef } from '../../types/panels'

const panel: PanelDef = {
  id: 'air', title: 'Air', pieces: [
    { kind: 'number', title: 'Humidity', tool: 'q', args: { where: { b: 1, a: 2 }, metric: 'h' } },
    { kind: 'number', title: 'Outside', tool: 'q', args: { where: { a: 9 } } },
  ],
  choices: [{ name: 'where', label: 'Room', options: [{ label: 'Bath', value: { a: 2, b: 1 } }, { label: 'Hall', value: { a: 3 } }] }],
}

describe('panel choices', () => {
  it('reads a piece with the option picked, and leaves a piece fixed on another value', () => {
    const got = pickedPieces(panel, [1])
    expect(got.map((p) => p.args)).toEqual([{ where: { a: 3 }, metric: 'h' }, { where: { a: 9 } }])
    expect(pickedPieces(panel, [0])).toBe(panel.pieces)
    expect(pickedPieces(panel, [7])).toBe(panel.pieces)
  })

  it('drops a list with the last piece it changed, and only then', () => {
    expect(withoutUnusedChoices({ ...panel, pieces: [panel.pieces[0]!] }).choices).toHaveLength(1)
    expect('choices' in withoutUnusedChoices({ ...panel, pieces: [panel.pieces[1]!] })).toBe(false)
  })

  it('shows every value a list may send whole', () => {
    const long = 'x'.repeat(2000)
    expect(choiceLines({ name: 'n', label: 'N', options: [{ label: 'a', value: long }, { label: 'b', value: ['c'] }] })).toEqual([{ label: 'a', value: long }, { label: 'b', value: '["c"]' }])
  })

  it('refuses a card whose lists it could not show', () => {
    expect(parsePanelDef(panel)).not.toBeNull()
    expect(parsePanelDef({ ...panel, choices: [{ name: 'where', label: 'Room', options: [{ label: 'Bath' }] }] })).toBeNull()
    expect(isChoices('all')).toBe(false)
  })
})

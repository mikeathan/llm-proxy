import { describe, expect, it } from 'vitest'
import { sampleReadings } from '../../domain/widgetSamples'
import { widgetReadings } from '../../domain/widgets'
import type { PanelPiece, PieceKind } from '../../types/panels'

const KINDS: PieceKind[] = ['number', 'status', 'text', 'list', 'table', 'chart', 'image']
const pieces: PanelPiece[] = KINDS.map((kind) => ({ kind, title: `a ${kind}`, tool: 'source__pc', path: 'x' }))

describe('sampleReadings', () => {
  it('gives every kind of reading a value of its own shape, under the name the widget looks it up by', () => {
    const got = widgetReadings(sampleReadings(pieces))
    expect(Object.keys(got)).toEqual(pieces.map((p) => p.title))
    for (const [name, value] of Object.entries(got)) expect(value, name).not.toHaveProperty('missing')
    expect(got['a chart']).toMatchObject({ points: expect.arrayContaining([{ x: '00:00', y: expect.any(Number) }]) })
    expect(got['a image']).toMatchObject({ image: expect.stringMatching(/^data:image\/svg\+xml,/) })
  })

  it('keeps the unit, the good word and the headings, and changes with the step', () => {
    const own: PanelPiece[] = [
      { kind: 'number', title: 'CPU', tool: 't', unit: '%' }, { kind: 'status', title: 'Door', tool: 't', good: ['closed'] },
      { kind: 'table', title: 'Discs', tool: 't', columns: [{ label: 'Disc', path: 'a' }, { label: 'Free', path: 'b' }] },
    ]
    const first = widgetReadings(sampleReadings(own))
    expect(first).toMatchObject({ CPU: { unit: '%', number: 42 }, Door: { text: 'closed', ok: true }, Discs: { columns: ['Disc', 'Free'] } })
    expect(widgetReadings(sampleReadings(own, 1))).not.toEqual(first)
  })
})

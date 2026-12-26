import { describe, expect, it } from 'vitest'
import { parseFrameMessage, readingsFor, widgetReadings } from '../../domain/widgets'
import { reactive } from 'vue'
import type { PieceView } from '../../types/panels'
import { WIDGET_ERROR_MAX, WIDGET_MAX_HEIGHT, WIDGET_MEMORY_MAX, WIDGET_MIN_HEIGHT, widgetLooks } from '../../constants/widgets'

describe('parseFrameMessage', () => {
  it('reads the three messages a frame may send', () => {
    expect(parseFrameMessage({ type: 'widget-ready' })).toEqual({ type: 'ready' })
    expect(parseFrameMessage({ type: 'widget-height', height: 120.2 })).toEqual({ type: 'height', height: 121 })
    expect(parseFrameMessage({ type: 'widget-error', text: ' a\n b ' })).toEqual({ type: 'error', text: 'a b', at: { name: 'Error', line: 0 } })
  })

  it('holds the height and the text to their bounds', () => {
    expect(parseFrameMessage({ type: 'widget-height', height: 1e9 })).toEqual({ type: 'height', height: WIDGET_MAX_HEIGHT })
    expect(parseFrameMessage({ type: 'widget-height', height: 1e9 }, 1600)).toEqual({ type: 'height', height: 1600 })
    expect(parseFrameMessage({ type: 'widget-height', height: -5 })).toEqual({ type: 'height', height: WIDGET_MIN_HEIGHT })
    expect(parseFrameMessage({ type: 'widget-error', text: 'x'.repeat(5000) })).toMatchObject({ type: 'error', text: 'x'.repeat(WIDGET_ERROR_MAX) })
  })

  it('takes what a widget wants kept only as short JSON text', () => {
    expect(parseFrameMessage({ type: 'widget-memory', text: '{"a":[1]}' })).toEqual({ type: 'memory', text: '{"a":[1]}' })
    for (const text of ['{', '', 5, { a: 1 }, JSON.stringify('x'.repeat(WIDGET_MEMORY_MAX))]) expect(parseFrameMessage({ type: 'widget-memory', text })).toBeNull()
  })

  it('takes only a kind of error the browser has and a line number, so no value can ride along to the builder', () => {
    const at = (name: unknown, line: unknown) => { const m = parseFrameMessage({ type: 'widget-error', text: 'x', name, line }); return m?.type === 'error' ? m.at : null }
    expect(at('TypeError', 12)).toEqual({ name: 'TypeError', line: 12 })
    for (const [name, line] of [['CPU is 42', 1.5], [{}, '12'], [undefined, -3], ['toString', 1e9]]) expect(at(name, line)).toEqual({ name: 'Error', line: 0 })
  })

  it('takes of an experiment\'s time only a number and yes or no', () => {
    const said = { time: 3.5, playing: true, seeking: false, moves: true, restarts: false, fresh: true }
    expect(parseFrameMessage({ type: 'widget-clock', ...said, more: 'x' })).toEqual({ type: 'clock', clock: said })
    expect(parseFrameMessage({ type: 'widget-clock', time: -1, playing: 'yes' })).toEqual({ type: 'clock', clock: { time: 0, playing: false, seeking: false, moves: false, restarts: false, fresh: false } })
    for (const time of ['3', NaN, Infinity, undefined]) expect(parseFrameMessage({ type: 'widget-clock', time })).toBeNull()
  })

  it('takes only the six names for how a widget looks, so no value can ride along to the builder', () => {
    expect(parseFrameMessage({ type: 'widget-look', faults: ['faint', 'the CPU is 42', 'cut', 'cut', { a: 1 }] })).toEqual({ type: 'look', faults: ['cut', 'faint'] })
    expect(parseFrameMessage({ type: 'widget-look', faults: 'cut' })).toBeNull()
  })

  it('says what is wrong with the text and with a drawing, each in its own words', () => {
    expect(widgetLooks(['cut', 'overlap', 'speck'])).toBe('Some text is cut off at the side and drawn over other parts. A drawing is only a speck in its corner.')
    expect(widgetLooks(['speck'])).toBe('A drawing is only a speck in its corner.')
  })

  it('ignores everything else', () => {
    for (const bad of [null, 'widget-ready', 5, {}, { type: 'widget-show' }, { type: 'widget-height', height: '9' }, { type: 'widget-height', height: NaN }, { type: 'widget-height', height: Infinity }, { type: 'widget-error', text: {} }]) {
      expect(parseFrameMessage(bad)).toBeNull()
    }
  })
})

describe('widgetReadings', () => {
  const pieces: PieceView[] = [
    { kind: 'number', title: 'CPU', number: 52.126, unit: '°C' },
    { kind: 'number', title: 'Disc', value: '4.7 GB', raw: 5046586572 },
    { kind: 'status', title: 'Door', value: 'closed', ok: true, kept: 'nothing at "x"' },
    { kind: 'table', title: 'Discs', columns: ['Disc', 'Free'], rows: [['a', '1 GB']], keys: [[null, 1e9]] },
    { kind: 'chart', title: 'Day', points: [{ x: '09:00', y: 3 }] },
    { kind: 'number', title: 'GPU', problem: 'the tool answered with an error: token abc' },
  ]

  it('gives finished values by name, and nothing of where they came from or why one is missing', () => {
    const got = widgetReadings(pieces)
    expect(got).toEqual({
      CPU: { text: '52.13 °C', number: 52.126, unit: '°C' },
      Disc: { text: '4.7 GB', number: 5046586572, unit: '' },
      Door: { text: 'closed', ok: true, old: true },
      Discs: { columns: ['Disc', 'Free'], rows: [['a', '1 GB']], numbers: [[null, 1e9]] },
      Day: { points: [{ x: '09:00', y: 3 }] },
      GPU: { missing: true },
    })
    expect(JSON.stringify(got)).not.toContain('token')
  })

  it('is plain data, so a reactive view can be posted to a frame', () => {
    expect(() => structuredClone(widgetReadings(reactive(pieces)))).not.toThrow()
  })

  it('holds every reading back, keeping its name', () => {
    expect(widgetReadings(pieces, true)).toEqual(Object.fromEntries(pieces.map((p) => [p.title, { missing: true }])))
  })
})

describe('readingsFor', () => {
  it('gives the saved readings and no other: one no longer saved is left out, one not read yet is missing', () => {
    const got = readingsFor([{ kind: 'number', title: 'New', tool: 't' }, { kind: 'number', title: 'CPU', tool: 't' }], [{ kind: 'number', title: 'CPU', number: 1 }, { kind: 'text', title: 'Old', value: 'private' }])
    expect(widgetReadings(got)).toEqual({ New: { missing: true }, CPU: { text: '1', number: 1, unit: '' } })
  })
})

import { describe, expect, it } from 'vitest'
import { inputsMoved, parseLabMessage } from '../../domain/labMessages'
import { LAB_INPUTS_MAX, LAB_PICTURE_MAX } from '../../constants/lab'

const slider = { id: '0', kind: 'slider', label: 'Wind', min: 0, max: 40, step: 1, value: 12, start: 5, unit: 'm/s' }
const inputs = (list: unknown) => { const m = parseLabMessage({ type: 'lab-inputs', inputs: list }); return m?.type === 'inputs' ? m.inputs : null }

describe('what an experiment says to the page', () => {
  it('takes the four kinds of input, and nothing of them but what is known', () => {
    const choice = { id: '1', kind: 'choice', label: 'Kind', options: ['a', 'b'], value: 'b', start: 'a' }
    const on = { id: '2', kind: 'switch', label: 'Rain', value: true, start: false }
    const press = { id: '3', kind: 'button', label: 'Go' }
    expect(inputs([slider, { ...choice, html: '<b>' }, on, { ...press, value: 'x' }])).toEqual([slider, choice, on, press])
  })
  it('leaves out one that makes no sense, and keeps the others', () => {
    const wrong = [null, 5, { ...slider, id: 'x' }, { ...slider, kind: 'text' }, { ...slider, label: '' }, { ...slider, max: 0 }, { ...slider, min: NaN }, { ...slider, value: '12' },
      { id: '9', kind: 'choice', label: 'K', options: [], value: 'a' }, { id: '9', kind: 'choice', label: 'K', options: ['a'], value: 'c' }, { id: '9', kind: 'switch', label: 'S', value: 1 }]
    expect(inputs([...wrong, slider])).toEqual([slider])
    expect(parseLabMessage({ type: 'lab-inputs', inputs: 'all' })).toBeNull()
  })
  it('holds words, numbers and how many there are to their bounds', () => {
    const [one] = inputs([{ ...slider, label: ' a\n b ' + 'x'.repeat(500), unit: 'u'.repeat(99), value: 900, step: -1 }])!
    expect(one!.label.startsWith('a b x')).toBe(true)
    expect(one!.label.length).toBeLessThanOrEqual(60)
    expect(one!.unit!.length).toBeLessThanOrEqual(12)
    expect(one!.value).toBe(40)
    expect(one!.step).toBeGreaterThan(0)
    expect(inputs(Array.from({ length: 500 }, (_v, i) => ({ ...slider, id: String(i) })))).toHaveLength(LAB_INPUTS_MAX)
    expect(inputs([slider, slider])).toHaveLength(1)
  })
  it('takes a picture only as an image that is no drawing with a script in it, and none too large', () => {
    const url = 'data:image/webp;base64,UklGRg=='
    expect(parseLabMessage({ type: 'lab-picture', ask: 3, url })).toEqual({ type: 'picture', ask: 3, url })
    expect(parseLabMessage({ type: 'lab-picture', ask: 4, url: '' })).toEqual({ type: 'picture', ask: 4, url: '' })
    for (const bad of ['data:image/svg+xml;base64,PHN2Zz4=', 'https://example.org/a.png', 'data:image/png;base64,"onload', 5, `data:image/png;base64,${'A'.repeat(LAB_PICTURE_MAX)}`]) {
      expect(parseLabMessage({ type: 'lab-picture', ask: 3, url: bad })).toBeNull()
    }
    expect(parseLabMessage({ type: 'lab-picture', ask: 'x', url })).toBeNull()
  })
  it('is null for anything else', () => {
    for (const other of [null, 'x', {}, { type: 'widget-ready' }]) expect(parseLabMessage(other)).toBeNull()
  })
  it('knows whether an input stands elsewhere than at first', () => {
    expect(inputsMoved([slider as never])).toBe(true)
    expect(inputsMoved([{ ...slider, value: 5 } as never, { id: '3', kind: 'button', label: 'Go' }])).toBe(false)
  })
})

describe('a scene that would move the camera', () => {
  it('is told of with nothing else taken from what it says', () => {
    expect(parseLabMessage({ type: 'lab-camera', follow: true, html: '<b>' })).toEqual({ type: 'camera' })
    expect(parseLabMessage({ type: 'lab-marks', show: true, html: '<b>' })).toEqual({ type: 'marks' })
  })
})

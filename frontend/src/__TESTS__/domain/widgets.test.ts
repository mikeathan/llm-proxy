import { describe, expect, it } from 'vitest'
import { parseFrameMessage } from '../../domain/widgets'
import { WIDGET_ERROR_MAX, WIDGET_MAX_HEIGHT, WIDGET_MIN_HEIGHT } from '../../constants/widgets'

describe('parseFrameMessage', () => {
  it('reads the three messages a frame may send', () => {
    expect(parseFrameMessage({ type: 'widget-ready' })).toEqual({ type: 'ready' })
    expect(parseFrameMessage({ type: 'widget-height', height: 120.2 })).toEqual({ type: 'height', height: 121 })
    expect(parseFrameMessage({ type: 'widget-error', text: ' a\n b ' })).toEqual({ type: 'error', text: 'a b' })
  })

  it('holds the height and the text to their bounds', () => {
    expect(parseFrameMessage({ type: 'widget-height', height: 1e9 })).toEqual({ type: 'height', height: WIDGET_MAX_HEIGHT })
    expect(parseFrameMessage({ type: 'widget-height', height: -5 })).toEqual({ type: 'height', height: WIDGET_MIN_HEIGHT })
    expect(parseFrameMessage({ type: 'widget-error', text: 'x'.repeat(5000) })).toEqual({ type: 'error', text: 'x'.repeat(WIDGET_ERROR_MAX) })
  })

  it('ignores everything else', () => {
    for (const bad of [null, 'widget-ready', 5, {}, { type: 'widget-show' }, { type: 'widget-height', height: '9' }, { type: 'widget-height', height: NaN }, { type: 'widget-height', height: Infinity }, { type: 'widget-error', text: {} }]) {
      expect(parseFrameMessage(bad)).toBeNull()
    }
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { useCardDrag } from '../../../composables/dashboard/useCardDrag'
import type { DropColumnRect } from '../../../types/dashboard'

const columns: DropColumnRect[] = [
  { section: 'main', column: 0, left: 0, right: 400, top: 0, bottom: 400, cards: [{ id: 'b', top: 0, bottom: 100 }] },
  { section: 'main', column: 1, left: 420, right: 820, top: 0, bottom: 400, cards: [{ id: 'c', top: 0, bottom: 100 }] },
]
const press = (x: number, y: number, button = 0) => new PointerEvent('pointerdown', { clientX: x, clientY: y, button })
const at = (type: string, x: number, y: number) => window.dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y }))

function setup(current: { section: string; column: number; next: string | null } | null = { section: 'main', column: 0, next: 'b' }) {
  const drop = vi.fn()
  let api!: ReturnType<typeof useCardDrag>
  const w = mount(defineComponent({ setup() { api = useCardDrag({ measure: () => columns, current: () => current, drop }); return () => h('div') } }))
  return { api, drop, w }
}

beforeEach(() => {
  vi.stubGlobal('requestAnimationFrame', () => 1)
  vi.stubGlobal('cancelAnimationFrame', () => undefined)
})
afterEach(() => vi.unstubAllGlobals())

describe('useCardDrag', () => {
  it('does not start before the pointer has moved a few pixels, so a tap on the grip is just a tap', () => {
    const { api, drop } = setup()
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 12, 11)
    expect(api.dragging.value).toBeNull()
    at('pointerup', 12, 11)
    expect(drop).not.toHaveBeenCalled()
  })

  it('follows the pointer with a chip and names the one place the card would land, then drops there on release', () => {
    const { api, drop } = setup()
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 500, 40)
    expect(api.dragging.value).toMatchObject({ id: 'a', title: 'Card a', x: 500, y: 40 })
    expect(api.target.value).toEqual({ section: 'main', column: 1, before: 'c' })
    at('pointermove', 500, 300)
    expect(api.target.value).toEqual({ section: 'main', column: 1, before: null })
    at('pointerup', 500, 300)
    expect(drop).toHaveBeenCalledWith('a', { section: 'main', column: 1, before: null })
    expect(api.dragging.value).toBeNull()
    expect(api.target.value).toBeNull()
  })

  it('drops nothing on Escape or a cancelled pointer', () => {
    const { api, drop } = setup()
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 500, 50)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(api.dragging.value).toBeNull()
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 500, 50)
    at('pointercancel', 500, 50)
    at('pointerup', 500, 50)
    expect(drop).not.toHaveBeenCalled()
  })

  it('changes nothing when the card is dropped where it already is', () => {
    const { api, drop } = setup()
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 100, 10)
    at('pointerup', 100, 10)
    expect(drop).not.toHaveBeenCalled()
  })

  it('ignores a press with another button than the main one, and stops listening when its owner goes', () => {
    const { api, drop, w } = setup(null)
    api.start(press(10, 10, 2), 'a', 'Card a')
    at('pointermove', 500, 50)
    expect(api.dragging.value).toBeNull()
    api.start(press(10, 10), 'a', 'Card a')
    w.unmount()
    at('pointermove', 500, 50)
    at('pointerup', 500, 50)
    expect(drop).not.toHaveBeenCalled()
  })

  it('scrolls the page while the pointer is near the bottom edge', () => {
    let tick: FrameRequestCallback = () => undefined
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => { tick = cb; return 1 })
    const scroll = vi.fn()
    vi.stubGlobal('scrollBy', scroll)
    Object.defineProperty(window, 'innerHeight', { value: 800, configurable: true })
    const { api } = setup(null)
    api.start(press(10, 10), 'a', 'Card a')
    at('pointermove', 100, 790)
    tick(0)
    expect(scroll).toHaveBeenCalledWith(0, expect.any(Number))
    expect(scroll.mock.calls[0]![1]).toBeGreaterThan(0)
  })
})

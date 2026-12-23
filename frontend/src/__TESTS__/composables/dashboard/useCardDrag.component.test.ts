import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { useCardDrag } from '../../../composables/dashboard/useCardDrag'

const press = (x: number, y: number, button = 0) => new PointerEvent('pointerdown', { clientX: x, clientY: y, button })
const at = (type: string, x: number, y: number) => window.dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y }))

function setup() {
  const move = vi.fn()
  const drop = vi.fn()
  const end = vi.fn()
  let api!: ReturnType<typeof useCardDrag>
  const w = mount(defineComponent({ setup() { api = useCardDrag({ move, drop, end }); return () => h('div') } }))
  return { api, move, drop, end, w }
}

beforeEach(() => {
  vi.stubGlobal('requestAnimationFrame', () => 1)
  vi.stubGlobal('cancelAnimationFrame', () => undefined)
})
afterEach(() => vi.unstubAllGlobals())

describe('useCardDrag', () => {
  it('does not start before the pointer has moved a few pixels, so a tap on the grip is just a tap', () => {
    const { api, move, drop, end } = setup()
    api.start(press(10, 10), 'a')
    at('pointermove', 12, 11)
    expect(api.dragging.value).toBeNull()
    at('pointerup', 12, 11)
    for (const f of [move, drop, end]) expect(f).not.toHaveBeenCalled()
  })

  it('follows the pointer, drops on release and then says it is over', () => {
    const { api, move, drop, end } = setup()
    api.start(press(10, 10), 'a')
    at('pointermove', 500, 40)
    expect(api.dragging.value).toBe('a')
    expect(move).toHaveBeenLastCalledWith(500, 40)
    at('pointerup', 500, 40)
    expect(drop).toHaveBeenCalledTimes(1)
    expect(end).toHaveBeenCalledTimes(1)
    expect(drop.mock.invocationCallOrder[0]).toBeLessThan(end.mock.invocationCallOrder[0]!)
    expect(api.dragging.value).toBeNull()
  })

  it.each([['Escape', () => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))], ['a cancelled pointer', () => at('pointercancel', 500, 50)]])('drops nothing on %s, but still ends', (_name, giveUp) => {
    const { api, drop, end } = setup()
    api.start(press(10, 10), 'a')
    at('pointermove', 500, 50)
    giveUp()
    at('pointerup', 500, 50)
    expect(drop).not.toHaveBeenCalled()
    expect(end).toHaveBeenCalledTimes(1)
    expect(api.dragging.value).toBeNull()
  })

  it('ignores a press with another button than the main one, and stops listening when its owner goes', () => {
    const { api, drop, w } = setup()
    expect(api.start(press(10, 10, 2), 'a')).toBe(false)
    at('pointermove', 500, 50)
    expect(api.dragging.value).toBeNull()
    expect(api.start(press(10, 10), 'a')).toBe(true)
    w.unmount()
    at('pointermove', 500, 50)
    at('pointerup', 500, 50)
    expect(drop).not.toHaveBeenCalled()
  })

  it('scrolls the page while the pointer is near the bottom edge, and moves with it', () => {
    let tick: FrameRequestCallback = () => undefined
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => { tick = cb; return 1 })
    const scroll = vi.fn()
    vi.stubGlobal('scrollBy', scroll)
    Object.defineProperty(window, 'innerHeight', { value: 800, configurable: true })
    const { api, move } = setup()
    api.start(press(10, 10), 'a')
    at('pointermove', 100, 790)
    move.mockClear()
    tick(0)
    expect(scroll.mock.calls[0]![1]).toBeGreaterThan(0)
    expect(move).toHaveBeenCalledWith(100, 790)
  })
})

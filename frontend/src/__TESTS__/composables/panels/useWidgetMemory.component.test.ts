import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { WIDGET_MEMORY_KEPT, WIDGET_MEMORY_MS } from '../../../constants/widgets'

async function fresh() {
  vi.resetModules()
  return (await import('../../../composables/panels/useWidgetMemory')).useWidgetMemory()
}
const settle = () => vi.advanceTimersByTimeAsync(WIDGET_MEMORY_MS)

describe('useWidgetMemory', () => {
  beforeEach(() => { localStorage.clear(); vi.useFakeTimers() })
  afterEach(() => vi.useRealTimers())

  it('gives a widget back what it saved last, across a reload, and nothing of another', async () => {
    const first = await fresh()
    first.remember('todo', '["a"]')
    first.remember('todo', '["a","b"]')
    expect(first.recall('todo')).toBe('["a","b"]')
    await settle()
    const again = await fresh()
    expect(again.recall('todo')).toBe('["a","b"]')
    expect(again.recall('timer')).toBeUndefined()
  })

  it('writes many quick saves once', async () => {
    const m = await fresh()
    const write = vi.spyOn(Storage.prototype, 'setItem')
    for (let i = 0; i < 200; i++) m.remember('todo', String(i))
    await settle()
    expect(write.mock.calls.length).toBeLessThanOrEqual(1)
    expect(m.recall('todo')).toBe('199')
    write.mockRestore()
  })

  it('forgets on request, and the one that saved longest ago when there are too many', async () => {
    const m = await fresh()
    for (let i = 0; i <= WIDGET_MEMORY_KEPT; i++) m.remember(`w${i}`, '1')
    await settle()
    expect(m.recall('w0')).toBeUndefined()
    expect(m.recall('w1')).toBe('1')
    m.forget('w1')
    expect(m.recall('w1')).toBeUndefined()
  })

  it('drops what widgets that are gone had saved, once per page load, so a delete can be taken back', async () => {
    const m = await fresh()
    m.remember('gone', '1')
    m.remember('here', '2')
    await settle()
    const next = await fresh()
    next.tidy(['here'])
    expect([next.recall('gone'), next.recall('here')]).toEqual([undefined, '2'])
    next.tidy([])
    expect(next.recall('here')).toBe('2')
  })
})

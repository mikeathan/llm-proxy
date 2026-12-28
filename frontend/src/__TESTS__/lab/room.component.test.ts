import { describe, expect, it, vi } from 'vitest'
import { hearRoom } from '../../lab/room'

describe('what the frame is told of its room', () => {
  const tell = () => window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-room', height: null, most: 500, grow: true }, source: window.parent as Window }))
  it('lets a picture grow only where the page has one: two would each take its height from the other, to and fro', () => {
    const run = vi.fn()
    hearRoom(run)
    document.body.innerHTML = '<canvas></canvas>'
    tell()
    expect(run).toHaveBeenLastCalledWith(null, 500, true)
    document.body.innerHTML = '<canvas></canvas><canvas></canvas>'
    tell()
    expect(run).toHaveBeenLastCalledWith(null, 500, false)
    document.body.innerHTML = ''
  })
})

describe('a picture that was grown', () => {
  it('is sized again when what stands under it takes more room than it ever did, and not as a line comes and goes', async () => {
    let watch = () => {}
    vi.stubGlobal('ResizeObserver', class { constructor(run: () => void) { watch = run } observe() {} })
    vi.stubGlobal('requestAnimationFrame', (step: () => void) => step())
    document.body.innerHTML = '<canvas></canvas>'
    let under = 40
    vi.spyOn(document.body, 'getBoundingClientRect').mockImplementation(() => ({ height: under }) as DOMRect)
    const run = vi.fn()
    hearRoom(run)
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-room', height: null, most: 500, grow: true }, source: window.parent as Window }))
    for (const next of [60, 40, 60, 40]) { under = next; watch() }
    expect(run).toHaveBeenCalledTimes(2)
    under = 90
    watch()
    expect(run).toHaveBeenCalledTimes(3)
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })
})

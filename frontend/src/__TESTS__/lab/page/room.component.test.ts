import { describe, expect, it, vi } from 'vitest'
import { hearRoom, pictureHeight } from '../../../lab/page/room'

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

describe('the room of a picture', () => {
  it('is its own height in the page, and all that the rest leaves on the full screen', () => {
    expect(pictureHeight(560, null, 100)).toBe(560)
    expect(pictureHeight(560, 800, 100)).toBe(700)
    expect(pictureHeight(560, 800, 0)).toBe(800)
  })
  it('is the whole screen when much stands under it, which is scrolled to', () => {
    expect(pictureHeight(560, 800, 700)).toBe(800)
  })
  it('takes what the rest leaves of the screen where it may grow, and never less than it is given to scroll past', () => {
    const tall = pictureHeight(560, null, 100, 700, true)
    expect(tall).toBe(600)
    // Much under it takes no more than its share of the screen.
    expect(pictureHeight(560, null, 5000, 700, true)).toBe(pictureHeight(560, null, 6000, 700, true))
  })
})

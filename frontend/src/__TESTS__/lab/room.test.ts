import { describe, expect, it } from 'vitest'
import { pictureHeight } from '../../lab/room'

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
